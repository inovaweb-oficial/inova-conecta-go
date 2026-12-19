// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"runtime/debug"

	"inova-conecta-go/internal/metrics"
)

// Um pânico numa goroutine sem proteção derruba o processo inteiro, e com ele
// todas as conexões. Toda rotina em segundo plano da sessão passa por aqui:
// o erro vai para o log e só aquela tarefa é perdida.

// recoverPanic deve ser chamada com defer no início da rotina.
func (s *Session) recoverPanic(task string) {
	if rec := recover(); rec != nil {
		metrics.Inc("inova_conecta_panics_total", "task", task)
		s.log.Error("erro inesperado numa tarefa da conexão; a conexão segue", "tarefa", task, "erro", rec, "pilha", string(debug.Stack()))
	}
}

// goSafe roda fn numa goroutine protegida.
func (s *Session) goSafe(task string, fn func()) {
	go func() {
		defer s.recoverPanic(task)
		fn()
	}()
}
