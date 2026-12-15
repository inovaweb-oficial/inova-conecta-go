package panel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPanelRoutes(t *testing.T) {
	mux := http.NewServeMux()
	// Rotas parecidas com as da API, para pegar conflito de padrão no ServeMux.
	mux.HandleFunc("GET /instance/{a}/{b}", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /instances", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /health", func(http.ResponseWriter, *http.Request) {})
	Register(mux)

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	if rec := get("/"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/painel/" {
		t.Fatalf("raiz deve ir para o painel: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	rec := get("/painel/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Inova Conecta Go") || !strings.Contains(rec.Body.String(), "/painel/assets/") {
		t.Fatalf("painel: %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "script-src 'self'") || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("cabeçalhos de segurança")
	}
	for _, f := range []string{"/painel/logo.svg", "/painel/openapi.json"} {
		if rec := get(f); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", f, rec.Code)
		}
	}
}

func TestPanelCacheAndBuildID(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	if cc := get("/painel/").Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("index não pode ficar guardado: %q", cc)
	}
	id := BuildID()
	if !strings.HasPrefix(id, "index-") || !strings.HasSuffix(id, ".js") {
		t.Fatalf("BuildID: %q", id)
	}
	if rec := get("/painel/assets/" + id); rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}
