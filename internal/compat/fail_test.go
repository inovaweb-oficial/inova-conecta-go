// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inova-conecta-go/internal/session"
)

// Erro interno vira "internal error"; "no active session found" continua (é do contrato).
func TestFailErrHidesInternalError(t *testing.T) {
	h := &Handler{log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	rec := httptest.NewRecorder()
	h.failErr(rec, errors.New(`pq: relation "x" does not exist`))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "pq:") {
		t.Fatalf("vazou o erro interno: %d %s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["error"] != "internal error" {
		t.Fatalf("mensagem: %v", got["error"])
	}

	rec = httptest.NewRecorder()
	h.failErr(rec, fmt.Errorf("enviar: %w", session.ErrNotConnected))
	got = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusInternalServerError || got["error"] != "no active session found" {
		t.Fatalf("sem sessão: %d %v", rec.Code, got["error"])
	}
}

// Falha de ENVIO de mensagem devolve o texto real do erro (como a Evolution Go);
// os casos conhecidos seguem as mensagens de sempre.
func TestFailSendShowsRealError(t *testing.T) {
	h := &Handler{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	body := func(rec *httptest.ResponseRecorder) string {
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		s, _ := got["error"].(string)
		return s
	}

	rec := httptest.NewRecorder()
	h.failSend(rec, errors.New("server returned error 479"))
	if rec.Code != http.StatusInternalServerError || body(rec) != "server returned error 479" {
		t.Fatalf("falha de envio deve mostrar o erro real: %d %q", rec.Code, body(rec))
	}

	rec = httptest.NewRecorder()
	h.failSend(rec, fmt.Errorf("enviar: %w", session.ErrNotConnected))
	if rec.Code != http.StatusInternalServerError || body(rec) != "no active session found" {
		t.Fatalf("sem sessão continua igual: %d %q", rec.Code, body(rec))
	}

	// Fora do envio, o erro interno continua escondido.
	rec = httptest.NewRecorder()
	h.failErr(rec, errors.New("server returned error 479"))
	if body(rec) != "internal error" {
		t.Fatalf("fora do envio continua genérico: %q", body(rec))
	}
}
