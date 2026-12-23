// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package alerts

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"inova-conecta-go/internal/backup"
	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/netguard"
	"inova-conecta-go/internal/secret"
)

func conn(status instances.Status, auto bool, reason string) instances.Instance {
	jid := "5511999990000:3@s.whatsapp.net"
	if status == instances.StatusLoggedOut || status == instances.StatusCreated {
		jid = ""
	}
	return instances.Instance{ID: "a", Name: "loja", JID: jid, Status: status, AutoConnect: auto, StatusReason: reason}
}

// Percorre histórias inteiras e confere só os avisos que saem.
func TestStep(t *testing.T) {
	on, rec, ban, rep := conn("connected", true, ""), conn("reconnecting", true, ""), conn("banned", true, ""), conn("replaced", true, "")
	out, qr := conn("logged_out", false, "saiu pelo celular"), conn("qr", false, "")
	api, stop, boot := conn("logged_out", false, instances.ReasonAPILogout), conn("disconnected", false, "parada pela API"), conn("disconnected", true, "serviço reiniciado")
	type ev struct {
		min  int
		inst instances.Instance
	}
	cases := []struct {
		name  string
		muted bool
		run   []ev
		want  string
	}{
		{"queda curta não avisa", false, []ev{{0, on}, {1, rec}, {4, rec}, {5, on}}, ""},
		{"queda longa avisa uma vez e avisa a volta", false, []ev{{0, on}, {1, rec}, {6, rec}, {20, rec}, {31, on}, {32, on}}, "6:down 31:recovered"},
		{"cai de novo depois de voltar", false, []ev{{0, on}, {1, rec}, {6, rec}, {7, on}, {8, rec}, {12, rec}, {13, rec}}, "6:down 7:recovered 13:down"},
		{"sair do aparelho avisa na hora e a volta depois do QR", false, []ev{{0, on}, {1, out}, {2, qr}, {3, on}}, "1:logged_out 3:recovered"},
		{"bloqueio indo e voltando avisa uma vez", false, []ev{{0, on}, {1, ban}, {2, rec}, {3, ban}, {9, rec}, {10, on}}, "1:banned 10:recovered"},
		{"caída que vira saída avisa as duas", false, []ev{{0, on}, {1, rec}, {6, rec}, {7, out}}, "6:down 7:logged_out"},
		{"aberta em outro lugar", false, []ev{{0, on}, {1, rep}, {9, rep}}, "1:replaced"},
		{"parada pelo painel não avisa", false, []ev{{0, on}, {1, stop}, {30, stop}, {31, on}}, ""},
		{"saída pedida pela API não avisa", false, []ev{{0, on}, {1, api}, {30, qr}, {31, on}}, ""},
		{"caiu, avisou e foi parada: sem aviso de volta", false, []ev{{0, on}, {1, rec}, {6, rec}, {7, stop}, {9, on}}, "6:down"},
		{"problema de antes dos alertas não avisa", false, []ev{{0, out}, {9, out}, {10, qr}, {11, on}}, ""},
		{"já fora do ar ao ligar os alertas avisa", false, []ev{{0, boot}, {5, boot}}, "5:down"},
		{"desligada para esta conexão", true, []ev{{0, on}, {1, rec}, {9, rec}, {10, on}, {11, out}, {12, on}}, ""},
	}
	start := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range cases {
		var st state
		seen := false
		got := []string{}
		for _, e := range c.run {
			now := start.Add(time.Duration(e.min) * time.Minute)
			var item *Item
			var soon bool
			st, item, soon = step(st, seen, e.inst, now, 5*time.Minute, c.muted)
			seen = true
			if item != nil && !soon {
				got = append(got, time.Duration(e.min).String()[:len(time.Duration(e.min).String())-2]+":"+item.Kind)
			}
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: avisou %q, esperado %q", c.name, g, c.want)
		}
	}
}

func TestComposeHealth(t *testing.T) {
	items := []Item{{Kind: kindHealthYellow, Name: "vendas", Number: "5511999990000", Reason: "Motivo. O que fazer."}, {Kind: kindHealthRed, Name: "loja", Reason: "Outro."}, {Kind: kindHealthGreen, Name: "sac"}}
	m := compose(Settings{ServerName: "VPS 1"}, "health", items, time.Now())
	for _, want := range []string{"🟡 vendas (+5511999990000): atenção. Motivo. O que fazer.", "🔴 loja: risco alto. Outro.", "🟢 sac: voltou ao normal."} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("faltou %q em:\n%s", want, m.Text)
		}
	}
	if m = compose(Settings{ServerName: "VPS 1", Lang: "en"}, "health", items[:1], time.Now()); m.Subject != "[VPS 1] Number health: vendas" || !strings.Contains(m.Text, "attention") {
		t.Errorf("inglês: %q %s", m.Subject, m.Text)
	}
}

