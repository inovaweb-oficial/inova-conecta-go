// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package media prepara arquivos para envio: busca (URL, data URI ou base64),
// detecção de tipo, imagens e miniaturas em Go puro, e as conversões que pedem
// o ffmpeg (áudio de voz em ogg/opus, figurinha em WebP, dados de vídeo).
package media

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"inova-conecta-go/internal/netguard"
)

// ErrTooLarge: o arquivo passou do limite configurado (MEDIA_MAX_MB).
var ErrTooLarge = errors.New("file too large")

// Loader busca o conteúdo de uma mídia com limite de tamanho.
type Loader struct {
	max    int64
	client *http.Client
}

func NewLoader(maxBytes int64) *Loader {
	return &Loader{max: maxBytes, client: netguard.Client(90*time.Second, true)} // só internet pública (SSRF)
}

// Max é o limite de tamanho em bytes.
func (l *Loader) Max() int64 { return l.max }

// Load aceita URL http(s), data URI ("data:image/png;base64,...") ou base64
// puro. Devolve os bytes e o tipo informado pela origem (cabeçalho
// Content-Type ou o do data URI), que pode vir vazio.
func (l *Loader) Load(ctx context.Context, src string) ([]byte, string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, "", errors.New("url is required")
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return l.fetch(ctx, src)
	}
	declared := ""
	if strings.HasPrefix(src, "data:") {
		head, payload, found := strings.Cut(src, ",")
		if !found || !strings.HasSuffix(head, ";base64") {
			return nil, "", errors.New("data URI must be base64")
		}
		declared = strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64")
		src = payload
	}
	if int64(base64.StdEncoding.DecodedLen(len(src))) > l.max+3 {
		return nil, "", ErrTooLarge
	}
	data, err := decodeBase64(src)
	if err != nil {
		return nil, "", errors.New("url must be an http(s) URL, data URI or base64")
	}
	if int64(len(data)) > l.max {
		return nil, "", ErrTooLarge
	}
	return data, declared, nil
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
	if data, err := base64.StdEncoding.DecodeString(s); err == nil {
		return data, nil
	}
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

func (l *Loader) fetch(ctx context.Context, url string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := l.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("failed to fetch media from URL: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("failed to fetch media from URL: status %d", resp.StatusCode)
	}
	if resp.ContentLength > l.max {
		return nil, "", ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, l.max+1))
	if err != nil {
		return nil, "", fmt.Errorf("failed to read media: %v", err)
	}
	if int64(len(data)) > l.max {
		return nil, "", ErrTooLarge
	}
	return data, resp.Header.Get("Content-Type"), nil
}
