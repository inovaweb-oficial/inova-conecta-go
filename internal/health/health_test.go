// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package health

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/secret"
	"inova-conecta-go/internal/session"
)

var now0 = time.Date(2026, 12, 22, 15, 0, 0, 0, time.Local)

func TestEvaluate(t *testing.T) {
	old := now0.AddDate(0, 0, -60)
	cases := []struct {
		name                  string
		n                     Numbers
		since, paired, banned time.Time
		want                  string
		ids                   string
	}{
		{"parado", Numbers{}, old, old, time.Time{}, Green, ""},
		{"25% exatos não avisa", Numbers{Sent: 100, Undelivered: 25}, old, old, time.Time{}, Green, ""},
		{"26% sem entrega", Numbers{Sent: 100, Undelivered: 26}, old, old, time.Time{}, Yellow, "undelivered"},
		{"26%, mas o normal é 20%", Numbers{Sent: 100, Undelivered: 26, NormalUndelivered: .2}, old, old, time.Time{}, Green, ""},
		{"51% sem entrega", Numbers{Sent: 100, Undelivered: 51, NormalUndelivered: .09}, old, old, time.Time{}, Red, "undelivered"},
		{"poucos envios não concluem", Numbers{Sent: 29, Undelivered: 29}, old, old, time.Time{}, Green, ""},
		{"30 contatos novos", Numbers{NewContacts: 30, NormalNewContacts: 10}, old, old, time.Time{}, Yellow, "new_contacts"},
		{"muitos novos, mas é o normal", Numbers{NewContacts: 200, NormalNewContacts: 150}, old, old, time.Time{}, Green, ""},
		{"100 novos, 4x o normal: amarelo", Numbers{NewContacts: 100, NormalNewContacts: 25}, old, old, time.Time{}, Yellow, "new_contacts"},
		{"125 novos, 5x o normal: vermelho", Numbers{NewContacts: 125, NormalNewContacts: 25}, old, old, time.Time{}, Red, "new_contacts"},
		{"quase ninguém responde", Numbers{Called: 40, Replied: 3}, old, old, time.Time{}, Yellow, "replies"},
		{"10% respondem", Numbers{Called: 40, Replied: 4}, old, old, time.Time{}, Green, ""},
		{"mesmo texto 50", Numbers{SameText: 50}, old, old, time.Time{}, Yellow, "same_text"},
		{"mesmo texto 200", Numbers{SameText: 200}, old, old, time.Time{}, Red, "same_text"},
		{"ritmo alto", Numbers{PerMinute: 20}, old, old, time.Time{}, Yellow, "speed"},
		{"três amarelos viram vermelho", Numbers{Called: 40, SameText: 60, PerMinute: 25}, old, old, time.Time{}, Red, "same_text replies speed"},
		{"bloqueio há 2 dias", Numbers{}, old, old, now0.AddDate(0, 0, -2), Red, "banned"},
		{"bloqueio há 3 dias já passou", Numbers{}, old, old, now0.AddDate(0, 0, -3), Green, ""},
		{"conexão nova usa metade", Numbers{NewContacts: 15}, now0.AddDate(0, 0, -8), now0.AddDate(0, 0, -8), time.Time{}, Yellow, "new_contacts"},
		{"conhecendo ignora entrega", Numbers{Sent: 100, Undelivered: 90, PerMinute: 90}, now0.AddDate(0, 0, -3), old, time.Time{}, Learning, ""},
		{"conhecendo avisa texto repetido", Numbers{SameText: 60}, now0.AddDate(0, 0, -3), old, time.Time{}, Yellow, "same_text"},
		{"conhecendo avisa bloqueio", Numbers{}, now0.AddDate(0, 0, -3), old, now0, Red, "banned"},
	}
	for _, c := range cases {
		level, sig := evaluate(c.n, c.since, c.paired, c.banned, now0)
		ids := []string{}
		for _, s := range sig {
			ids = append(ids, s.ID)
			for _, en := range []bool{false, true} {
				if s.Text(en) == s.ID || strings.Contains(s.Text(en), "%!") || s.Hint(en) == "" {
					t.Errorf("%s: texto ruim: %q %q", c.name, s.Text(en), s.Hint(en))
				}
			}
		}
		if level != c.want || strings.Join(ids, " ") != c.ids {
			t.Errorf("%s: %s %v, esperado %s [%s]", c.name, level, ids, c.want, c.ids)
		}
	}
}

