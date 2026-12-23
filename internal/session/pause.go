// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"errors"

	"go.mau.fi/whatsmeow/types"

	"inova-conecta-go/internal/instances"
)

// Pausa para a mudança de servidor: fecha todas as conexões sem desfazer o
// "volta sozinha", para o backup tirado em seguida subir com elas no servidor
// novo. Aqui, nenhuma abre (nem depois de reiniciar) até alguém retomar: a mesma
// sessão aberta em dois servidores derruba uma à outra e estraga as chaves.

// ErrPaused: as conexões estão paradas para a mudança de servidor.
var ErrPaused = errors.New("as conexões deste servidor estão pausadas (mudança de servidor); retome na aba Backup")

// Paused diz se as conexões estão pausadas.
func (m *Manager) Paused() bool { return m.paused.Load() }

// Pause fecha todas as conexões e devolve quantas estavam abertas.
func (m *Manager) Pause(ctx context.Context) (int, error) {
	if err := m.repo.SetPaused(ctx, true); err != nil {
		return 0, err
	}
	m.paused.Store(true)
	m.mu.Lock()
	list := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		list = append(list, s)
	}
	m.mu.Unlock()
	for _, s := range list {
		s.publish("Disconnected", "", types.JID{}, map[string]any{"reason": "api"})
		m.stop(s)
		_ = m.repo.SetStatus(ctx, s.id, instances.StatusDisconnected, "pausada para a mudança de servidor")
	}
	m.log.Warn("conexões pausadas para a mudança de servidor", "total", len(list))
	return len(list), nil
}

// Resume tira a pausa e reabre as conexões em segundo plano.
func (m *Manager) Resume(ctx context.Context) error {
	if err := m.repo.SetPaused(ctx, false); err != nil {
		return err
	}
	if m.paused.Swap(false) {
		m.log.Info("conexões retomadas")
		go m.RestoreAll(m.ctx)
	}
	return nil
}

// loadPaused lê a pausa gravada (na subida).
func (m *Manager) loadPaused(ctx context.Context) {
	yes, err := m.repo.Paused(ctx)
	if err != nil {
		m.log.Warn("não foi possível ler se as conexões estão pausadas", "erro", err)
	}
	m.paused.Store(yes)
}
