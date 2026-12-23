// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"net/http"
	"time"

	"inova-conecta-go/internal/health"
)

// SetHealth liga a saúde do número.
func (s *Server) SetHealth(h *health.Service) { s.healthOf = h }

func (s *Server) numberHealth(w http.ResponseWriter, r *http.Request) {
	if s.healthOf == nil {
		writeError(w, http.StatusNotImplemented, "saúde do número indisponível")
		return
	}
	inst, err := s.repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	report, err := s.healthOf.Report(r.Context(), inst.ID, isEnglish(w), time.Now())
	if err != nil {
		s.fail(w, err)
		return
	}
	if inst.JID == "" { // sem número pareado não há o que mostrar
		report.Level, report.Signals = "", []health.SignalView{}
	}
	writeJSON(w, http.StatusOK, report)
}