// Avisa ao piorar e ao voltar ao verde, sem repetir nem piscar.
func TestApply(t *testing.T) {
	st := state{Level: Green}
	run := []struct {
		min   int
		level string
		shown string
		alert string
	}{
		{0, Green, Green, ""}, {5, Yellow, Yellow, Yellow}, {10, Yellow, Yellow, ""}, {15, Green, Yellow, ""}, {20, Yellow, Yellow, ""},
		{25, Red, Red, Red}, {30, Yellow, Red, ""}, {89, Yellow, Red, ""}, {90, Yellow, Yellow, ""}, {95, Red, Red, ""},
		{100, Green, Red, ""}, {160, Green, Green, Green}, {165, Green, Green, ""}, {170, Red, Red, Red},
	}
	for _, r := range run {
		if a := st.apply(r.level, nil, now0.Add(time.Duration(r.min)*time.Minute)); a != r.alert || st.Level != r.shown {
			t.Errorf("min %d: mostrou %s e avisou %q, esperado %s e %q", r.min, st.Level, a, r.shown, r.alert)
		}
	}
}

func mem() *Service {
	return &Service{salt: []byte("teste"), live: map[string]*activity{}, pending: map[rowKey]*row{}, states: map[string]state{}}
}

func TestActivity(t *testing.T) {
	s := mem()
	if s.key("5545991234567") != s.key("554591234567@s.whatsapp.net") || s.key("5545991234567") == s.key("5545991234568") || s.key("77@lid") == s.key("77") {
		t.Fatal("chave do contato")
	}
	// 60 pessoas com o mesmo texto; 20 delas tinham escrito antes.
	for i := range 20 {
		s.Received("a", fmt.Sprint(5511900000000+i), now0)
	}
	for i := range 60 {
		s.Sent("a", fmt.Sprint(5511900000000+i), 7, now0.Add(time.Duration(i)*time.Second))
		s.Sent("a", fmt.Sprint(5511900000000+i), 7, now0.Add(time.Duration(i)*time.Second)) // repetido para a mesma pessoa
	}
	if same, speed := s.live["a"].measure(now0.Add(2 * time.Minute)); same != 40 || speed != 0 {
		t.Errorf("mesmo texto = %d, ritmo = %d", same, speed)
	}
	if same, _ := s.live["a"].measure(now0.Add(2 * time.Hour)); same != 0 {
		t.Errorf("depois de 1 hora ainda conta: %d", same)
	}
	// Ritmo: 22 por minuto durante 5 minutos; no outro caso falta um minuto.
	for m := range 5 {
		for i := range 22 {
			who := fmt.Sprint(5511800000000 + m*100 + i)
			s.Sent("b", who, uint64(m*100+i+1), now0.Add(time.Duration(m)*time.Minute))
			if m != 2 {
				s.Sent("c", who, 0, now0.Add(time.Duration(m)*time.Minute))
			}
		}
	}
	end := now0.Add(5 * time.Minute)
	if same, speed := s.live["b"].measure(end); same != 1 || speed != 22 {
		t.Errorf("b: mesmo = %d, ritmo = %d", same, speed)
	}
	if _, speed := s.live["c"].measure(end); speed != 0 {
		t.Errorf("c: ritmo = %d", speed)
	}
}

func openDB(t *testing.T) *sql.DB {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("sem TEST_DATABASE_URL")
	}
	db, err := database.Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := session.PrepareStore(context.Background(), db, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return db
}