func TestCompose(t *testing.T) {
	now := time.Now()
	c := Settings{ServerName: "VPS 1", Lang: "pt-BR"}
	m := compose(c, "connections", []Item{
		{Kind: kindDown, Name: "loja", Number: "5511999990000", Since: now.Add(-5 * time.Minute), Offline: 300},
		{Kind: kindBack, Name: "outra", Since: now, Offline: 7500},
	}, now)
	for _, want := range []string{"VPS 1", "loja (+5511999990000): fora do ar desde", "(5 min)", "outra: voltou. Ficou fora 2h05."} {
		if !strings.Contains(m.Text, want) {
			t.Fatalf("faltou %q em:\n%s", want, m.Text)
		}
	}
	if m.Subject != "[VPS 1] Conexão com problema: loja" {
		t.Fatal(m.Subject)
	}
	many := make([]Item, 400)
	for i := range many {
		many[i] = Item{Kind: kindDown, Name: strings.Repeat("nome-", 40), Since: now}
	}
	if m = compose(c, "connections", many, now); !strings.Contains(m.Text, "e mais 375") || len([]rune(m.Text)) > 3900 || len([]rune(m.Content)) > 1900 {
		t.Fatalf("mensagem grande demais: %d", len([]rune(m.Text)))
	}
}

// smtpFake recebe um e-mail e guarda o que chegou.
func smtpFake(t *testing.T) (port int, got func() string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var all strings.Builder
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			io.WriteString(c, "220 ok\r\n")
			data := false
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					break
				}
				mu.Lock()
				all.WriteString(line)
				mu.Unlock()
				switch {
				case data && line == ".\r\n":
					data = false
					io.WriteString(c, "250 ok\r\n")
				case data:
				case strings.HasPrefix(line, "DATA"):
					data = true
					io.WriteString(c, "354 manda\r\n")
				case strings.HasPrefix(line, "QUIT"):
					io.WriteString(c, "221 tchau\r\n")
				default:
					io.WriteString(c, "250 ok\r\n")
				}
			}
			c.Close()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, func() string { mu.Lock(); defer mu.Unlock(); return all.String() }
}

