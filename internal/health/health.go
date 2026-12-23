// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package health

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"inova-conecta-go/internal/instances"
)

const (
	tickEvery  = 5 * time.Minute
	flushEvery = 30 * time.Second
	holdFor    = time.Hour // a cor só melhora depois de uma hora melhor (não fica piscando)
	normalDays = 28        // dias usados para saber o normal
	saltKey    = "health_salt"
)

// Change é uma mudança que merece aviso.
type Change struct {
	ID, Name, Tenant, Number string
	Level                    string
	Since                    time.Time
	Text                     func(en bool) string // motivos e o que fazer
}

// mark guarda por 24 horas um pico visto só em memória.
type mark struct {
	N  int
	At time.Time
}

func (m *mark) put(n, limit int, now time.Time) {
	if n >= limit && (n >= m.N || now.Sub(m.At) > markFor) {
		m.N, m.At = n, now
	}
}

func (m mark) value(now time.Time) int {
	if now.Sub(m.At) > markFor {
		return 0
	}
	return m.N
}

// state é a situação guardada de cada conexão (ic_health_state).
type state struct {
	Number     string
	Since      time.Time // desde quando este número é acompanhado
	Paired     time.Time // idade da conexão
	Banned     time.Time
	Same       mark
	Speed      mark
	Level      string
	LevelSince time.Time
	LowerSince time.Time // desde quando a conta dá uma cor melhor que a mostrada
	Alerted    string    // pior cor já avisada neste problema
	Signals    []Signal
	Numbers    Numbers
	At         time.Time // última conta
}

type Service struct {
	db   *sql.DB
	repo *instances.Repository
	log  *slog.Logger
	salt []byte

	// Changed avisa o painel; Alert entrega o aviso (Telegram, e-mail, webhook).
	Changed func(id string)
	Alert   func(ctx context.Context, list []Change) error

	mu      sync.Mutex // memória de atividade
	live    map[string]*activity
	pending map[rowKey]*row

	stateMu sync.RWMutex
	states  map[string]state
	purged  time.Time
}

