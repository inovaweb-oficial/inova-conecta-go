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

func TestExpirationOf(t *testing.T) {
	text := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("oi"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(86400)},
	}}
	if s, ok := expirationOf(text); !ok || s != 86400 {
		t.Fatalf("texto: %d %v", s, ok)
	}
	off := &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_EPHEMERAL_SETTING.Enum(), EphemeralExpiration: proto.Uint32(0),
	}}
	if s, ok := expirationOf(off); !ok || s != 0 {
		t.Fatalf("desligar: %d %v", s, ok)
	}
	if _, ok := expirationOf(&waE2E.Message{Conversation: proto.String("oi")}); ok {
		t.Fatal("mensagem sem contexto não informa o tempo")
	}
}
