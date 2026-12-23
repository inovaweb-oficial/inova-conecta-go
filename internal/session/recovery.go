// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"errors"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"

	"inova-conecta-go/internal/instances"
)

// Retomada de conexões pareadas que a whatsmeow desistiu de reconectar.
//
// A biblioteca reconecta sozinha quedas comuns. Em dois casos ela para de vez:
// recusa de conexão "desconhecida" e versão do cliente recusada (405). Sem
// retomada, a conexão ficaria parada até alguém pedir conexão de novo. Aqui a
// sessão é fechada por inteiro (sem cliente velho para trás) e reaberta do zero
// depois de uma espera crescente. Só retoma se a conexão continuar valendo:
// pareada, com volta automática ligada e sem outra sessão aberta.

var restartDelays = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}

// restartLater agenda a reabertura da conexão.
func (m *Manager) restartLater(id, reason string) {
	m.mu.Lock()
	attempt := m.retries[id]
	m.retries[id] = attempt + 1
	m.mu.Unlock()

	delay := restartDelays[min(attempt, len(restartDelays)-1)]
	m.log.Warn("conexão será reaberta", "id", id, "motivo", reason, "em", delay.String(), "tentativa", attempt+1)
	time.AfterFunc(delay, func() {
		defer func() {
			if rec := recover(); rec != nil {
				m.log.Error("erro inesperado ao reabrir a conexão", "id", id, "erro", rec)
			}
		}()
		m.restartNow(id)
	})
}

func (m *Manager) restartNow(id string) {
	if m.ctx.Err() != nil || m.Paused() || m.get(id) != nil {
		return // desligando, ou alguém já reconectou
	}
	inst, err := m.repo.Get(m.ctx, id)
	if err != nil || !inst.AutoConnect || inst.JID == "" {
		return // apagada, parada pela API ou sem pareamento
	}
	s, created := m.getOrCreate(inst)
	if !created {
		return
	}
	if err := s.start(inst, false); err != nil {
		m.remove(s)
		s.log.Warn("não foi possível reabrir a conexão", "erro", err)
		switch {
		case errors.Is(err, errNotPaired):
			_ = m.repo.ClearSession(m.ctx, id, instances.StatusLoggedOut, "chaves da sessão não encontradas")
			return
		case errors.Is(err, errSessionClosed):
			return
		}
		m.restartLater(id, "falha ao reabrir: "+err.Error())
	}
}

// connectedOK zera a contagem de tentativas.
func (m *Manager) connectedOK(id string) {
	m.mu.Lock()
	delete(m.retries, id)
	m.mu.Unlock()
}

// refreshWAVersion busca a versão atual do WhatsApp Web e passa a usá-la
// (vale para todas as conexões). No máximo uma busca a cada 10 minutos.
func (m *Manager) refreshWAVersion() {
	m.mu.Lock()
	if time.Since(m.versionCheckedAt) < 10*time.Minute {
		m.mu.Unlock()
		return
	}
	m.versionCheckedAt = time.Now()
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
	defer cancel()
	latest, err := whatsmeow.GetLatestVersion(ctx, nil)
	if err != nil {
		m.log.Warn("não foi possível buscar a versão atual do WhatsApp Web", "erro", err)
		return
	}
	current := store.GetWAVersion()
	if !current.LessThan(*latest) {
		return
	}
	store.SetWAVersion(*latest)
	m.log.Warn("versão do cliente atualizada", "antes", current.String(), "agora", latest.String())
}
