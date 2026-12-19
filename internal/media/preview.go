// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package media

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// LinkPreview são os dados da prévia de um link.
type LinkPreview struct {
	Title       string
	Description string
	Image       string // endereço absoluto da imagem (og:image)
}

var urlRe = regexp.MustCompile(`https?://[^\s<>"']+`)

// FindURL devolve o primeiro endereço http(s) do texto.
func FindURL(text string) string {
	return strings.TrimRight(urlRe.FindString(text), ".,;:!?)")
}

// FetchPreview lê título, descrição e imagem da página (Open Graph primeiro).
// Lê no máximo 1 MB do HTML.
func (l *Loader) FetchPreview(ctx context.Context, pageURL string) (LinkPreview, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return LinkPreview{}, err
	}
	// Muitos sites só entregam as marcas Open Graph para robôs de prévia.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; InovaConectaGo/1.0; link preview)")
	resp, err := l.client.Do(req)
	if err != nil {
		return LinkPreview{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return LinkPreview{}, &statusError{code: resp.StatusCode}
	}
	p := parsePreview(io.LimitReader(resp.Body, 1<<20))
	if p.Image != "" {
		if base, err := url.Parse(resp.Request.URL.String()); err == nil {
			if ref, err := url.Parse(p.Image); err == nil {
				p.Image = base.ResolveReference(ref).String()
			}
		}
	}
	return p, nil
}

type statusError struct{ code int }

func (e *statusError) Error() string { return "link preview: status " + http.StatusText(e.code) }

func parsePreview(r io.Reader) LinkPreview {
	var p LinkPreview
	var title string
	z := html.NewTokenizer(r)
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			if p.Title == "" {
				p.Title = strings.TrimSpace(title)
			}
			return p
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			switch t.Data {
			case "title":
				inTitle = true
			case "meta":
				var key, content string
				for _, a := range t.Attr {
					switch strings.ToLower(a.Key) {
					case "property", "name":
						key = strings.ToLower(a.Val)
					case "content":
						content = strings.TrimSpace(a.Val)
					}
				}
				if content == "" {
					continue
				}
				switch key {
				case "og:title":
					p.Title = content
				case "og:description":
					p.Description = content
				case "description":
					if p.Description == "" {
						p.Description = content
					}
				case "og:image", "og:image:url", "og:image:secure_url":
					if p.Image == "" {
						p.Image = content
					}
				}
			}
		case html.TextToken:
			if inTitle && title == "" {
				title = string(z.Text())
			}
		case html.EndTagToken:
			if t := z.Token(); t.Data == "title" {
				inTitle = false
			} else if t.Data == "head" {
				if p.Title == "" {
					p.Title = strings.TrimSpace(title)
				}
				return p
			}
		}
	}
}
