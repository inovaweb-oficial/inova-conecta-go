// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"inova-conecta-go/internal/backup"
	"inova-conecta-go/internal/health"
	"inova-conecta-go/internal/instances"
)

// Situação de uma conexão, do ponto de vista dos avisos.
const (
	kindOK      = ""             // no ar
	kindDown    = "down"         // devia estar no ar e não está: avisa depois da espera
	kindLogged  = "logged_out"   // saiu do aparelho: avisa na hora
	kindBanned  = "banned"       // bloqueio temporário: avisa na hora
	kindReplace = "replaced"     // aberta em outro lugar: avisa na hora
	kindStopped = "stopped"      // parada de propósito (painel ou API): não avisa
	kindWaiting = "waiting"      // esperando o QR: não avisa, mas lembra do que já avisou
	kindBack    = "recovered"    // voltou (só nos avisos)
	kindBackup  = "backup_error" // backup falhou (só nos avisos)

	// Saúde do número (só nos avisos).
	kindHealthYellow = "health_yellow"
	kindHealthRed    = "health_red"
	kindHealthGreen  = "health_green"

	// known marca um problema que não gera aviso: já existia quando os alertas
	// foram ligados, ou a conexão está com os avisos desligados.
	known = "known"
)

type state struct {
	Kind    string
	Since   time.Time // desde quando está assim (fora do ar)
	Alerted string    // último aviso mandado neste problema; "" = nenhum
}

