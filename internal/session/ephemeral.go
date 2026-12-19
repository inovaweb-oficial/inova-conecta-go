// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Mensagens temporárias.
//
// Numa conversa com mensagens temporárias ligadas, toda mensagem precisa sair
// com o tempo da conversa (ContextInfo.Expiration). Sem isso, quem recebe vê
// "esta mensagem não vai desaparecer; a pessoa pode estar usando uma versão
// antiga". O tempo é aprendido das mensagens da própria conversa (do contato
// ou do celular) e do aviso de troca do tempo, e fica salvo no banco para
// valer depois de reiniciar. Em grupo, vale o tempo do grupo.

type ephemeralCache struct {
	mu    sync.Mutex
	items map[string]uint32 // conversa → segundos (0 = desligado), já lido do banco
}

// expirationOf diz se a mensagem informa o tempo da conversa, e qual.
func expirationOf(msg *waE2E.Message) (uint32, bool) {
	if msg == nil {
		return 0, false
	}
	if pm := msg.GetProtocolMessage(); pm != nil {
		if pm.GetType() == waE2E.ProtocolMessage_EPHEMERAL_SETTING {
			return pm.GetEphemeralExpiration(), true
		}
		return 0, false
	}
	var (
		seconds uint32
		found   bool
	)
	msg.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Kind() != protoreflect.MessageKind || fd.IsList() || fd.IsMap() {
			return true
		}
		sub := v.Message()
		field := sub.Descriptor().Fields().ByName("contextInfo")
		if field == nil || !sub.Has(field) {
			return true
		}
		ci, ok := sub.Get(field).Message().Interface().(*waE2E.ContextInfo)
		if !ok || ci.Expiration == nil {
			return true
		}
		seconds, found = ci.GetExpiration(), true
		return false
	})
	return seconds, found
}

// learnEphemeral guarda o tempo informado pela mensagem (se informar).
func (s *Session) learnEphemeral(msg *waE2E.Message, chats ...types.JID) {
	seconds, ok := expirationOf(msg)
	if !ok {
		return
	}
	for _, chat := range chats {
		if chat.IsEmpty() || chat.Server == types.GroupServer || chat.Server == types.BroadcastServer {
			continue
		}
		key := chat.ToNonAD().String()
		s.ephemeral.mu.Lock()
		if s.ephemeral.items == nil {
			s.ephemeral.items = map[string]uint32{}
		}
		old, known := s.ephemeral.items[key]
		s.ephemeral.items[key] = seconds
		s.ephemeral.mu.Unlock()
		if known && old == seconds {
			continue
		}
		s.goSafe("mensagens temporárias", func() {
			ctx, cancel := context.WithTimeout(s.m.ctx, 10*time.Second)
			defer cancel()
			if err := s.m.repo.SetEphemeral(ctx, s.id, key, seconds); err != nil {
				s.log.Warn("não foi possível guardar o tempo das mensagens temporárias", "erro", err)
			}
		})
	}
}

// Ephemeral devolve o tempo das mensagens temporárias da conversa (0 = desligado).
func (m *Manager) Ephemeral(ctx context.Context, id string, chat types.JID) uint32 {
	s := m.get(id)
	if s == nil || chat.IsEmpty() {
		return 0
	}
	switch chat.Server {
	case types.GroupServer:
		if info := s.groupInfo(ctx, chat); info != nil && info.IsEphemeral {
			return info.DisappearingTimer
		}
		return 0
	case types.BroadcastServer, types.NewsletterServer:
		return 0
	}
	key := chat.ToNonAD().String()
	s.ephemeral.mu.Lock()
	seconds, known := s.ephemeral.items[key]
	s.ephemeral.mu.Unlock()
	if known {
		return seconds
	}
	seconds, err := m.repo.Ephemeral(ctx, id, key)
	if err != nil {
		return 0 // na dúvida, sai sem tempo (como antes)
	}
	s.ephemeral.mu.Lock()
	if s.ephemeral.items == nil {
		s.ephemeral.items = map[string]uint32{}
	}
	if len(s.ephemeral.items) > 20000 {
		s.ephemeral.items = map[string]uint32{}
	}
	s.ephemeral.items[key] = seconds
	s.ephemeral.mu.Unlock()
	return seconds
}
