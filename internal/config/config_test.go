// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package config

import "testing"

func base(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("GLOBAL_API_KEY", "chave-global-de-teste-com-mais-de-32-caracteres")
	t.Setenv("TOKEN_ENCRYPTION_KEY", "chave-de-cripto-de-teste-1234")
}

func TestQRMaxCodes(t *testing.T) {
	base(t)
	t.Setenv("QR_MAX_CODES", "")
	if c, err := Load(); err != nil || c.QRMaxCodes != 4 || c.QRMaxCodesRequested != 0 {
		t.Fatalf("padrão deve ser 4: %+v %v", c.QRMaxCodes, err)
	}
	t.Setenv("QR_MAX_CODES", "2")
	if c, _ := Load(); c.QRMaxCodes != 2 {
		t.Fatalf("2 deve valer: %d", c.QRMaxCodes)
	}
	t.Setenv("QR_MAX_CODES", "12")
	if c, _ := Load(); c.QRMaxCodes != 4 || c.QRMaxCodesRequested != 12 {
		t.Fatalf("acima de 4 vira 4: %d (pedido %d)", c.QRMaxCodes, c.QRMaxCodesRequested)
	}
	t.Setenv("QR_MAX_CODES", "0")
	if _, err := Load(); err == nil {
		t.Fatal("0 deve dar erro")
	}
}

func TestGlobalKeyMinLength(t *testing.T) {
	base(t)
	t.Setenv("GLOBAL_API_KEY", "curta-com-31-caracteres-1234567")
	if _, err := Load(); err == nil {
		t.Fatal("chave global com menos de 32 caracteres deve dar erro")
	}
	t.Setenv("GLOBAL_API_KEY", "exatamente-32-caracteres-1234567")
	if _, err := Load(); err != nil {
		t.Fatalf("32 caracteres deve valer: %v", err)
	}
}

func TestOutboundProtectionDefaultOff(t *testing.T) {
	base(t)
	t.Setenv("OUTBOUND_PROTECTION", "")
	if c, _ := Load(); c.OutboundProtection {
		t.Fatal("a proteção de endereços internos vem desligada por padrão")
	}
	t.Setenv("OUTBOUND_PROTECTION", "true")
	if c, _ := Load(); !c.OutboundProtection {
		t.Fatal("OUTBOUND_PROTECTION=true liga no início")
	}
}

func TestHeartbeatURL(t *testing.T) {
	cases := map[string]string{
		"":                           DefaultHeartbeatURL,
		"  ":                         DefaultHeartbeatURL,
		"off":                        "",
		"OFF":                        "",
		"false":                      "",
		"0":                          "",
		"none":                       "",
		"https://meu.exemplo/hb.php": "https://meu.exemplo/hb.php",
	}
	for in, want := range cases {
		if got := heartbeatURL(in); got != want {
			t.Errorf("heartbeatURL(%q) = %q; quero %q", in, got, want)
		}
	}
}
