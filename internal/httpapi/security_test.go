// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inova-conecta-go/internal/authguard"
)

// Depois de N chaves erradas o IP recebe 429; sem chave não conta; /health e
// o painel continuam abrindo; desbloquear solta na hora.
func TestWithGuard(t *testing.T) {
	g, err := authguard.New(context.Background(), nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.SetSettings(context.Background(), authguard.Settings{MaxFailures: 3, BlockSeconds: 120}); err != nil {
		t.Fatal(err)
	}
	s := &Server{guard: g, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	h := withLang(s.withGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusUnauthorized, "chave de acesso inválida")
	})))
	do := func(path, key, lang string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = "203.0.113.9:4000"
		if key != "" {
			r.Header.Set("apikey", key)
		}
		if lang != "" {
			r.Header.Set("Accept-Language", lang)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for i := 0; i < 5; i++ {
		if c := do("/instances", "", "").Code; c != http.StatusUnauthorized {
			t.Fatalf("sem chave: %d", c)
		}
	}
	for i := 0; i < 3; i++ {
		if c := do("/instances", "errada", "").Code; c != http.StatusUnauthorized {
			t.Fatalf("tentativa %d: %d", i+1, c)
		}
	}
	rec := do("/instances", "errada", "en")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("4ª chamada deveria ser 429 com Retry-After: %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "too many attempts") || !strings.Contains(body, "Security tab") {
		t.Fatalf("mensagem em inglês: %s", body)
	}
	if c := do("/health", "", "").Code; c == http.StatusTooManyRequests {
		t.Fatal("/health abre mesmo bloqueado")
	}
	if c := do("/painel/", "", "").Code; c == http.StatusTooManyRequests {
		t.Fatal("o painel abre mesmo bloqueado")
	}
	g.Unblock("203.0.113.9")
	if c := do("/instances", "errada", "").Code; c != http.StatusUnauthorized {
		t.Fatalf("desbloqueado volta a responder 401: %d", c)
	}
}
