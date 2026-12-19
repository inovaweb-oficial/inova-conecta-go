// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"encoding/json"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestWithNinthDigit(t *testing.T) {
	cases := map[string]string{
		"554591234567":  "5545991234567", // celular sem o 9 ganha o 9
		"553136181234":  "553136181234",  // fixo fica como está
		"5545991234567": "5545991234567", // já tem 13 dígitos
		"14155550100":   "14155550100",   // outro país
	}
	for in, want := range cases {
		if got := withNinthDigit(in); got != want {
			t.Errorf("withNinthDigit(%s) = %s, quero %s", in, got, want)
		}
	}
}

func TestQuotedContent(t *testing.T) {
	if got := quotedContent(quotedBody{Text: "olá"}).GetConversation(); got != "olá" {
		t.Fatalf("texto da citação = %q", got)
	}
	msg := quotedContent(quotedBody{Text: "x", Message: json.RawMessage(`{"imageMessage":{"caption":"foto"},"campoNovo":1}`)})
	if msg.GetImageMessage().GetCaption() != "foto" {
		t.Fatalf("mensagem completa não foi usada: %v", msg)
	}
	if quotedContent(quotedBody{}).Conversation == nil {
		t.Fatal("sem conteúdo deve sair vazio, não nulo")
	}
}

func TestQuotedAuthor(t *testing.T) {
	to := types.NewJID("5545991234567", types.DefaultUserServer)
	if got := quotedAuthor(nil, to, quotedBody{Participant: "x@s.whatsapp.net"}); got != "x@s.whatsapp.net" {
		t.Fatalf("autor informado = %s", got)
	}
	if got := quotedAuthor(nil, to, quotedBody{}); got != to.String() {
		t.Fatalf("conversa individual sem autor deveria usar o contato: %s", got)
	}
	group := types.NewJID("123-456", types.GroupServer)
	if got := quotedAuthor(nil, group, quotedBody{}); got != "" {
		t.Fatalf("grupo sem autor = %s", got)
	}
}
