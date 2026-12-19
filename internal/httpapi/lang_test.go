// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPrefersEnglish(t *testing.T) {
	cases := map[string]bool{
		"":                      false,
		"pt-BR":                 false,
		"pt-BR,en;q=0.8":        false,
		"en":                    true,
		"en-US":                 true,
		"EN-gb,pt;q=0.5":        true,
		"en;q=0.9":              true,
		"english-but-not-a-tag": false,
		" en-US , pt-BR;q=0.7":  true,
		"es-ES,en;q=0.9":        false,
	}
	for h, want := range cases {
		if got := prefersEnglish(h); got != want {
			t.Errorf("prefersEnglish(%q) = %v, quero %v", h, got, want)
		}
	}
}

func TestTranslateError(t *testing.T) {
	cases := map[string]string{
		"conexão não encontrada":                                       "connection not found",
		"evento desconhecido: FOO":                                     "unknown event: FOO",
		"chave de acesso ausente ou inválida":                          "missing or invalid access key",
		"chave de acesso ausente":                                      "missing access key",
		"proxy inválido: proxy: host inválido":                         "invalid proxy: proxy: host inválido",
		"history.from inválido: use AAAA-MM-DD ou data e hora RFC3339": "invalid history.from: use AAAA-MM-DD ou data e hora RFC3339",
		"mensagem que ninguém conhece":                                 "mensagem que ninguém conhece",
	}
	for in, want := range cases {
		if got := translateError(in); got != want {
			t.Errorf("translateError(%q) = %q, quero %q", in, got, want)
		}
	}
}

// Sem cabeçalho a resposta continua em português; com "en", em inglês.
func TestWriteErrorByLanguage(t *testing.T) {
	h := withLang(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "conexão não encontrada")
	}))
	for lang, want := range map[string]string{"": "conexão não encontrada", "pt-BR": "conexão não encontrada", "en-US": "connection not found"} {
		req := httptest.NewRequest(http.MethodGet, "/instances/x", nil)
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var body map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusNotFound || body["error"] != want {
			t.Errorf("lang %q: %d %q, quero 404 %q", lang, rec.Code, body["error"], want)
		}
	}
}

// O canal em tempo real (SSE) usa http.Flusher: o embrulho não pode tirar isso.
func TestLangWriterKeepsFlusher(t *testing.T) {
	flushed := false
	h := withLang(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("a resposta embrulhada perdeu o http.Flusher")
		}
		_, _ = w.Write([]byte("data: x\n\n"))
		f.Flush()
		flushed = true
		if err := http.NewResponseController(w).SetWriteDeadline(timeZero); err != nil && !errors.Is(err, http.ErrNotSupported) {
			t.Fatalf("ResponseController: %v", err)
		}
	}))
	req := httptest.NewRequest(http.MethodGet, "/server/events", nil)
	req.Header.Set("Accept-Language", "en")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !flushed || !rec.Flushed {
		t.Fatal("não fez Flush")
	}
}

var timeZero = time.Time{}

func TestTranslateReason(t *testing.T) {
	en, pt := langWriter{httptest.NewRecorder()}, httptest.NewRecorder()
	cases := map[string]string{
		"serviço reiniciado":            "service restarted",
		"recusada no pareamento: 401":   "rejected during pairing: 401",
		"recusada: 403":                 "rejected: 403",
		"saiu pelo celular: logged out": "logged out from the phone: logged out",
		"motivo desconhecido":           "motivo desconhecido",
	}
	for in, want := range cases {
		if got := translateReason(en, in); got != want {
			t.Errorf("translateReason(en, %q) = %q, quero %q", in, got, want)
		}
		if got := translateReason(pt, in); got != in {
			t.Errorf("translateReason(pt, %q) = %q, quero sem mudança", in, got)
		}
	}
}
