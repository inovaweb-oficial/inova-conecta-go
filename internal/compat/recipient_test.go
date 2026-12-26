// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"testing"
)

func TestFormatNumber(t *testing.T) {
	cases := map[string]string{
		"5545991234568": "554591234568",  // DDD 45, celular com 9: tira o 9
		"5511999990000": "5511999990000", // DDD 11 (< 31): mantém o 9
		"5545330001234": "5545330001234", // fixo (começa com 3): mantém
		"554591234568":  "554591234568",  // já sem o 9: igual
		"5215512345678": "525512345678",  // México: tira o 1 depois do 52
		"5491112345678": "541112345678",  // Argentina: tira o 9 depois do 54
		"14155552671":   "14155552671",   // outros países: igual
	}
	for in, want := range cases {
		if got := formatNumber(in); got != want {
			t.Errorf("formatNumber(%s) = %s, queria %s", in, got, want)
		}
	}
}

func TestParseLoose(t *testing.T) {
	cases := []struct {
		in     string
		format bool
		want   string
	}{
		{"+55 (45) 99123-4568", true, "554591234568@s.whatsapp.net"},
		{"+55 (45) 99123-4568", false, "5545991234568@s.whatsapp.net"},
		{"5545991234568@s.whatsapp.net", true, "554591234568@s.whatsapp.net"},
		{"554591234568:51@s.whatsapp.net", false, "554591234568@s.whatsapp.net"},
		{"10000000000001@lid", true, "10000000000001@lid"},
		{"120363000000000001@g.us", true, "120363000000000001@g.us"},
		{"120363000000000001", true, "120363000000000001@g.us"},           // id de grupo sem @g.us
		{"554591234568-1600000000", true, "554591234568-1600000000@g.us"}, // grupo antigo
	}
	for _, c := range cases {
		got, err := parseLoose(c.in, c.format)
		if err != nil || got.String() != c.want {
			t.Errorf("parseLoose(%q, %v) = %s (%v), queria %s", c.in, c.format, got, err, c.want)
		}
	}
	if _, err := parseLoose("abc", true); err == nil {
		t.Error("texto sem número deveria dar erro")
	}
}

// Grupo vai direto, com ou sem o @g.us: sem perguntar ao WhatsApp se o "número"
// tem conta (o cliente nulo quebraria o teste se a pergunta fosse feita).
func TestResolveRecipientGroup(t *testing.T) {
	h := &Handler{checkExists: true, recipients: newRecipientCache()}
	for in, want := range map[string]string{
		"120363000000000001":           "120363000000000001@g.us",
		"120363000000000001@g.us":      "120363000000000001@g.us",
		"554591234568-1600000000":      "554591234568-1600000000@g.us",
		"554591234568-1600000000@g.us": "554591234568-1600000000@g.us",
	} {
		for _, format := range []bool{true, false} {
			got, err := h.resolveRecipient(context.Background(), nil, "loja", in, &format)
			if err != nil || got.String() != want {
				t.Errorf("resolveRecipient(%q, %v) = %s (%v), queria %s", in, format, got, err, want)
			}
		}
	}
}
