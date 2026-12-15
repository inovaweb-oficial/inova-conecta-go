package config

import "testing"

func base(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("GLOBAL_API_KEY", "chave-global-de-teste-1234")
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
