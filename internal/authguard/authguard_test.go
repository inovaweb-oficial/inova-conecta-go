// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package authguard

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

func newGuard(t *testing.T, trusted string) (*Guard, *time.Time) {
	t.Helper()
	g, err := New(context.Background(), nil, trusted, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	g.now = func() time.Time { return now }
	return g, &now
}

func TestBlockAfterMaxFailures(t *testing.T) {
	g, now := newGuard(t, "")
	if err := g.SetSettings(context.Background(), Settings{MaxFailures: 3, BlockSeconds: 120}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		g.Fail("203.0.113.9", "/instances")
	}
	if b, _ := g.Blocked("203.0.113.9"); b {
		t.Fatal("2 falhas não bloqueiam (limite 3)")
	}
	g.Fail("203.0.113.9", "/mcp")
	b, until := g.Blocked("203.0.113.9")
	if !b || !until.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("3ª falha bloqueia por 2 min: %v %v", b, until)
	}
	if list := g.Blocks(); len(list) != 1 || list[0].Failures != 3 || list[0].LastPath != "/mcp" {
		t.Fatalf("lista de bloqueios errada: %+v", list)
	}
	// Outro IP não é afetado.
	if b, _ := g.Blocked("198.51.100.1"); b {
		t.Fatal("outro IP não pode ficar bloqueado")
	}
	// Passou o tempo: libera sozinho.
	*now = now.Add(2*time.Minute + time.Second)
	if b, _ := g.Blocked("203.0.113.9"); b {
		t.Fatal("depois do tempo de bloqueio, libera")
	}
}

func TestFailuresOutsideWindowDoNotCount(t *testing.T) {
	g, now := newGuard(t, "")
	_ = g.SetSettings(context.Background(), Settings{MaxFailures: 3, BlockSeconds: 60})
	g.Fail("203.0.113.9", "/x")
	g.Fail("203.0.113.9", "/x")
	*now = now.Add(61 * time.Second) // as duas primeiras saem da janela de 1 minuto
	g.Fail("203.0.113.9", "/x")
	if b, _ := g.Blocked("203.0.113.9"); b {
		t.Fatal("falhas fora da janela de 1 minuto não contam")
	}
}

func TestUnblockAndAllowList(t *testing.T) {
	g, _ := newGuard(t, "")
	_ = g.SetSettings(context.Background(), Settings{MaxFailures: 1, BlockSeconds: 600})
	g.Fail("203.0.113.9", "/x")
	if !g.Unblock("203.0.113.9") {
		t.Fatal("deveria desbloquear")
	}
	if b, _ := g.Blocked("203.0.113.9"); b {
		t.Fatal("desbloqueado")
	}
	// IP liberado nunca bloqueia; liberar quem já estava bloqueado solta na hora.
	g.Fail("198.51.100.7", "/x")
	if err := g.SetSettings(context.Background(), Settings{MaxFailures: 1, BlockSeconds: 600, AllowIPs: []string{"198.51.100.0/24", "10.0.0.5"}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := g.Blocked("198.51.100.7"); b {
		t.Fatal("liberar o IP solta o bloqueio")
	}
	g.Fail("10.0.0.5", "/x")
	if b, _ := g.Blocked("10.0.0.5"); b {
		t.Fatal("IP liberado nunca bloqueia")
	}
	// 0 desliga o bloqueio.
	_ = g.SetSettings(context.Background(), Settings{MaxFailures: 0, BlockSeconds: 600})
	g.Fail("203.0.113.50", "/x")
	if b, _ := g.Blocked("203.0.113.50"); b {
		t.Fatal("maxFailures 0 desliga")
	}
}

func TestValidate(t *testing.T) {
	bad := []Settings{
		{MaxFailures: -1, BlockSeconds: 600},
		{MaxFailures: 1001, BlockSeconds: 600},
		{MaxFailures: 10, BlockSeconds: 59},
		{MaxFailures: 10, BlockSeconds: 604801},
		{MaxFailures: 10, BlockSeconds: 600, AllowIPs: []string{"não-é-ip"}},
	}
	for _, s := range bad {
		if Validate(s) == "" {
			t.Errorf("deveria recusar %+v", s)
		}
	}
	if msg := Validate(Settings{MaxFailures: 10, BlockSeconds: 120, AllowIPs: []string{"10.0.0.0/8"}}); msg != "" {
		t.Fatal(msg)
	}
}

func TestClientIPTrustedProxy(t *testing.T) {
	g, _ := newGuard(t, "10.0.0.2")
	req := func(remote, xff, xreal string) string {
		r := httptest.NewRequest("GET", "/instances", nil)
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		if xreal != "" {
			r.Header.Set("X-Real-IP", xreal)
		}
		return g.ClientIP(r)
	}
	// Sem proxy de confiança: o cabeçalho é ignorado (senão qualquer um forjaria).
	if ip := req("203.0.113.9:5555", "1.2.3.4", ""); ip != "203.0.113.9" {
		t.Fatalf("cabeçalho de quem não é proxy de confiança não vale: %s", ip)
	}
	// Do proxy de confiança: o IP real vem do X-Forwarded-For (da direita para a esquerda).
	if ip := req("10.0.0.2:5555", "1.2.3.4, 198.51.100.20", ""); ip != "198.51.100.20" {
		t.Fatalf("IP real pelo X-Forwarded-For: %s", ip)
	}
	if ip := req("10.0.0.2:5555", "", "198.51.100.30"); ip != "198.51.100.30" {
		t.Fatalf("IP real pelo X-Real-IP: %s", ip)
	}
	if ip := req("10.0.0.2:5555", "", ""); ip != "10.0.0.2" {
		t.Fatalf("sem cabeçalho, fica o do proxy: %s", ip)
	}
	if ip := req("[::ffff:203.0.113.9]:80", "", ""); ip != "203.0.113.9" {
		t.Fatalf("IPv4 mapeado vira IPv4: %s", ip)
	}
	if _, err := New(context.Background(), nil, "proxy-invalido", nil); err == nil {
		t.Fatal("TRUSTED_PROXIES inválido deve dar erro")
	}
}
