// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

// Alertas de conexão fora do ar: configurar, testar e achar o chat do Telegram.
// Só com a chave global.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"inova-conecta-go/internal/alerts"
)

// SetAlerts liga os alertas.
func (s *Server) SetAlerts(a *alerts.Service) { s.alerts = a }

func (s *Server) registerAlerts(route func(string, access, http.HandlerFunc)) {
	on := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.alerts == nil {
				writeError(w, http.StatusNotImplemented, "alertas indisponíveis")
				return
			}
			h(w, r)
		}
	}
	route("GET /server/alerts", globalOnly, on(s.alertsStatus))
	route("PUT /server/alerts", globalOnly, on(s.saveAlerts))
	route("POST /server/alerts/test", globalOnly, on(s.testAlert))
	route("POST /server/alerts/telegram/chats", globalOnly, on(s.telegramChats))
}

type alertsBody struct {
	alerts.Settings
	alerts.Secrets
	Channel string `json:"channel"` // só no teste
}

func (s *Server) alertsError(w http.ResponseWriter, err error) {
	var invalid alerts.InvalidError
	if errors.As(err, &invalid) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.fail(w, err)
}

func (s *Server) alertsStatus(w http.ResponseWriter, r *http.Request) {
	c, err := s.alerts.Settings(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": c, "last": s.alerts.Last(r.Context()), "pending": s.alerts.Pending(r.Context())})
}

func (s *Server) saveAlerts(w http.ResponseWriter, r *http.Request) {
	var in alertsBody
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.alerts.Save(r.Context(), in.Settings, in.Secrets); err != nil {
		s.alertsError(w, err)
		return
	}
	s.log.Info("configuração dos alertas trocada", "telegram", in.Telegram.Enabled, "webhook", in.Webhook.Enabled, "email", in.Email.Enabled, "espera_min", in.WaitMinutes)
	s.alertsStatus(w, r)
}

func (s *Server) testAlert(w http.ResponseWriter, r *http.Request) {
	var in alertsBody
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.alerts.Test(ctx, in.Channel, in.Settings, in.Secrets); err != nil {
		s.alertsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

func (s *Server) telegramChats(w http.ResponseWriter, r *http.Request) {
	var in alerts.Secrets
	if r.ContentLength != 0 && !readJSON(w, r, &in) {
		return
	}
	list, err := s.alerts.Chats(r.Context(), in.TelegramToken)
	if err != nil {
		s.alertsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
