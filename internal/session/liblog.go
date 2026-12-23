// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	waBinary "go.mau.fi/whatsmeow/binary"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// ParseLevel converte "debug", "info", "warn" ou "error" no nível do slog.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// libLogger liga o log da whatsmeow ao slog, com nível mínimo próprio.
type libLogger struct {
	base   *slog.Logger
	name   func() string // nome atual da conexão (nil fora de uma conexão)
	module string
	min    slog.Level
	onNode func(*waBinary.Node) // recebe cada pacote da conexão (catalog.go)
}

func newLibLogger(base *slog.Logger, level string) *libLogger {
	return &libLogger{base: base, min: ParseLevel(level)}
}

func (l *libLogger) log(level slog.Level, msg string, args ...any) {
	if level < l.min {
		return
	}
	text := fmt.Sprintf(msg, args...)
	if secretNode(text) {
		return
	}
	if level > slog.LevelDebug && harmless(msg, text, args) {
		level = slog.LevelDebug
		if level < l.min {
			return
		}
	}
	module := l.module
	if l.name != nil {
		if module = l.name(); l.module != "" {
			module += "/" + l.module
		}
	}
	l.base.Log(context.Background(), level, text, "modulo", module)
}

// harmless reconhece os avisos da whatsmeow que não pedem ação de ninguém, ou
// que a sessão já registra de um jeito mais claro (missing.go e appstate.go).
// Eles passam a "debug": só aparecem com LIB_LOG_LEVEL=debug.
func harmless(format, text string, args []any) bool {
	switch {
	case strings.HasPrefix(format, "Set status notification has unexpected content"): // recado de contato sem texto
		return true
	case strings.HasPrefix(format, "Unavailable message"), strings.HasPrefix(format, "Missing response in item"): // missing.go
		return true
	case strings.HasPrefix(format, "Warnings while updating hash for"): // detalhe da falha tratada em appstate.go
		return true
	case strings.HasSuffix(format, "clearing stored identity and retrying"): // contato trocou de aparelho: aceita a chave nova e tenta de novo
		return true
	case strings.HasPrefix(format, "Error decrypting message"): // status (story), não conversa
		return strings.Contains(text, " in status@broadcast: ")
	case strings.HasPrefix(format, "Server returned different participant list hash"): // story: o servidor só entrega a parte dos contatos
		return strings.Contains(text, " when sending to status@broadcast")
	case strings.HasPrefix(format, "Failed to sync app state after notification"):
		for _, a := range args {
			if err, ok := a.(error); ok && appStateCorrupted(err) {
				return true
			}
		}
	}
	return false
}

func (l *libLogger) Errorf(msg string, args ...any) { l.log(slog.LevelError, msg, args...) }
func (l *libLogger) Warnf(msg string, args ...any)  { l.log(slog.LevelWarn, msg, args...) }
func (l *libLogger) Infof(msg string, args ...any)  { l.log(slog.LevelInfo, msg, args...) }
func (l *libLogger) Debugf(msg string, args ...any) {
	// A whatsmeow registra todo pacote recebido no log "Recv": é o único ponto em
	// que dá para ver uma notificação que ela não trata.
	if l.onNode != nil && len(args) == 1 && strings.HasSuffix(l.module, "Recv") {
		if n, ok := args[0].(*waBinary.Node); ok {
			l.onNode(n)
		}
	}
	l.log(slog.LevelDebug, msg, args...)
}

// secretNode reconhece os pacotes com códigos de uso único e tokens: nunca vão
// para o log, nem em debug.
func secretNode(text string) bool {
	return strings.Contains(text, "<access_token") || strings.Contains(text, "_nonce") ||
		strings.Contains(text, `xmlns="fb:thrift_iq"`)
}

func (l *libLogger) Sub(module string) waLog.Logger {
	name := module
	if l.module != "" {
		name = l.module + "/" + module
	}
	return &libLogger{base: l.base, name: l.name, module: name, min: l.min, onNode: l.onNode}
}

// forSession é o log de uma conexão: o nome é lido a cada registro, para os
// logs acompanharem a conexão renomeada sem precisar reconectar.
func (l *libLogger) forSession(name func() string, onNode func(*waBinary.Node)) *libLogger {
	return &libLogger{base: l.base, name: name, min: l.min, onNode: onNode}
}

// nameHandler põe o nome atual da conexão em cada registro (mesmo motivo).
type nameHandler struct {
	next slog.Handler
	name func() string
}

func (h *nameHandler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h *nameHandler) Handle(ctx context.Context, r slog.Record) error {
	r = r.Clone()
	r.AddAttrs(slog.String("instancia", h.name()))
	return h.next.Handle(ctx, r)
}

func (h *nameHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &nameHandler{next: h.next.WithAttrs(attrs), name: h.name}
}

func (h *nameHandler) WithGroup(name string) slog.Handler {
	return &nameHandler{next: h.next.WithGroup(name), name: h.name}
}
