// Package panel serve o painel web (Fase 4): páginas estáticas embutidas no
// binário, que falam com a própria API usando a chave informada no login.
package panel

import (
	"embed"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"sync"
)

//go:embed web
var files embed.FS

var (
	buildOnce sync.Once
	buildID   string
	entryRe   = regexp.MustCompile(`assets/(index-[A-Za-z0-9_-]+\.js)`)
)

// BuildID é o nome do arquivo principal do painel embutido (muda a cada
// versão nova, porque o nome leva o hash do conteúdo). Vai em GET /health: o
// painel aberto compara com o seu e se atualiza sozinho quando muda.
func BuildID() string {
	buildOnce.Do(func() {
		b, err := files.ReadFile("web/index.html")
		if err != nil {
			return
		}
		if m := entryRe.FindSubmatch(b); m != nil {
			buildID = string(m[1])
		}
	})
	return buildID
}

// Register publica o painel em /painel/ e manda a raiz do servidor para ele.
func Register(mux *http.ServeMux) {
	sub, _ := fs.Sub(files, "web")
	static := http.StripPrefix("/painel/", http.FileServerFS(sub))
	mux.Handle("GET /painel/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Cache:
		//   - arquivos de assets/ têm o hash no nome: guardados por 1 ano (nunca mudam);
		//   - index.html (e a raiz /painel/) NUNCA ficam guardados: uma versão nova
		//     do serviço abre o painel novo sem Shift+F5;
		//   - o resto (openapi.json, logo) sempre confere com o servidor.
		p := strings.TrimPrefix(r.URL.Path, "/painel/")
		switch {
		case strings.HasPrefix(p, "assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case p == "" || p == "index.html":
			w.Header().Set("Cache-Control", "no-store, max-age=0")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; style-src 'self'; script-src 'self'; connect-src *; frame-ancestors 'none'")
		static.ServeHTTP(w, r)
	}))
	mux.Handle("GET /painel", http.RedirectHandler("/painel/", http.StatusFound))
	mux.Handle("GET /{$}", http.RedirectHandler("/painel/", http.StatusFound))
}
