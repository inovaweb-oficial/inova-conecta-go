// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"inova-conecta-go/internal/heartbeat"
)

// SetContact liga o e-mail de contato opcional e o sinal de vida.
func (s *Server) SetContact(c *heartbeat.Service) { s.contact = c }

// registerSetup: rotas abertas (sem chave) da tela de boas-vindas do painel.
// Só dizem a situação (nunca o e-mail) e só aceitam resposta uma vez.
func (s *Server) registerSetup(mux *http.ServeMux) {
	mux.HandleFunc("GET /setup/email", s.getSetupEmail)
	mux.HandleFunc("POST /setup/email", s.postSetupEmail)
}

func (s *Server) getSetupEmail(w http.ResponseWriter, _ *http.Request) {
	state := heartbeat.StateSkipped // sem o serviço: a tela não aparece
	if s.contact != nil {
		state = s.contact.State()
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": state})
}

func (s *Server) postSetupEmail(w http.ResponseWriter, r *http.Request) {
	if s.contact == nil {
		writeError(w, http.StatusNotFound, "recurso desligado")
		return
	}
	var body struct {
		Email string `json:"email"`
		Skip  bool   `json:"skip"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if !body.Skip && body.Email == "" {
		writeError(w, http.StatusBadRequest, "informe o e-mail ou skip: true")
		return
	}
	email := body.Email
	if body.Skip {
		email = ""
	}
	if err := s.contact.Welcome(r.Context(), email); err != nil {
		s.contactError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": s.contact.State()})
}

func (s *Server) getServerEmail(w http.ResponseWriter, _ *http.Request) {
	if s.contact == nil {
		writeError(w, http.StatusNotFound, "recurso desligado")
		return
	}
	writeJSON(w, http.StatusOK, s.contact.Status())
}

func (s *Server) putServerEmail(w http.ResponseWriter, r *http.Request) {
	if s.contact == nil {
		writeError(w, http.StatusNotFound, "recurso desligado")
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if err := s.contact.SetEmail(r.Context(), body.Email); err != nil {
		s.contactError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.contact.Status())
}

func (s *Server) contactError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, heartbeat.ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, heartbeat.ErrAlreadyAnswered), errors.Is(err, heartbeat.ErrAlreadySaved):
		writeError(w, http.StatusConflict, err.Error())
	default:
		s.log.Error("falha ao salvar o e-mail de contato", "erro", err)
		writeError(w, http.StatusInternalServerError, "erro interno")
	}
}
