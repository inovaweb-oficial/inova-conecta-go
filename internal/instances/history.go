// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"time"

	"inova-conecta-go/internal/metrics"
)

// Event é uma mudança de status de uma conexão (histórico para diagnóstico).
type Event struct {
	Status string    `json:"status"`
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at"`
}

// record grava a mudança no histórico, só quando o status é diferente do
// último registrado (reconexões repetidas não enchem a tabela). Falha aqui não
// atrapalha a operação.
func (r *Repository) record(ctx context.Context, id string, status Status, reason string) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO ic_instance_events (instance_id, status, reason)
		SELECT $1, $2, $3 WHERE COALESCE((SELECT status FROM ic_instance_events WHERE instance_id = $1 ORDER BY id DESC LIMIT 1), '') <> $2`,
		id, string(status), reason)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		metrics.Inc("inova_conecta_status_changes_total", "status", string(status))
	}
}

// recorded grava no histórico quando a operação deu certo e devolve o erro dela.
func (r *Repository) recorded(ctx context.Context, id string, status Status, reason string, err error) error {
	if err == nil {
		r.record(ctx, id, status, reason)
	}
	return err
}

// History devolve as últimas mudanças de status (a mais recente primeiro).
func (r *Repository) History(ctx context.Context, id string, limit int) ([]Event, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `SELECT status, reason, at FROM ic_instance_events WHERE instance_id = $1 ORDER BY id DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Status, &e.Reason, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountSince conta quantas vezes a conexão entrou nesses status desde o momento dado.
func (r *Repository) CountSince(ctx context.Context, id string, since time.Time, statuses ...string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM ic_instance_events WHERE instance_id = $1 AND at >= $2 AND status = ANY($3)`,
		id, since, statuses).Scan(&n)
	return n, err
}

// PurgeHistory apaga o histórico com mais de 7 dias.
func (r *Repository) PurgeHistory(ctx context.Context) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM ic_instance_events WHERE at < now() - interval '7 days'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteHistory apaga o histórico de uma conexão (quando ela é apagada).
func (r *Repository) DeleteHistory(ctx context.Context, id string) {
	_, _ = r.db.ExecContext(ctx, `DELETE FROM ic_instance_events WHERE instance_id = $1`, id)
}

// ClearHistory apaga o histórico de status de uma conexão (botão "Limpar" do
// diagnóstico) e devolve quantas mudanças apagou.
func (r *Repository) ClearHistory(ctx context.Context, id string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM ic_instance_events WHERE instance_id = $1`, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
