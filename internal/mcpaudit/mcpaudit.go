// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package mcpaudit guarda no banco tudo o que uma IA fez pelo MCP (ferramenta,
// conexão, quem chamou, resultado), para auditar depois. Fica 90 dias.
package mcpaudit

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// Retention: quanto tempo cada registro fica.
const Retention = 90 * 24 * time.Hour

// Entry é uma ação da IA.
type Entry struct {
	ID       int64     `json:"id"`
	At       time.Time `json:"at"`
	Tool     string    `json:"tool"`
	Instance string    `json:"instance,omitempty"`
	Caller   string    `json:"caller"` // "chave global" ou "chave da conexão <nome>"
	Outcome  string    `json:"outcome"`
	Detail   string    `json:"detail,omitempty"`
}

// Store grava e lê o registro.
type Store struct {
	db  *sql.DB
	log *slog.Logger
}

func New(db *sql.DB, log *slog.Logger) *Store { return &Store{db: db, log: log} }

// Add grava sem atrasar a ferramenta (em segundo plano, com tempo limite).
func (s *Store) Add(e Entry) {
	if s == nil || s.db == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO ic_mcp_audit (tool, instance, caller, outcome, detail) VALUES ($1, $2, $3, $4, $5)`,
			cut(e.Tool, 80), cut(e.Instance, 120), cut(e.Caller, 160), cut(e.Outcome, 500), cut(e.Detail, 2000)); err != nil {
			s.log.Warn("não foi possível gravar a auditoria do MCP", "erro", err)
		}
	}()
}

// List devolve os mais recentes primeiro (filtro opcional por ferramenta ou
// conexão: trecho do nome).
func (s *Store) List(ctx context.Context, limit int, filter string) ([]Entry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, tool, instance, caller, outcome, detail FROM ic_mcp_audit
		WHERE $2 = '' OR tool ILIKE '%' || $2 || '%' OR instance ILIKE '%' || $2 || '%'
		ORDER BY id DESC LIMIT $1`, limit, filter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.At, &e.Tool, &e.Instance, &e.Caller, &e.Outcome, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Cleanup apaga o que passou do prazo; roda na subida e uma vez por dia.
func (s *Store) Cleanup(ctx context.Context) {
	if s == nil || s.db == nil {
		return
	}
	run := func() {
		c, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		res, err := s.db.ExecContext(c, `DELETE FROM ic_mcp_audit WHERE at < now() - make_interval(secs => $1)`, Retention.Seconds())
		if err != nil {
			s.log.Warn("limpeza da auditoria do MCP falhou", "erro", err)
			return
		}
		if n, _ := res.RowsAffected(); n > 0 {
			s.log.Info("auditoria do MCP: registros antigos apagados", "quantidade", n)
		}
	}
	run()
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