// New lê o que já estava guardado.
func New(ctx context.Context, db *sql.DB, repo *instances.Repository, log *slog.Logger) (*Service, error) {
	s := &Service{db: db, repo: repo, log: log, live: map[string]*activity{}, pending: map[rowKey]*row{}, states: map[string]state{}}
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ic_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`, saltKey, hex.EncodeToString(fresh)); err != nil {
		return nil, err
	}
	var saved string
	if err := db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, saltKey).Scan(&saved); err != nil {
		return nil, err
	}
	var err error
	if s.salt, err = hex.DecodeString(saved); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT instance_id, data FROM ic_health_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		var st state
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(raw), &st) == nil {
			s.states[id] = st
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Quem escreveu nas últimas 24 horas continua "em atendimento" depois do reinício.
	recent, err := db.QueryContext(ctx, `SELECT instance_id, contact, in_at FROM ic_health_contacts WHERE in_at > $1`, time.Now().Add(-activeFor))
	if err != nil {
		return nil, err
	}
	defer recent.Close()
	for recent.Next() {
		var id string
		var who []byte
		var at time.Time
		if err := recent.Scan(&id, &who, &at); err != nil {
			return nil, err
		}
		if len(who) == len(contact{}) {
			s.act(id).in[contact(who)] = at
		}
	}
	return s, recent.Err()
}

// Level devolve a cor de uma conexão ("" = ainda sem conta).
func (s *Service) Level(id string) string {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.states[id].Level
}

// Run faz a conta a cada 5 minutos e grava os contatos a cada 30 segundos.
func (s *Service) Run(ctx context.Context) {
	flush, tick := time.NewTicker(flushEvery), time.NewTicker(tickEvery)
	defer flush.Stop()
	defer tick.Stop()
	run := func() {
		if err := s.tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Warn("saúde do número: não foi possível fazer a conta", "erro", err)
		}
	}
	run()
	for {
		select {
		case <-ctx.Done():
			return
		case <-flush.C:
			if err := s.Flush(ctx); err != nil && ctx.Err() == nil {
				s.log.Warn("saúde do número: não foi possível gravar os contatos", "erro", err)
			}
		case <-tick.C:
			run()
		}
	}
}

// Flush grava no banco os contatos que esperam (também ao desligar).
func (s *Service) Flush(ctx context.Context) error {
	s.mu.Lock()
	batch := s.pending
	s.pending = map[rowKey]*row{}
	s.mu.Unlock()
	keys := make([]rowKey, 0, len(batch))
	for k := range batch {
		keys = append(keys, k)
	}
	for part := range slices.Chunk(keys, 2000) {
		if err := s.save(ctx, part, batch); err != nil {
			s.putBack(batch)
			return err
		}
		for _, k := range part {
			delete(batch, k)
		}
	}
	return nil
}

func (s *Service) putBack(batch map[rowKey]*row) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, old := range batch {
		if n := s.pending[k]; n != nil {
			n.cold = old.cold
			if !old.firstIn.IsZero() {
				n.firstIn = old.firstIn
				if n.lastIn.IsZero() {
					n.lastIn = old.lastIn
				}
			}
			continue
		}
		s.pending[k] = old
	}
}

func (s *Service) save(ctx context.Context, keys []rowKey, batch map[rowKey]*row) error {
	null := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		return &t
	}
	ids, who := make([]string, len(keys)), make([][]byte, len(keys))
	cold, first, last, seen := make([]*time.Time, len(keys)), make([]*time.Time, len(keys)), make([]*time.Time, len(keys)), make([]*time.Time, len(keys))
	for i, k := range keys {
		r := batch[k]
		ids[i], who[i] = k.instance, k.who[:]
		cold[i], first[i], last[i], seen[i] = null(r.cold), null(r.firstIn), null(r.lastIn), &r.seen
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO ic_health_contacts AS c (instance_id, contact, cold_at, replied_at, in_at, seen_at)
		SELECT * FROM unnest($1::text[], $2::bytea[], $3::timestamptz[], $4::timestamptz[], $5::timestamptz[], $6::timestamptz[])
		ON CONFLICT (instance_id, contact) DO UPDATE SET seen_at = EXCLUDED.seen_at,
			in_at = GREATEST(c.in_at, EXCLUDED.in_at), replied_at = COALESCE(c.replied_at, EXCLUDED.replied_at)`,
		ids, who, cold, first, last, seen)
	return err
}

func number(jid string) string {
	n, _, _ := strings.Cut(jid, "@")
	n, _, _ = strings.Cut(n, ":")
	return n
}

