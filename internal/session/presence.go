// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Presença ("online") da conta.
//
// Enquanto a conta aparece como online para o servidor, o celular do dono deixa
// de receber notificações (o servidor entende que ele está usando o computador).
// Por isso, com "sempre online" desligado, a conexão:
//   - avisa "offline" ao conectar (o servidor lembra o último estado);
//   - fica online só o tempo do "digitando..." e volta a offline logo depois.

// idleAfter é quanto tempo depois do último "digitando" a conta volta a offline.
const idleAfter = 10 * time.Second

// applyPresence manda ao servidor o estado combinado com a configuração.
func (s *Session) applyPresence() {
	client := s.getClient()
	if client == nil || !client.IsLoggedIn() {
		return
	}
	state := types.PresenceUnavailable
	if p := s.profile.Load(); p != nil && p.Settings.AlwaysOnline {
		state = types.PresenceAvailable
	}
	ctx, cancel := context.WithTimeout(s.m.ctx, 15*time.Second)
	defer cancel()
	if err := client.SendPresence(ctx, state); err != nil {
		s.log.Debug("não foi possível avisar a presença", "estado", state, "erro", err)
	}
}

// Activity deixa a conta online para o "digitando..." aparecer (o servidor só
// repassa de quem está online) e agenda a volta a offline, se "sempre online"
// estiver desligado. Chamadas seguidas só adiam a volta.
func (m *Manager) Activity(ctx context.Context, id string) {
	s := m.get(id)
	if s == nil {
		return
	}
	client := s.getClient()
	if client == nil || !client.IsLoggedIn() {
		return
	}
	_ = client.SendPresence(ctx, types.PresenceAvailable)
	if p := s.profile.Load(); p != nil && p.Settings.AlwaysOnline {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	s.idleTimer = time.AfterFunc(idleAfter, func() {
		defer s.recoverPanic("presença")
		if s.isClosed() {
			return
		}
		s.applyPresence()
	})
}

// pulseEvery é o intervalo do sinal de uso. O WhatsApp desliga o aparelho
// vinculado que fica muito tempo sem uso ("este aparelho será desconectado em
// X dias"); com "sempre online" desligado a conta quase nunca aparece online,
// então a conexão dá um sinal rápido de uso (online por alguns segundos).
const pulseEvery = 20 * time.Hour

// schedulePulse agenda o próximo sinal de uso; cada sinal agenda o seguinte.
func (s *Session) schedulePulse() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if s.pulseTimer != nil {
		s.pulseTimer.Stop()
	}
	s.pulseTimer = time.AfterFunc(pulseEvery, func() {
		defer s.recoverPanic("presença")
		if s.isClosed() {
			return
		}
		if p := s.profile.Load(); p == nil || !p.Settings.AlwaysOnline {
			ctx, cancel := context.WithTimeout(s.m.ctx, 15*time.Second)
			s.m.Activity(ctx, s.id)
			cancel()
		}
		s.schedulePulse()
	})
}