// O caminho inteiro no banco: conhecer, amarelo, reinício, vermelho, volta ao
// verde, troca de número e exclusão.
func TestFlow(t *testing.T) {
	db, ctx := openDB(t), context.Background()
	box, _ := secret.New("chave-de-teste-123456")
	repo := instances.NewRepository(db, box)
	id := "00000000-0000-4000-8000-00000000aa01"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	clean := func() {
		for _, table := range []string{"ic_message_status", "ic_health_contacts", "ic_health_days", "ic_health_state", "ic_instance_events"} {
			exec(`DELETE FROM `+table+` WHERE instance_id = $1`, id)
		}
		exec(`DELETE FROM ic_instances WHERE id = $1`, id)
	}
	clean()
	defer clean()
	now := time.Now().Truncate(time.Second)
	exec(`INSERT INTO ic_instances (id, name, token_hash, token_enc, jid, status, created_at) VALUES ($1, 'saude', 'h-saude', '', '5511999990000:3@s.whatsapp.net', 'connected', $2)`, id, now.AddDate(0, 0, -60))
	exec(`INSERT INTO ic_message_status (instance_id, message_id, chat, status) VALUES ($1, 'velha', '5511977770000@s.whatsapp.net', 'Sent')`, id)

	var got []Change
	open := func() *Service {
		s, err := New(ctx, db, repo, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		s.Alert = func(_ context.Context, l []Change) error {
			for _, c := range l {
				if c.ID == id {
					got = append(got, c)
				}
			}
			return nil
		}
		return s
	}
	tick := func(s *Service, at time.Time) {
		t.Helper()
		if err := s.tick(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	s := open()
	tick(s, now)
	if s.Level(id) != Learning {
		t.Fatalf("começo: %q", s.Level(id))
	}
	// Quem já tinha recebido mensagem não é contato novo; o desconhecido é.
	s.Sent(id, "5511977770000", 1, now)
	s.Sent(id, "5511966660000", 2, now)
	s.Received(id, "5511966660000", now.Add(time.Minute))
	tick(s, now.Add(5*time.Minute))
	var cold, replied int
	db.QueryRow(`SELECT count(cold_at), count(*) FILTER (WHERE cold_at IS NOT NULL AND replied_at IS NOT NULL) FROM ic_health_contacts WHERE instance_id = $1`, id).Scan(&cold, &replied)
	if cold != 1 || replied != 1 {
		t.Fatalf("contatos novos = %d, responderam = %d", cold, replied)
	}

	// Dez dias depois, com 9% de falha por dia como normal.
	later := now.AddDate(0, 0, 10)
	exec(`UPDATE ic_instances SET updated_at = $2 WHERE id = $1`, id, later)
	for d := 2; d <= 9; d++ {
		exec(`INSERT INTO ic_health_days (instance_id, day, sent, checked, undelivered, new_contacts) VALUES ($1, $2::date, 100, 100, 9, 20)
			ON CONFLICT (instance_id, day) DO UPDATE SET sent = 100, checked = 100, undelivered = 9, new_contacts = 20`, id, later.AddDate(0, 0, -d).Format(time.DateOnly))
	}
	send := func(prefix string, total, ok int, at time.Time) {
		exec(`INSERT INTO ic_message_status (instance_id, message_id, chat, status, counted, created_at, delivered_at)
			SELECT $1, $2 || n, '', 'Sent', TRUE, $4, CASE WHEN n <= $5 THEN $4::timestamptz + interval '1 minute' END FROM generate_series(1, $3::int) n`, id, prefix, total, at, ok)
	}
	send("a", 100, 62, later.Add(-7*time.Hour))
	tick(s, later)
	if s.Level(id) != Yellow || len(got) != 1 || got[0].Level != Yellow || !strings.Contains(got[0].Text(false), "38%") || !strings.Contains(got[0].Text(false), "9%") {
		t.Fatalf("amarelo: %s %+v", s.Level(id), got)
	}
	r, err := s.Report(ctx, id, true, later)
	if err != nil || len(r.Signals) != 1 || !strings.Contains(r.Signals[0].Text, "not delivered") || len(r.Days) < 8 || r.LearningUntil != nil {
		t.Fatalf("relatório: %+v %v", r, err)
	}
	// Reiniciar não repete o aviso.
	s = open()
	tick(s, later.Add(5*time.Minute))
	if s.Level(id) != Yellow || len(got) != 1 {
		t.Fatalf("depois do reinício: %s, %d avisos", s.Level(id), len(got))
	}
	// Bloqueio: vermelho.
	exec(`INSERT INTO ic_instance_events (instance_id, status, at) VALUES ($1, 'banned', $2)`, id, later.Add(6*time.Minute))
	tick(s, later.Add(10*time.Minute))
	if s.Level(id) != Red || len(got) != 2 {
		t.Fatalf("bloqueio: %s, %d avisos", s.Level(id), len(got))
	}
	// Quatro dias depois está tudo bem: espera uma hora e avisa a volta.
	fine := later.AddDate(0, 0, 4)
	exec(`UPDATE ic_instances SET updated_at = $2 WHERE id = $1`, id, fine)
	tick(s, fine)
	if s.Level(id) != Red {
		t.Fatal("melhorou sem esperar")
	}
	// Fora do ar há pouco: mantém a cor.
	exec(`UPDATE ic_instances SET status = 'reconnecting', updated_at = $2 WHERE id = $1`, id, fine.Add(2*time.Hour))
	tick(s, fine.Add(2*time.Hour))
	if s.Level(id) != Red {
		t.Fatal("mudou a cor fora do ar")
	}
	exec(`UPDATE ic_instances SET status = 'connected' WHERE id = $1`, id)
	tick(s, fine.Add(3*time.Hour))
	if s.Level(id) != Green || len(got) != 3 || got[2].Level != Green {
		t.Fatalf("volta: %s, %d avisos", s.Level(id), len(got))
	}
	// Outro número na mesma conexão começa do zero.
	exec(`UPDATE ic_instances SET jid = '5511888880000:1@s.whatsapp.net' WHERE id = $1`, id)
	tick(s, fine.Add(4*time.Hour))
	var left int
	db.QueryRow(`SELECT count(*) FROM ic_health_contacts WHERE instance_id = $1`, id).Scan(&left)
	if s.Level(id) != Learning || left != 0 {
		t.Fatalf("outro número: %s, %d contatos", s.Level(id), left)
	}
	// Conexão apagada não deixa nada para trás.
	if err := repo.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	s.purged = time.Time{}
	tick(s, fine.Add(5*time.Hour))
	db.QueryRow(`SELECT (SELECT count(*) FROM ic_health_state WHERE instance_id = $1) + (SELECT count(*) FROM ic_health_days WHERE instance_id = $1)`, id).Scan(&left)
	if left != 0 || s.Level(id) != "" {
		t.Fatalf("sobrou %d", left)
	}
}

// Recibo que chega antes ou fora de ordem não perde a hora da entrega.
func TestDeliveredAt(t *testing.T) {
	db, ctx := openDB(t), context.Background()
	box, _ := secret.New("chave-de-teste-123456")
	repo := instances.NewRepository(db, box)
	const id = "saude-recibo"
	defer db.Exec(`DELETE FROM ic_message_status WHERE instance_id = $1`, id)
	at := time.Now().Truncate(time.Second)
	if miss, err := repo.UpdateStatus(ctx, id, []string{"m1"}, "Delivered", at); err != nil || len(miss) != 1 {
		t.Fatal(miss, err)
	}
	if err := repo.SaveSent(ctx, id, "m1", "x", "api", true); err != nil {
		t.Fatal(err)
	}
	repo.UpdateStatus(ctx, id, []string{"m1"}, "Read", at.Add(time.Minute))
	if miss, err := repo.UpdateStatus(ctx, id, []string{"m1"}, "Delivered", at); err != nil || len(miss) != 0 {
		t.Fatal(miss, err)
	}
	var status string
	var delivered time.Time
	db.QueryRow(`SELECT status, delivered_at FROM ic_message_status WHERE instance_id = $1`, id).Scan(&status, &delivered)
	if status != "Read" || !delivered.Equal(at) {
		t.Fatal(status, delivered)
	}
}
