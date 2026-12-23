// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package panel serve o painel web (Fase 4): páginas estáticas embutidas no
// binário, que falam com a própria API usando a chave informada no login.
package panel

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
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

// contentSecurityPolicy vale para todas as respostas do painel (build do Vite,
// sem script embutido no HTML):
//   - connect-src *: no login dá para digitar a URL da API em outro endereço;
//   - style-src 'unsafe-inline': o React aplica estilos pelo atributo style;
//   - img-src https:: imagens externas por segurança (prévia de mensagens).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; font-src 'self' data:; connect-src *; object-src 'none'; " +
	"base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// setSecurityHeaders põe os cabeçalhos de segurança em toda resposta do painel.
func setSecurityHeaders(h http.Header) {
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", contentSecurityPolicy)
}

// asset é um arquivo do painel pronto para enviar: o original, a versão gzip
// (só textos: js, css, html, json, svg) e a etiqueta (ETag) do conteúdo.
type asset struct {
	plain, gz []byte
	mime, tag string
}

var assets sync.Map // caminho -> *asset (preparado no primeiro pedido)

func loadAsset(name string) *asset {
	if a, ok := assets.Load(name); ok {
		return a.(*asset)
	}
	b, err := files.ReadFile("web/" + name)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(b)
	a := &asset{plain: b, mime: contentType(name), tag: hex.EncodeToString(sum[:8])}
	switch path.Ext(name) {
	case ".js", ".css", ".html", ".json", ".svg":
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(b)
		_ = zw.Close()
		if buf.Len() < len(b) {
			a.gz = buf.Bytes()
		}
	}
	got, _ := assets.LoadOrStore(name, a)
	return got.(*asset)
}

// contentType não depende do sistema: no Windows, o registro pode dizer que
// .js é text/plain e o navegador recusa o painel (nosniff).
func contentType(name string) string {
	switch path.Ext(name) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// serveAsset manda o arquivo comprimido quando o navegador aceita. Sem mudança
// desde a última vez (ETag), responde 304 sem mandar nada.
func serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	a := loadAsset(name)
	if a == nil {
		w.Header().Del("Cache-Control") // um 404 não pode ficar guardado por 1 ano
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.mime)
	body, tag := a.plain, a.tag
	if a.gz != nil {
		h.Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			body, tag = a.gz, a.tag+"-gz"
		}
	}
	h.Set("ETag", `"`+tag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// Register publica o painel em /painel/ e manda a raiz do servidor para ele.
func Register(mux *http.ServeMux) {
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
		setSecurityHeaders(w.Header())
		if p == "" {
			p = "index.html"
		}
		serveAsset(w, r, p)
	}))
	mux.Handle("GET /painel", http.RedirectHandler("/painel/", http.StatusFound))
	mux.Handle("GET /{$}", http.RedirectHandler("/painel/", http.StatusFound))
}