// start prepara o acompanhamento de um número. Outro número na mesma conexão
// começa do zero. Quem já está na agenda do celular ou já recebeu mensagem
// daqui não é contato novo.
func (s *Service) start(ctx context.Context, i instances.Instance, seen bool, now time.Time) (state, error) {
	st := state{Number: number(i.JID), Since: now, Paired: i.CreatedAt, Level: Learning, LevelSince: now}
	if seen {
		st.Paired = now
		s.mu.Lock()
		delete(s.live, i.ID)
		for k := range s.pending {
			if k.instance == i.ID {
				delete(s.pending, k)
			}
		}
		s.mu.Unlock()
		for _, table := range []string{"ic_health_contacts", "ic_health_days"} {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE instance_id = $1`, i.ID); err != nil {
				return st, err
			}
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT CASE WHEN c.their_jid LIKE '%@lid' THEN COALESCE(m.pn, split_part(c.their_jid, '@', 1) || '@lid') ELSE split_part(c.their_jid, '@', 1) END
			FROM whatsmeow_contacts c LEFT JOIN whatsmeow_lid_map m ON c.their_jid LIKE '%@lid' AND m.lid = split_part(c.their_jid, '@', 1)
			WHERE c.our_jid = $1 AND (COALESCE(c.full_name, '') <> '' OR COALESCE(c.first_name, '') <> '')
		UNION SELECT chat FROM ic_message_status WHERE instance_id = $2 AND NOT $3 AND (chat LIKE '%@s.whatsapp.net' OR chat LIKE '%@lid')`, i.JID, i.ID, seen)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	known := [][]byte{}
	for rows.Next() {
		var who string
		if err := rows.Scan(&who); err != nil {
			return st, err
		}
		k := s.key(who)
		known = append(known, k[:])
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	for part := range slices.Chunk(known, 5000) {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO ic_health_contacts (instance_id, contact, seen_at) SELECT $1, k, $3 FROM unnest($2::bytea[]) k ON CONFLICT DO NOTHING`, i.ID, part, now); err != nil {
			return st, err
		}
	}
	return st, nil
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func (s *Service) tick(ctx context.Context, now time.Time) error {
	if paused, err := s.repo.Paused(ctx); err != nil || paused {
		return err
	}
	if err := s.Flush(ctx); err != nil {
		return err
	}
	list, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	if now.Sub(s.purged) > time.Hour {
		if err := s.purge(ctx, now); err != nil {
			return err
		}
		s.purged = now
	}
	for back := range 3 { // hoje e os dois dias que ainda podem receber entrega ou resposta
		day := midnight(now.AddDate(0, 0, -back))
		if err := s.saveDay(ctx, day, now); err != nil {
			return err
		}
	}
	nums, err := s.numbers(ctx, now)
	if err != nil {
		return err
	}
	bans, err := s.bans(ctx)
	if err != nil {
		return err
	}
	changes, next := []Change{}, map[string]state{}
	for _, i := range list {
		if i.JID == "" {
			continue // sem número pareado
		}
		s.stateMu.RLock()
		st, seen := s.states[i.ID]
		s.stateMu.RUnlock()
		if !seen || st.Number != number(i.JID) {
			if st, err = s.start(ctx, i, seen, now); err != nil {
				return err
			}
		}
		if at := bans[i.ID]; at.After(st.Banned) {
			st.Banned = at
		}
		// Fora do ar os recibos não chegam: mantém a cor (por até um dia).
		if i.Status != instances.StatusConnected && i.Status != instances.StatusBanned && now.Sub(i.UpdatedAt) < 24*time.Hour && st.At.After(time.Time{}) {
			next[i.ID] = st
			continue
		}
		n := nums[i.ID]
		s.mu.Lock()
		same, speed := s.act(i.ID).measure(now)
		s.mu.Unlock()
		young := now.Sub(st.Paired) < youngFor
		st.Same.put(same, limit(sameYellow, young), now)
		st.Speed.put(speed, limit(speedYellow, young), now)
		n.SameText, n.PerMinute = max(same, st.Same.value(now)), max(speed, st.Speed.value(now))
		level, signals := evaluate(n, st.Since, st.Paired, st.Banned, now)
		st.Numbers, st.At = n, now
		if c := st.apply(level, signals, now); c != "" {
			changes = append(changes, change(i, st, c))
		}
		next[i.ID] = st
	}
	// Primeiro o aviso, depois a gravação: se falhar no meio, tenta de novo.
	if len(changes) > 0 && s.Alert != nil {
		if err := s.Alert(ctx, changes); err != nil {
			return err
		}
	}
	for id, st := range next {
		raw, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO ic_health_state (instance_id, data) VALUES ($1, $2)
			ON CONFLICT (instance_id) DO UPDATE SET data = EXCLUDED.data`, id, string(raw)); err != nil {
			return err
		}
		s.stateMu.Lock()
		old := s.states[id].Level
		s.states[id] = st
		s.stateMu.Unlock()
		if old != st.Level && s.Changed != nil {
			s.Changed(id)
		}
	}
	return nil
}

// apply troca a cor e devolve o nível a avisar ("" = nenhum aviso).
func (st *state) apply(level string, signals []Signal, now time.Time) string {
	if rank(level) < rank(st.Level) {
		if st.LowerSince.IsZero() {
			st.LowerSince = now
		}
		if now.Sub(st.LowerSince) < holdFor {
			return ""
		}
	}
	st.LowerSince, st.Signals = time.Time{}, signals
	if level != st.Level {
		st.Level, st.LevelSince = level, now
	}
	switch {
	case rank(level) > rank(st.Alerted):
		st.Alerted = level
		return level
	case rank(level) == 0 && st.Alerted != "":
		st.Alerted = ""
		return Green
	}
	return ""
}

func change(i instances.Instance, st state, level string) Change {
	return Change{ID: i.ID, Name: i.Name, Tenant: i.Tenant, Number: st.Number, Level: level, Since: st.LevelSince,
		Text: func(en bool) string {
			out := []string{}
			for _, sig := range st.Signals {
				out = append(out, sig.Text(en)+" "+sig.Hint(en))
			}
			return strings.Join(out, " ")
		}}
}

// saveDay refaz as contagens de um dia.
func (s *Service) saveDay(ctx context.Context, day, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ic_health_days (instance_id, day, sent, checked, undelivered, new_contacts, replied)
		SELECT instance_id, $1::date, sum(sent), sum(checked), sum(undelivered), sum(cold), sum(replied) FROM (
			SELECT instance_id, count(*) sent, count(*) FILTER (WHERE created_at <= $4) checked,
				count(*) FILTER (WHERE created_at <= $4 AND (delivered_at IS NULL OR delivered_at > created_at + $5::interval)) undelivered, 0 cold, 0 replied
			FROM ic_message_status WHERE counted AND created_at >= $2 AND created_at < $3 GROUP BY instance_id
			UNION ALL
			SELECT instance_id, 0, 0, 0, count(*), count(*) FILTER (WHERE replied_at <= cold_at + $6::interval)
			FROM ic_health_contacts WHERE cold_at >= $2 AND cold_at < $3 GROUP BY instance_id) t
		GROUP BY instance_id
		ON CONFLICT (instance_id, day) DO UPDATE SET sent = EXCLUDED.sent, checked = EXCLUDED.checked, undelivered = EXCLUDED.undelivered,
			new_contacts = EXCLUDED.new_contacts, replied = EXCLUDED.replied`,
		day.Format(time.DateOnly), day, day.AddDate(0, 0, 1), now.Add(-deliverIn), seconds(deliverIn), seconds(replyIn))
	return err
}

func seconds(d time.Duration) string { return fmt.Sprintf("%d seconds", int(d.Seconds())) }

// numbers junta as contagens da janela atual com o normal de cada conexão.
func (s *Service) numbers(ctx context.Context, now time.Time) (map[string]Numbers, error) {
	out := map[string]Numbers{}
	each := func(set func(n *Numbers, a, b int), q string, args ...any) error {
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var a, b int
			if err := rows.Scan(&id, &a, &b); err != nil {
				return err
			}
			n := out[id]
			set(&n, a, b)
			out[id] = n
		}
		return rows.Err()
	}
	if err := each(func(n *Numbers, a, b int) { n.Sent, n.Undelivered = a, b },
		`SELECT instance_id, count(*), count(*) FILTER (WHERE delivered_at IS NULL OR delivered_at > created_at + $3::interval)
		FROM ic_message_status WHERE counted AND created_at > $1 AND created_at <= $2 GROUP BY instance_id`,
		now.Add(-deliverIn-24*time.Hour), now.Add(-deliverIn), seconds(deliverIn)); err != nil {
		return nil, err
	}
	if err := each(func(n *Numbers, a, _ int) { n.NewContacts = a },
		`SELECT instance_id, count(*), 0 FROM ic_health_contacts WHERE cold_at > $1 AND cold_at <= $2 GROUP BY instance_id`,
		now.Add(-24*time.Hour), now); err != nil {
		return nil, err
	}
	if err := each(func(n *Numbers, a, b int) { n.Called, n.Replied = a, b },
		`SELECT instance_id, count(*), count(*) FILTER (WHERE replied_at <= cold_at + $3::interval)
		FROM ic_health_contacts WHERE cold_at > $1 AND cold_at <= $2 GROUP BY instance_id`,
		now.Add(-replyIn-7*24*time.Hour), now.Add(-replyIn), seconds(replyIn)); err != nil {
		return nil, err
	}
	// O normal vem dos dias com envio, sem hoje e ontem. Mediana: um dia ruim não vira "normal".
	type hist struct{ rates, news []float64 }
	days := map[string]*hist{}
	rows, err := s.db.QueryContext(ctx, `SELECT instance_id, checked, undelivered, new_contacts FROM ic_health_days WHERE day >= $1::date AND day < $2::date AND sent > 0`,
		now.AddDate(0, 0, -normalDays-1).Format(time.DateOnly), now.AddDate(0, 0, -1).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var checked, undelivered, news int
		if err := rows.Scan(&id, &checked, &undelivered, &news); err != nil {
			return nil, err
		}
		h := days[id]
		if h == nil {
			h = &hist{}
			days[id] = h
		}
		if checked >= 10 {
			h.rates = append(h.rates, ratio(undelivered, checked))
		}
		h.news = append(h.news, float64(news))
	}
	for id, h := range days {
		n := out[id]
		n.NormalUndelivered, n.NormalNewContacts = median(h.rates), median(h.news)
		out[id] = n
	}
	return out, rows.Err()
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	if m := len(v) / 2; len(v)%2 == 1 {
		return v[m]
	} else {
		return (v[m-1] + v[m]) / 2
	}
}

func (s *Service) bans(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT instance_id, max(at) FROM ic_instance_events WHERE status = $1 GROUP BY instance_id`, string(instances.StatusBanned))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var id string
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

// purge: contagens por 90 dias, contatos sem conversa por 180 dias e o que
// sobrou de conexões apagadas.
func (s *Service) purge(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ic_health_days WHERE day < $1::date`, now.AddDate(0, 0, -90).Format(time.DateOnly)); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ic_health_contacts WHERE seen_at < $1`, now.AddDate(0, 0, -180)); err != nil {
		return err
	}
	for _, table := range []string{"ic_health_days", "ic_health_contacts", "ic_health_state"} {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` t WHERE NOT EXISTS (SELECT 1 FROM ic_instances i WHERE i.id::text = t.instance_id)`); err != nil {
			return err
		}
	}
	list, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	exists := map[string]bool{}
	for _, i := range list {
		exists[i.ID] = true
	}
	s.mu.Lock()
	for id := range s.live {
		if !exists[id] {
			delete(s.live, id)
		}
	}
	s.mu.Unlock()
	s.stateMu.Lock()
	for id := range s.states {
		if !exists[id] {
			delete(s.states, id)
		}
	}
	s.stateMu.Unlock()
	return nil
}