func openDB(t *testing.T) *sql.DB {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	db, err := database.Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

// O caminho inteiro: configurar, cair, avisar nos três canais (com um fora do
// ar no começo), reiniciar o serviço e avisar a volta.
func TestDelivery(t *testing.T) {
	db, ctx := openDB(t), context.Background()
	if err := netguard.Configure("127.0.0.1/32"); err != nil {
		t.Fatal(err)
	}
	defer netguard.Configure("")
	box, _ := secret.New("chave-de-teste-123456")
	repo := instances.NewRepository(db, box)
	clean := func() {
		db.Exec(`DELETE FROM ic_settings WHERE key LIKE 'alerts%' OR key LIKE 'secret_alerts%'`)
		db.Exec(`TRUNCATE ic_alert_state, ic_alert_queue`)
	}
	clean()
	defer clean()

	var mu sync.Mutex
	telegramUp := false
	var tg []map[string]any
	var hooks []Message
	token := "123456:" + strings.Repeat("a", 30)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/bot" + token + "/sendMessage":
			if !telegramUp {
				w.WriteHeader(502)
				return
			}
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			tg = append(tg, b)
			io.WriteString(w, `{"ok":true,"result":{}}`)
		case "/bot" + token + "/getUpdates":
			io.WriteString(w, `{"ok":true,"result":[{"message":{"chat":{"id":-100123,"type":"supergroup","title":"Equipe"}}},{"message":{"chat":{"id":77,"type":"private","first_name":"Ana"}}},{"message":{"chat":{"id":77,"type":"private","first_name":"Ana"}}}]}`)
		case "/hook":
			var m Message
			json.NewDecoder(r.Body).Decode(&m)
			hooks = append(hooks, m)
		default:
			w.WriteHeader(401)
			io.WriteString(w, `{"ok":false,"description":"Unauthorized"}`)
		}
	}))
	defer web.Close()
	port, mails := smtpFake(t)

	newService := func() *Service {
		s := New(db, box, repo, netguard.Client(5*time.Second, false), slog.New(slog.DiscardHandler))
		s.api = web.URL
		return s
	}
	s := newService()
	c := Settings{ServerName: "VPS 1", WaitMinutes: 5, Recovered: true, Backups: true,
		Telegram: TelegramSettings{Enabled: true, ChatID: "77"}, Webhook: WebhookSettings{Enabled: true, URL: web.URL + "/hook"},
		Email: EmailSettings{Enabled: true, Host: "127.0.0.1", Port: port, Security: "none", From: "avisos@exemplo.com", To: []string{"ana@exemplo.com", " ana@exemplo.com "}}}
	if err := s.Save(ctx, c, Secrets{}); err == nil {
		t.Fatal("salvou o Telegram sem token")
	}
	if err := s.Save(ctx, c, Secrets{TelegramToken: token}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Settings(ctx)
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), token) || !got.Telegram.HasToken || len(got.Email.To) != 1 {
		t.Fatalf("configuração: %s", raw)
	}
	bad := c
	bad.Email.To = []string{"ana@exemplo.com\r\nBcc: outro@exemplo.com"}
	if err := s.Save(ctx, bad, Secrets{}); err == nil {
		t.Fatal("aceitou e-mail com quebra de linha")
	}
	if chats, err := s.Chats(ctx, ""); err != nil || len(chats) != 2 || chats[0].ID != "-100123" || chats[1].Title != "Ana" {
		t.Fatalf("chats: %v %v", chats, err)
	}
	other := "654321:" + strings.Repeat("b", 30)
	if _, err := s.Chats(ctx, other); err == nil || strings.Contains(err.Error(), other) {
		t.Fatalf("token errado: %v", err)
	}

	inst, _, err := repo.Create(ctx, instances.CreateParams{Name: "loja"})
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Delete(ctx, inst.ID)
	_ = repo.SetPaired(ctx, inst.ID, "5511999990000:1@s.whatsapp.net")
	_ = repo.SetStatus(ctx, inst.ID, instances.StatusConnected, "")
	now := time.Now()
	at := func(m int) {
		t.Helper()
		if err := s.tick(ctx, now.Add(time.Duration(m)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		s.flush(ctx)
	}
	at(0)
	_ = repo.SetStatus(ctx, inst.ID, instances.StatusReconnecting, "")
	at(1)
	at(5)
	if len(hooks) != 0 {
		t.Fatal("avisou antes da hora")
	}
	at(6)
	at(7)
	if len(hooks) != 1 || hooks[0].Items[0].Kind != kindDown || hooks[0].Items[0].ID != inst.ID || hooks[0].Content == "" {
		t.Fatalf("webhook: %+v", hooks)
	}
	mail := mails()
	if strings.Count(mail, "Subject: ") != 1 || !strings.Contains(mail, "RCPT TO:<ana@exemplo.com>") {
		t.Fatalf("e-mail: %s", mail)
	}
	body := mail[strings.Index(mail, "base64\r\n\r\n")+10:]
	text, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(body[:strings.Index(body, "\r\n.\r\n")], "\r\n", ""))
	if err != nil || !strings.Contains(string(text), "loja (+5511999990000): fora do ar") {
		t.Fatalf("texto do e-mail: %q %v", text, err)
	}
	// Telegram fora do ar: guardado, com o erro à vista e sem o token nele.
	if l := s.Last(ctx); s.Pending(ctx) != 1 || l[Telegram].OK || l[Telegram].Error == "" || strings.Contains(l[Telegram].Error, token) || !l[Webhook].OK {
		t.Fatalf("pendente %d, último %+v", s.Pending(ctx), l)
	}
	// O serviço reinicia: não repete o aviso, entrega o que faltou e avisa a volta.
	telegramUp = true
	db.Exec(`UPDATE ic_alert_queue SET next_attempt_at = now()`)
	s = newService()
	at(20)
	if len(tg) != 1 || tg[0]["chat_id"] != "77" || len(hooks) != 1 {
		t.Fatalf("depois do reinício: telegram %d, webhook %d", len(tg), len(hooks))
	}
	_ = repo.SetStatus(ctx, inst.ID, instances.StatusConnected, "")
	at(31)
	if len(hooks) != 2 || hooks[1].Items[0].Kind != kindBack || hooks[1].Items[0].Offline != 30*60 || len(tg) != 2 {
		t.Fatalf("volta: %+v", hooks[len(hooks)-1])
	}
	// Backup: só avisa quando falha.
	s.BackupResult(backup.Result{At: now, OK: true})
	s.BackupResult(backup.Result{At: now, OK: true, S3Error: "o S3 não respondeu a tempo"})
	s.flush(ctx)
	if len(hooks) != 3 || hooks[2].Type != "backup" || !strings.Contains(hooks[2].Text, "S3") {
		t.Fatalf("backup: %+v", hooks[len(hooks)-1])
	}
	// Mudança de servidor: parar todas não gera aviso.
	_ = repo.SetPaused(ctx, true)
	_ = repo.SetStatus(ctx, inst.ID, instances.StatusDisconnected, "pausada para a mudança de servidor")
	at(40)
	at(90)
	_ = repo.SetPaused(ctx, false)
	if len(hooks) != 3 {
		t.Fatal("avisou durante a mudança de servidor")
	}
}
