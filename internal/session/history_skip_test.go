// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestSkipHistoryChat(t *testing.T) {
	cases := []struct {
		jid  types.JID
		want bool
	}{
		{types.NewJID("0", types.DefaultUserServer), true},             // avisos do WhatsApp
		{types.NewJID("0", types.LegacyUserServer), true},              //
		{types.NewJID("1807055946647697", types.BotServer), true},      // Meta AI
		{types.NewJID("554598765432", types.DefaultUserServer), false}, // pessoa
		{types.NewJID("95688297816086", types.HiddenUserServer), false},
		{types.NewJID("120363000000000002", types.GroupServer), false},
	}
	for _, c := range cases {
		if got := skipHistoryChat(c.jid); got != c.want {
			t.Errorf("skipHistoryChat(%s) = %v, quero %v", c.jid, got, c.want)
		}
	}
}