// ---------- consulta ----------

type SignalView struct {
	Signal
	Text string `json:"text"`
	Hint string `json:"hint"`
}

type Day struct {
	Day         string `json:"day"`
	Sent        int    `json:"sent"`
	Undelivered int    `json:"undelivered"`
	NewContacts int    `json:"newContacts"`
	Replied     int    `json:"replied"`
}

type Report struct {
	Level         string       `json:"level"` // learning, green, yellow, red ou "" (sem número)
	Since         *time.Time   `json:"since,omitempty"`
	LearningUntil *time.Time   `json:"learningUntil,omitempty"`
	CheckedAt     *time.Time   `json:"checkedAt,omitempty"`
	NewConnection bool         `json:"newConnection"` // menos de 14 dias: metade dos limites de quantidade
	Signals       []SignalView `json:"signals"`
	Numbers       Numbers      `json:"numbers"`
	Days          []Day        `json:"days"` // últimos 30 dias com movimento, do mais novo para o mais antigo
}

func (s *Service) Report(ctx context.Context, id string, en bool, now time.Time) (Report, error) {
	r := Report{Signals: []SignalView{}, Days: []Day{}}
	s.stateMu.RLock()
	st, ok := s.states[id]
	s.stateMu.RUnlock()
	if !ok {
		return r, nil
	}
	r.Level, r.Numbers, r.NewConnection = st.Level, st.Numbers, now.Sub(st.Paired) < youngFor
	r.Since = &st.LevelSince
	if !st.At.IsZero() {
		r.CheckedAt = &st.At
	}
	if until := st.Since.Add(learnFor); now.Before(until) {
		r.LearningUntil = &until
	}
	for _, sig := range st.Signals {
		r.Signals = append(r.Signals, SignalView{Signal: sig, Text: sig.Text(en), Hint: sig.Hint(en)})
	}
	rows, err := s.db.QueryContext(ctx, `SELECT to_char(day, 'YYYY-MM-DD'), sent, undelivered, new_contacts, replied FROM ic_health_days
		WHERE instance_id = $1 AND day > $2::date ORDER BY day DESC`, id, now.AddDate(0, 0, -30).Format(time.DateOnly))
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Day, &d.Sent, &d.Undelivered, &d.NewContacts, &d.Replied); err != nil {
			return r, err
		}
		r.Days = append(r.Days, d)
	}
	return r, rows.Err()
}
