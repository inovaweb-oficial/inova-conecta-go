// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestContentOf(t *testing.T) {
	text := func(s string) *waE2E.Message { return &waE2E.Message{Conversation: proto.String(s)} }
	a, ok := contentOf(text("Oferta  do DIA"))
	b, _ := contentOf(&waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("oferta do dia")}})
	c, _ := contentOf(text("outra coisa"))
	if !ok || a == 0 || a != b || a == c {
		t.Errorf("texto: %d %d %d", a, b, c)
	}
	img := func(sum string) *waE2E.Message {
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{FileSHA256: []byte(sum)}}
	}
	if x, _ := contentOf(img("1")); x == 0 || func() bool { y, _ := contentOf(img("2")); return x == y }() {
		t.Error("foto sem legenda deve ser comparada pelo arquivo")
	}
	if code, ok := contentOf(&waE2E.Message{LocationMessage: &waE2E.LocationMessage{}}); code != 0 || !ok {
		t.Error("localização conta como envio, sem comparar o conteúdo")
	}
	for _, m := range []*waE2E.Message{{ProtocolMessage: &waE2E.ProtocolMessage{}}, {ReactionMessage: &waE2E.ReactionMessage{}}, {PinInChatMessage: &waE2E.PinInChatMessage{}}} {
		if _, ok := contentOf(m); ok {
			t.Errorf("não deveria contar: %v", m)
		}
	}
}
