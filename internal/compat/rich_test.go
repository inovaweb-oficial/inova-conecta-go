// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestBuildVCard(t *testing.T) {
	v := buildVCard("João; Silva", "Loja, Centro", "5545991234568")
	for _, want := range []string{`FN:João\; Silva`, `ORG:Loja\, Centro`, "TEL;type=CELL;type=VOICE;waid=5545991234568:+5545991234568\n", "END:VCARD"} {
		if !strings.Contains(v, want) {
			t.Errorf("vCard sem %q:\n%s", want, v)
		}
	}
	if strings.Contains(buildVCard("Ana", "", "1"), "ORG:") {
		t.Error("sem empresa não deve ter ORG")
	}
}

func TestSetContext(t *testing.T) {
	ci := &waE2E.ContextInfo{StanzaID: proto.String("X")}
	doc := &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{
		Message: &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{}},
	}}
	setContext(doc, ci)
	if doc.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage().GetContextInfo().GetStanzaID() != "X" {
		t.Fatal("citação no documento com legenda")
	}
	poll := &waE2E.Message{PollCreationMessage: &waE2E.PollCreationMessage{}, MessageContextInfo: &waE2E.MessageContextInfo{MessageSecret: []byte{1}}}
	setContext(poll, ci)
	if poll.GetPollCreationMessage().GetContextInfo().GetStanzaID() != "X" || len(poll.GetMessageContextInfo().GetMessageSecret()) != 1 {
		t.Fatal("citação na enquete sem apagar o segredo")
	}
	setContext(poll, nil) // sem contexto: não mexe
}