// Item é uma linha do aviso (e do JSON do webhook).
type Item struct {
	Kind    string    `json:"kind"`
	ID      string    `json:"instanceId,omitempty"`
	Name    string    `json:"instanceName,omitempty"`
	Tenant  string    `json:"tenant,omitempty"`
	Number  string    `json:"number,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	Since   time.Time `json:"since"`
	Offline int64     `json:"offlineSeconds,omitempty"`
}

func kindOf(i instances.Instance) string {
	switch i.Status {
	case instances.StatusConnected:
		return kindOK
	case instances.StatusBanned:
		return kindBanned
	case instances.StatusReplaced:
		return kindReplace
	case instances.StatusLoggedOut:
		if i.StatusReason == instances.ReasonAPILogout {
			return kindStopped
		}
		return kindLogged
	case instances.StatusCreated:
		return kindStopped
	}
	switch {
	case i.AutoConnect && i.JID != "":
		return kindDown
	case i.Status == instances.StatusDisconnected:
		return kindStopped
	}
	return kindWaiting
}

// step decide o próximo estado de uma conexão e se há aviso. seen=false: nunca
// vista. soon: fora do ar, quase no prazo (vai junto se houver outro aviso).
func step(prev state, seen bool, i instances.Instance, now time.Time, wait time.Duration, muted bool) (next state, item *Item, soon bool) {
	kind := kindOf(i)
	next = prev
	next.Kind = kind
	mk := func(k string) *Item {
		number, _, _ := strings.Cut(i.JID, "@")
		number, _, _ = strings.Cut(number, ":")
		return &Item{Kind: k, ID: i.ID, Name: i.Name, Tenant: i.Tenant, Number: number, Reason: i.StatusReason,
			Since: next.Since, Offline: int64(now.Sub(next.Since).Seconds())}
	}
	// Conta o tempo a partir de quando saiu do ar.
	if !seen || prev.Since.IsZero() || prev.Kind == kindOK || prev.Kind == kindStopped || (prev.Kind == kindWaiting && prev.Alerted == "") {
		next.Since = now
	}
	switch kind {
	case kindOK:
		if prev.Alerted != "" && prev.Alerted != known && !muted {
			item = mk(kindBack)
		}
		next = state{Kind: kindOK}
	case kindStopped:
		next = state{Kind: kindStopped}
	case kindWaiting:
	case kindDown:
		if prev.Alerted != "" {
			break
		}
		age := now.Sub(next.Since)
		switch {
		case muted && age >= wait:
			next.Alerted = known
		case age >= wait:
			next.Alerted, item = kindDown, mk(kindDown)
		case !muted && age >= wait-time.Minute && age > 0:
			soon, item = true, mk(kindDown)
		}
	default: // urgentes
		if prev.Alerted == kind || (prev.Alerted == known && prev.Kind == kind) {
			break
		}
		if !seen || muted {
			next.Alerted = known
			break
		}
		next.Alerted, item = kind, mk(kind)
	}
	return next, item, soon
}

// Run acompanha as conexões e entrega os avisos.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(tickEvery)
	defer t.Stop()
	for {
		if err := s.tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Warn("alertas: não foi possível conferir as conexões", "erro", err)
		}
		s.flush(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

// loadStates lê o que já foi avisado antes do reinício. O tempo parado do
// próprio serviço não conta como queda da conexão.
func (s *Service) loadStates(ctx context.Context, now time.Time) error {
	rows, err := s.db.QueryContext(ctx, `SELECT instance_id, kind, since, alerted FROM ic_alert_state`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st state
		if err := rows.Scan(&id, &st.Kind, &st.Since, &st.Alerted); err != nil {
			return err
		}
		if st.Alerted == "" {
			st.Since = now
		}
		s.states[id] = st
	}
	s.loaded = rows.Err() == nil
	return rows.Err()
}

func (s *Service) tick(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	paused, err := s.repo.Paused(ctx)
	if err != nil {
		return err
	}
	if !s.loaded {
		if err := s.loadStates(ctx, now); err != nil {
			return err
		}
	}
	if len(c.channels()) == 0 || paused {
		// Desligado ou em mudança de servidor: ao ligar de novo, começa do zero.
		if len(s.states) > 0 {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM ic_alert_state`); err != nil {
				return err
			}
			s.states = map[string]state{}
		}
		return nil
	}
	list, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	wait := time.Duration(c.WaitMinutes) * time.Minute
	next := make(map[string]state, len(list))
	changed := map[string]state{}
	var due, soon []Item
	for _, i := range list {
		prev, seen := s.states[i.ID]
		st, item, near := step(prev, seen, i, now, wait, slices.Contains(c.Muted, i.ID))
		if item != nil && item.Kind == kindBack && !c.Recovered {
			item = nil
		}
		if item != nil && near {
			soon = append(soon, *item)
		} else if item != nil {
			due = append(due, *item)
		}
		next[i.ID] = st
		if !seen || st != prev {
			changed[i.ID] = st
		}
	}
	// Várias quedas juntas viram um aviso só: quem está quase no prazo vai junto.
	if slices.ContainsFunc(due, func(i Item) bool { return i.Kind == kindDown }) {
		for _, i := range soon {
			st := next[i.ID]
			st.Alerted = kindDown
			next[i.ID], changed[i.ID] = st, st
			due = append(due, i)
		}
	}
	gone := []string{}
	for id := range s.states {
		if _, ok := next[id]; !ok {
			gone = append(gone, id)
		}
	}
	if len(changed) == 0 && len(gone) == 0 {
		return nil
	}
	// Estado e aviso juntos: nem aviso repetido, nem aviso perdido.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, st := range changed {
		if st.Since.IsZero() {
			st.Since = now
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ic_alert_state (instance_id, kind, since, alerted) VALUES ($1, $2, $3, $4)
			ON CONFLICT (instance_id) DO UPDATE SET kind = EXCLUDED.kind, since = EXCLUDED.since, alerted = EXCLUDED.alerted`,
			id, st.Kind, st.Since, st.Alerted); err != nil {
			return err
		}
	}
	if len(gone) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ic_alert_state WHERE instance_id = ANY($1)`, gone); err != nil {
			return err
		}
	}
	if len(due) > 0 {
		if err := enqueue(ctx, tx, c, compose(c, "connections", due, now)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.states = next
	return nil
}

// BackupResult avisa quando um backup falha (ou não chega ao S3).
func (s *Service) BackupResult(r backup.Result) {
	reason := r.Error
	if reason == "" {
		reason = r.S3Error
	}
	if reason == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c, err := s.Settings(ctx)
	if err != nil || !c.Backups || len(c.channels()) == 0 {
		return
	}
	now := time.Now()
	if err := enqueue(ctx, s.db, c, compose(c, "backup", []Item{{Kind: kindBackup, Reason: reason, Since: r.At}}, now)); err != nil {
		s.log.Warn("alertas: não foi possível guardar o aviso do backup", "erro", err)
		return
	}
	s.kick()
}

// HealthChanged avisa quando a saúde de um número piora ou volta ao normal.
func (s *Service) HealthChanged(ctx context.Context, list []health.Change) error {
	c, err := s.Settings(ctx)
	if err != nil || !c.Health || len(c.channels()) == 0 {
		return err
	}
	items := []Item{}
	for _, h := range list {
		if slices.Contains(c.Muted, h.ID) {
			continue
		}
		items = append(items, Item{Kind: "health_" + h.Level, ID: h.ID, Name: h.Name, Tenant: h.Tenant, Number: h.Number, Reason: h.Text(c.Lang == "en"), Since: h.Since})
	}
	if len(items) == 0 {
		return nil
	}
	if err := enqueue(ctx, s.db, c, compose(c, "health", items, time.Now())); err != nil {
		return err
	}
	s.kick()
	return nil
}

// ---------- mensagem ----------

// Message é o que cada canal recebe. O webhook manda este JSON: text e content
// deixam usar direto um webhook do Slack ou do Discord.
type Message struct {
	Event   string    `json:"event"` // sempre "alert"
	Type    string    `json:"type"`  // connections, health, backup ou test
	Server  string    `json:"server"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
	Text    string    `json:"text"`
	Content string    `json:"content"`
	Items   []Item    `json:"items"`
}

func duration(d time.Duration, en bool) string {
	m := int(d.Round(time.Minute).Minutes())
	switch {
	case m < 1 && en:
		return "less than 1 min"
	case m < 1:
		return "menos de 1 min"
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m < 48*60:
		return fmt.Sprintf("%dh%02d", m/60, m%60)
	case en:
		return fmt.Sprintf("%d days", m/1440)
	}
	return fmt.Sprintf("%d dias", m/1440)
}

func clock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("02/01 15:04")
}

const maxLines = 25

func compose(c Settings, typ string, items []Item, now time.Time) Message {
	en := c.Lang == "en"
	t := func(pt, eng string) string {
		if en {
			return eng
		}
		return pt
	}
	var bad, back []string
	for _, i := range items {
		who := clip(i.Name, 60)
		if i.Number != "" {
			who += " (+" + i.Number + ")"
		}
		off := time.Duration(i.Offline) * time.Second
		switch i.Kind {
		case kindBack:
			back = append(back, "• "+who+t(": voltou. Ficou fora "+duration(off, en)+".", ": back online after "+duration(off, en)+"."))
		case kindDown:
			bad = append(bad, "• "+who+t(": fora do ar desde "+clock(i.Since, now)+" ("+duration(off, en)+").", ": offline since "+clock(i.Since, now)+" ("+duration(off, en)+")."))
		case kindLogged:
			bad = append(bad, "• "+who+t(": saiu do aparelho. Precisa ler o QR de novo.", ": logged out of the phone. The QR must be scanned again."))
		case kindBanned:
			bad = append(bad, "• "+who+t(": bloqueio temporário do WhatsApp.", ": temporarily banned by WhatsApp."))
		case kindReplace:
			bad = append(bad, "• "+who+t(": a mesma sessão foi aberta em outro lugar.", ": the same session was opened elsewhere."))
		case kindHealthRed:
			bad = append(bad, "🔴 "+who+t(": risco alto. ", ": high risk. ")+clip(i.Reason, 700))
		case kindHealthYellow:
			bad = append(bad, "🟡 "+who+t(": atenção. ", ": attention. ")+clip(i.Reason, 700))
		case kindHealthGreen:
			back = append(back, "🟢 "+who+t(": voltou ao normal.", ": back to normal."))
		case kindBackup:
			bad = append(bad, t("O backup falhou: ", "The backup failed: ")+clip(i.Reason, 300))
		}
	}
	lines := func(l []string) string {
		if n := len(l) - maxLines; n > 0 {
			l = append(slices.Clone(l[:maxLines]), fmt.Sprintf(t("e mais %d", "and %d more"), n))
		}
		return strings.Join(l, "\n")
	}
	subject := t("Alerta de teste", "Test alert")
	parts := []string{}
	switch {
	case typ == "test":
		parts = append(parts, t("Teste do Inova Conecta Go: os alertas chegam por aqui.", "Inova Conecta Go test: alerts arrive here."))
	case typ == "backup":
		subject = t("Backup falhou", "Backup failed")
		parts = append(parts, "🔴 "+lines(bad))
	case typ == "health":
		subject = t("Saúde do número", "Number health")
		if len(items) == 1 {
			subject += ": " + clip(items[0].Name, 60)
		}
		parts = append(parts, t("Saúde do número", "Number health"), lines(append(bad, back...)))
	case len(bad) == 1:
		subject = t("Conexão com problema: ", "Connection problem: ") + clip(items[slices.IndexFunc(items, func(i Item) bool { return i.Kind != kindBack })].Name, 60)
	case len(bad) > 1:
		subject = fmt.Sprintf(t("%d conexões com problema", "%d connections with problems"), len(bad))
	case len(back) == 1:
		subject = t("Conexão voltou: ", "Connection back online: ") + clip(items[0].Name, 60)
	default:
		subject = fmt.Sprintf(t("%d conexões voltaram", "%d connections back online"), len(back))
	}
	if typ == "connections" {
		if len(bad) > 0 {
			parts = append(parts, "🔴 "+t("Com problema", "Problem")+"\n"+lines(bad))
		}
		if len(back) > 0 {
			parts = append(parts, "🟢 "+t("De volta", "Back online")+"\n"+lines(back))
		}
	}
	text := clip(c.ServerName+"\n\n"+strings.Join(parts, "\n\n"), 3900)
	return Message{Event: "alert", Type: typ, Server: c.ServerName, At: now, Subject: "[" + c.ServerName + "] " + subject,
		Text: text, Content: clip(text, 1900), Items: items}
}

func enqueue(ctx context.Context, db execer, c Settings, m Message) error {
	if m.Items == nil {
		m.Items = []Item{}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	for _, ch := range c.channels() {
		if _, err := db.ExecContext(ctx, `INSERT INTO ic_alert_queue (channel, payload) VALUES ($1, $2)`, ch, string(raw)); err != nil {
			return err
		}
	}
	return nil
}
