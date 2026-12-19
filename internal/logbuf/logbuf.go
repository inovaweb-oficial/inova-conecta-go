// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package logbuf guarda em memória os últimos registros de log (para a rota
// GET /logs, o painel e o MCP), sem segredos: chaves, senhas e tokens saem
// mascarados.
package logbuf

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Entry é um registro de log.
type Entry struct {
	Time     time.Time         `json:"time"`
	Level    string            `json:"level"`
	Message  string            `json:"message"`
	Instance string            `json:"instance,omitempty"` // nome da conexão, quando o registro é de uma
	Attrs    map[string]string `json:"attrs,omitempty"`
}

// Buffer é um anel com os últimos registros.
type Buffer struct {
	mu    sync.Mutex
	items []Entry
	next  int
	full  bool
}

func New(size int) *Buffer { return &Buffer{items: make([]Entry, size)} }

func (b *Buffer) add(e Entry) {
	b.mu.Lock()
	b.items[b.next] = e
	b.next = (b.next + 1) % len(b.items)
	if b.next == 0 {
		b.full = true
	}
	b.mu.Unlock()
}

// Filter escolhe os registros. Campos vazios não filtram.
type Filter struct {
	Instance string // nome da conexão (igual, sem diferenciar maiúsculas)
	MinLevel slog.Level
	Since    time.Time
	Contains string // trecho na mensagem ou nos atributos
	Limit    int    // máximo devolvido (os mais recentes); 0 = 200
}

// Query devolve os registros mais recentes que passam no filtro, do mais
// antigo para o mais novo.
func (b *Buffer) Query(f Filter) []Entry {
	if f.Limit <= 0 {
		f.Limit = 200
	}
	b.mu.Lock()
	all := make([]Entry, 0, len(b.items))
	if b.full {
		all = append(all, b.items[b.next:]...)
	}
	all = append(all, b.items[:b.next]...)
	b.mu.Unlock()

	needle := strings.ToLower(f.Contains)
	out := []Entry{}
	for i := len(all) - 1; i >= 0 && len(out) < f.Limit; i-- {
		e := all[i]
		if e.Time.IsZero() {
			continue // posição vazia ou registro limpo
		}
		if f.Instance != "" && !strings.EqualFold(e.Instance, f.Instance) {
			continue
		}
		if levelOf(e.Level) < f.MinLevel || (!f.Since.IsZero() && e.Time.Before(f.Since)) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(e.Message+" "+fmt.Sprint(e.Attrs)), needle) {
			continue
		}
		out = append(out, e)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// ClearInstance apaga da memória os registros de uma conexão (botão "Limpar"
// do diagnóstico). Devolve quantos apagou.
func (b *Buffer) ClearInstance(name string) int {
	if name == "" {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for i := range b.items {
		if !b.items[i].Time.IsZero() && strings.EqualFold(b.items[i].Instance, name) {
			b.items[i] = Entry{}
			n++
		}
	}
	return n
}

func levelOf(s string) slog.Level {
	var l slog.Level
	_ = l.UnmarshalText([]byte(s))
	return l
}

// ParseLevel aceita debug, info, warn ou error (vazio = debug, tudo).
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "info":
		return slog.LevelInfo
	case "warn", "warning", "aviso":
		return slog.LevelWarn
	case "error", "erro":
		return slog.LevelError
	}
	return slog.LevelDebug
}

// ---------- handler ----------

// Handler repassa ao handler original e guarda uma cópia no Buffer.
type Handler struct {
	next  slog.Handler
	buf   *Buffer
	attrs []slog.Attr
	group string
}

func NewHandler(next slog.Handler, buf *Buffer) *Handler { return &Handler{next: next, buf: buf} }

func (h *Handler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	e := Entry{Time: r.Time, Level: r.Level.String(), Message: redactText(r.Message), Attrs: map[string]string{}}
	add := func(a slog.Attr) bool {
		key := a.Key
		if h.group != "" {
			key = h.group + "." + key
		}
		val := a.Value.Resolve().String()
		if sensitive(key) {
			val = "***"
		} else {
			val = redactText(val)
		}
		// "instancia" (nossos logs) e "modulo" (biblioteca) dizem de qual conexão é.
		switch key {
		case "instancia":
			e.Instance = val
		case "modulo":
			if e.Instance == "" {
				e.Instance = strings.SplitN(val, "/", 2)[0]
			}
		}
		e.Attrs[key] = val
		return true
	}
	for _, a := range h.attrs {
		add(a)
	}
	r.Attrs(add)
	if len(e.Attrs) == 0 {
		e.Attrs = nil
	}
	h.buf.add(e)
	return h.next.Handle(ctx, r)
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.next = h.next.WithAttrs(attrs)
	c.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &c
}

func (h *Handler) WithGroup(name string) slog.Handler {
	c := *h
	c.next = h.next.WithGroup(name)
	if c.group != "" {
		c.group += "." + name
	} else {
		c.group = name
	}
	return &c
}

var sensitiveKeys = []string{"token", "chave", "key", "senha", "password", "secret", "segredo", "authorization", "apikey"}

func sensitive(key string) bool {
	k := strings.ToLower(key)
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

var (
	urlPassword = regexp.MustCompile(`(://[^:/@\s]+:)[^@\s]+@`)
	longSecret  = regexp.MustCompile(`\b[A-Fa-f0-9]{40,}\b`)
)

// redactText tira senhas de URLs (amqp://u:senha@...) e sequências longas que
// parecem chaves.
func redactText(s string) string {
	s = urlPassword.ReplaceAllString(s, "${1}***@")
	return longSecret.ReplaceAllString(s, "***")
}
