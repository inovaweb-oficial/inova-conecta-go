// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Mensagem que chegou sem conteúdo ou não pôde ser decifrada: a whatsmeow pede
// de novo ao remetente e ao celular da conta. Aqui fica registrado se ela
// chegou depois ou não, com contato e horário, para dar para conferir.

const (
	missingWait = 2 * time.Minute // espera antes de avisar que não chegou
	missingKeep = 24 * time.Hour  // depois do aviso, ainda reconhece a chegada tardia
	missingMax  = 1000            // limite de mensagens acompanhadas por conexão
)

type missingMessages struct {
	mu    sync.Mutex
	items map[types.MessageID]time.Time // quando a falta foi vista
}

// add devolve false se a mensagem já é acompanhada (cada nova tentativa avisa de novo).
func (m *missingMessages) add(id types.MessageID, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, seen := range m.items {
		if now.Sub(seen) > missingKeep {
			delete(m.items, k)
		}
	}
	if _, ok := m.items[id]; ok || len(m.items) >= missingMax {
		return false
	}
	if m.items == nil {
		m.items = map[types.MessageID]time.Time{}
	}
	m.items[id] = now
	return true
}

func (m *missingMessages) has(id types.MessageID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.items[id]
	return ok
}

// take tira a mensagem da lista; true se ela estava faltando.
func (m *missingMessages) take(id types.MessageID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.items[id]
	delete(m.items, id)
	return ok
}

// trackable: status (stories) não é conversa, "ver uma vez" nunca é entregue a
// aparelhos conectados, e o modo "hide" é de reação, voto e edição.
func trackable(evt *events.UndecryptableMessage) bool {
	return evt.Info.Chat.Server != types.BroadcastServer &&
		evt.UnavailableType != events.UnavailableTypeViewOnce &&
		evt.DecryptFailMode != events.DecryptFailHide
}

func (s *Session) onUndecryptable(evt *events.UndecryptableMessage) {
	if !trackable(evt) || !s.missing.add(evt.Info.ID, time.Now()) {
		return
	}
	info := evt.Info
	time.AfterFunc(missingWait, func() {
		defer s.recoverPanic("mensagem sem conteúdo")
		s.reportMissing(info)
	})
}

func (s *Session) reportMissing(info types.MessageInfo) {
	if s.isClosed() || !s.missing.has(info.ID) {
		return
	}
	s.log.Warn("mensagem chegou sem conteúdo e não foi recuperada; confira no celular", s.missingAttrs(info)...)
}

// onRecovered é chamada em toda mensagem recebida: registra a que estava faltando.
func (s *Session) onRecovered(evt *events.Message) {
	if evt.Message == nil || onlyHousekeeping(evt.Message) || !s.missing.take(evt.Info.ID) {
		return
	}
	s.log.Info("mensagem que tinha chegado sem conteúdo foi recuperada", s.missingAttrs(evt.Info)...)
}

func (s *Session) missingAttrs(info types.MessageInfo) []any {
	alt := info.SenderAlt
	if info.IsFromMe {
		alt = info.RecipientAlt
	}
	if info.IsGroup {
		alt = types.JID{}
	}
	chat := s.resolve(s.m.ctx, info.Chat, alt)
	contact := chat.Phone
	if contact == "" {
		contact = info.Chat.String()
	}
	return []any{"conversa", contact, "horario", info.Timestamp.Format("02/01/2006 15:04:05"), "de_mim", info.IsFromMe, "id", info.ID}
}
