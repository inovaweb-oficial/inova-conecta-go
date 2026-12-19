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
	module string
	min    slog.Level
}

func newLibLogger(base *slog.Logger, level string) waLog.Logger {
	return &libLogger{base: base, min: ParseLevel(level)}
}

func (l *libLogger) log(level slog.Level, msg string, args ...any) {
	if level < l.min {
		return
	}
	l.base.Log(context.Background(), level, fmt.Sprintf(msg, args...), "modulo", l.module)
}

func (l *libLogger) Errorf(msg string, args ...any) { l.log(slog.LevelError, msg, args...) }
func (l *libLogger) Warnf(msg string, args ...any)  { l.log(slog.LevelWarn, msg, args...) }
func (l *libLogger) Infof(msg string, args ...any)  { l.log(slog.LevelInfo, msg, args...) }
func (l *libLogger) Debugf(msg string, args ...any) { l.log(slog.LevelDebug, msg, args...) }

func (l *libLogger) Sub(module string) waLog.Logger {
	name := module
	if l.module != "" {
		name = l.module + "/" + module
	}
	return &libLogger{base: l.base, module: name, min: l.min}
}
