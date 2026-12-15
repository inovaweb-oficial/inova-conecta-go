// Package serverconf guarda configurações do servidor que podem ser trocadas
// pelo painel, sem reiniciar (ligar o MCP, o modo só leitura e o limite de
// mensagens por fila do RabbitMQ). O valor
// fica no banco; as variáveis de ambiente valem só até alguém mudar pelo painel.
package serverconf

import (
	"context"
	"database/sql"
	"strconv"
	"sync/atomic"
)

// Flags são as chaves de liga/desliga, lidas a cada requisição.
type Flags struct {
	db          *sql.DB
	mcpEnabled  atomic.Bool
	mcpReadOnly atomic.Bool
	queueMax    atomic.Int64 // mensagens por fila do RabbitMQ; 0 = sem limite
}

// Load lê o que foi salvo; o que não foi usa o padrão (variáveis de ambiente).
func Load(ctx context.Context, db *sql.DB, mcpEnabled, mcpReadOnly bool, queueMax int) (*Flags, error) {
	f := &Flags{db: db}
	f.mcpEnabled.Store(mcpEnabled)
	f.mcpReadOnly.Store(mcpReadOnly)
	f.queueMax.Store(int64(max(queueMax, 0)))
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM ic_settings WHERE key IN ('mcp_enabled', 'mcp_readonly', 'queue_max_length')`)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return f, err
		}
		switch k {
		case "mcp_enabled":
			f.mcpEnabled.Store(v == "true")
		case "mcp_readonly":
			f.mcpReadOnly.Store(v == "true")
		case "queue_max_length":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				f.queueMax.Store(int64(n))
			}
		}
	}
	return f, rows.Err()
}

func (f *Flags) MCPEnabled() bool  { return f.mcpEnabled.Load() }
func (f *Flags) MCPReadOnly() bool { return f.mcpReadOnly.Load() }

// QueueMaxLength: limite de mensagens por fila do RabbitMQ (0 = sem limite).
func (f *Flags) QueueMaxLength() int { return int(f.queueMax.Load()) }

// SetQueueMaxLength grava o limite (quem chama aplica a política no RabbitMQ).
func (f *Flags) SetQueueMaxLength(ctx context.Context, n int) error {
	if _, err := f.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ('queue_max_length', $1, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, strconv.Itoa(n)); err != nil {
		return err
	}
	f.queueMax.Store(int64(n))
	return nil
}

// SetMCP grava e aplica na hora.
func (f *Flags) SetMCP(ctx context.Context, enabled, readOnly bool) error {
	for k, v := range map[string]bool{"mcp_enabled": enabled, "mcp_readonly": readOnly} {
		val := "false"
		if v {
			val = "true"
		}
		if _, err := f.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, k, val); err != nil {
			return err
		}
	}
	f.mcpEnabled.Store(enabled)
	f.mcpReadOnly.Store(readOnly)
	return nil
}
