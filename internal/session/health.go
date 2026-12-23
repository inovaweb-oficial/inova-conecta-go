// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"hash/fnv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Activity recebe o movimento das conversas com pessoas, para a saúde do número
// (internal/health). who é o número ou, sem ele, "<lid>@lid".
type Activity interface {
	Sent(id, who string, content uint64, now time.Time)
	Received(id, who string, now time.Time)
	Known(id, who string, now time.Time)
}

// SetActivity liga o acompanhamento (antes de abrir as conexões).
func (m *Manager) SetActivity(a Activity) { m.activity = a }

// contentOf diz se a mensagem leva conteúdo novo (edição, apagada, reação e
// voto não levam) e devolve um código do conteúdo, para achar repetição. O
// texto em si não é guardado.
func contentOf(msg *waE2E.Message) (code uint64, ok bool) {
	m := events.UnwrapMessage(msg)
	if m == nil || m.GetProtocolMessage() != nil || m.GetReactionMessage() != nil || m.GetEncReactionMessage() != nil ||
		m.GetPollUpdateMessage() != nil || m.GetPinInChatMessage() != nil || m.GetKeepInChatMessage() != nil || m.GetSecretEncryptedMessage() != nil {
		return 0, false
	}
	text := ""
	for _, t := range []string{m.GetConversation(), m.GetExtendedTextMessage().GetText(), m.GetImageMessage().GetCaption(), m.GetVideoMessage().GetCaption(),
		m.GetDocumentMessage().GetCaption(), m.GetInteractiveMessage().GetBody().GetText(), m.GetButtonsMessage().GetContentText(),
		m.GetListMessage().GetDescription(), m.GetTemplateMessage().GetHydratedTemplate().GetHydratedContentText(), m.GetPollCreationMessage().GetName(), m.GetPollCreationMessageV3().GetName()} {
		if t != "" {
			text = strings.ToLower(strings.Join(strings.Fields(t), " "))
			break
		}
	}
	if text == "" {
		for _, sum := range [][]byte{m.GetImageMessage().GetFileSHA256(), m.GetVideoMessage().GetFileSHA256(), m.GetPtvMessage().GetFileSHA256(),
			m.GetDocumentMessage().GetFileSHA256(), m.GetAudioMessage().GetFileSHA256(), m.GetStickerMessage().GetFileSHA256()} {
			if len(sum) > 0 {
				text = string(sum)
				break
			}
		}
	}
	if text == "" {
		return 0, true
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(text))
	return h.Sum64(), true
}

func isPerson(j types.JID) bool {
	return j.Server == types.DefaultUserServer || j.Server == types.HiddenUserServer
}

// who devolve o número da pessoa ou, sem ele, o LID. "" = a própria conta.
func (s *Session) who(ctx context.Context, jid, alt types.JID) string {
	p, me := s.resolve(ctx, jid, alt), s.me()
	if (p.Phone != "" && p.Phone == me.Phone) || (p.LID != "" && p.LID == me.LID) {
		return ""
	}
	if p.Phone != "" {
		return p.Phone
	}
	return p.LID
}

// noteSent registra um envio pela API; true se ele entra na conta.
func (s *Session) noteSent(ctx context.Context, to types.JID, msg *waE2E.Message) bool {
	if s.m.activity == nil || !isPerson(to) {
		return false
	}
	code, ok := contentOf(msg)
	if !ok {
		return false
	}
	who := s.who(ctx, to, types.JID{})
	if who == "" {
		return false
	}
	s.m.activity.Sent(s.id, who, code, time.Now())
	return true
}

// noteActivity registra uma mensagem recebida, ou mandada pelo celular.
func (s *Session) noteActivity(ctx context.Context, info types.MessageInfo, msg *waE2E.Message) {
	if s.m.activity == nil || info.IsGroup || !isPerson(info.Chat) || onlyHousekeeping(msg) {
		return
	}
	if info.IsFromMe {
		chat := info
		fixDeviceSentChat(s.getClient(), &chat)
		if who := s.who(ctx, chat.Chat, chat.RecipientAlt); who != "" {
			s.m.activity.Known(s.id, who, time.Now())
		}
		return
	}
	if who := s.who(ctx, info.Sender, info.SenderAlt); who != "" {
		s.m.activity.Received(s.id, who, time.Now())
	}
}
