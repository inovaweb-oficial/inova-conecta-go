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
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// Ajustes das conversas (fixar, arquivar, silenciar, etiquetas, nomes dos
// contatos) chegam em coleções com versão e conferência. Se a cópia guardada
// não bate mais com a do servidor, toda mudança nova falha do mesmo jeito, para
// sempre. Aqui a coleção é refeita: primeiro baixando tudo de novo do servidor
// e, se ainda não bater, pedindo uma cópia ao celular.

// appStateRepairEvery é o intervalo mínimo entre dois consertos da mesma coleção.
const appStateRepairEvery = 6 * time.Hour

// appStateClient é a parte da whatsmeow usada no conserto (trocada nos testes).
type appStateClient interface {
	FetchAppState(ctx context.Context, name appstate.WAPatchName, fullSync, onlyIfNotSynced bool) error
	SendPeerMessage(ctx context.Context, message *waE2E.Message) (whatsmeow.SendResponse, error)
}

// appStateCorrupted diz se o erro é de conferência (e não de rede, limite ou
// chave que ainda vai chegar, que se resolvem sozinhos).
func appStateCorrupted(err error) bool {
	return errors.Is(err, appstate.ErrMismatchingLTHash) ||
		errors.Is(err, appstate.ErrMismatchingPatchMAC) ||
		errors.Is(err, appstate.ErrMismatchingContentMAC) ||
		errors.Is(err, appstate.ErrMismatchingIndexMAC)
}

// onAppStateError começa o conserto. O aviso chega com a trava de sincronização
// da whatsmeow presa: o trabalho precisa ir para outra goroutine.
func (s *Session) onAppStateError(evt *events.AppStateSyncError) {
	client := s.getClient()
	if client == nil || !appStateCorrupted(evt.Error) || !s.claimAppStateRepair(evt.Name, time.Now()) {
		return
	}
	s.goSafe("sincronização dos ajustes", func() { s.repairAppState(client, evt.Name) })
}

func (s *Session) claimAppStateRepair(name appstate.WAPatchName, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.appStateRepairs[name]; ok && now.Sub(last) < appStateRepairEvery {
		return false
	}
	if s.appStateRepairs == nil {
		s.appStateRepairs = map[appstate.WAPatchName]time.Time{}
	}
	s.appStateRepairs[name] = now
	return true
}

func (s *Session) repairAppState(client appStateClient, name appstate.WAPatchName) {
	ctx, cancel := context.WithTimeout(s.m.ctx, 2*time.Minute)
	defer cancel()
	s.log.Info("ajustes das conversas fora de sincronia; baixando de novo", "colecao", string(name))
	err := client.FetchAppState(ctx, name, true, false)
	if err == nil {
		s.log.Info("ajustes das conversas sincronizados de novo", "colecao", string(name))
		return
	}
	if !appStateCorrupted(err) {
		// Rede ou limite do servidor: a próxima mudança já baixa tudo de novo.
		s.log.Warn("não foi possível baixar os ajustes das conversas; tenta de novo na próxima mudança", "colecao", string(name), "erro", err)
		return
	}
	if _, err := client.SendPeerMessage(ctx, whatsmeow.BuildAppStateRecoveryRequest(name)); err != nil {
		s.log.Warn("não foi possível pedir ao celular a cópia dos ajustes das conversas", "colecao", string(name), "erro", err)
		return
	}
	// A resposta é aplicada pela whatsmeow e chega como AppStateSyncComplete (Recovery).
	s.log.Info("cópia dos ajustes das conversas pedida ao celular", "colecao", string(name))
}
