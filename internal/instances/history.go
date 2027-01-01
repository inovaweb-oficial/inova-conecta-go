// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"database/sql"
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

// QuickReconnect é até quanto tempo fora do ar conta como reconexão rápida: o
// WhatsApp ou a rede fecha a ligação e a biblioteca abre outra em 1 ou 2 s.
const QuickReconnect = 30 * time.Second

// Drops resume as quedas de uma conexão (reinício do serviço não conta).
type Drops struct {
	Total   int           // quedas (mais de QuickReconnect fora) no período inteiro
	Recent  int           // só as recentes
	Last    time.Time     // a última; zero = nenhuma
	Longest time.Duration // quanto durou a mais longa

	Quick       int // reconexões rápidas, à parte das quedas
	QuickRecent int
	QuickLast   time.Time
}

// DropsSince conta as quedas desde since e, dentro delas, as desde recent. Cada
// uma dura até a conexão voltar ou parar; a que ainda não voltou, até agora.
func (r *Repository) DropsSince(ctx context.Context, id string, since, recent time.Time) (Drops, error) {
	var d Drops
	var last, quickLast sql.NullTime
	var longest float64
	err := r.db.QueryRowContext(ctx, `WITH d AS (
			SELECT e.at, extract(epoch FROM COALESCE((SELECT n.at FROM ic_instance_events n
				WHERE n.instance_id = e.instance_id AND n.id > e.id AND n.status NOT IN ($4, $5) ORDER BY n.id LIMIT 1), now()) - e.at)::float8 AS secs
			FROM ic_instance_events e WHERE e.instance_id = $1 AND e.at >= $2 AND e.status = $4)
		SELECT count(*) FILTER (WHERE secs > $6), count(*) FILTER (WHERE secs > $6 AND at >= $3), max(at) FILTER (WHERE secs > $6), COALESCE(max(secs), 0),
			count(*) FILTER (WHERE secs <= $6), count(*) FILTER (WHERE secs <= $6 AND at >= $3), max(at) FILTER (WHERE secs <= $6) FROM d`,
		id, since, recent, string(StatusReconnecting), string(StatusConnecting), QuickReconnect.Seconds()).
		Scan(&d.Total, &d.Recent, &last, &longest, &d.Quick, &d.QuickRecent, &quickLast)
	d.Last, d.QuickLast = last.Time, quickLast.Time
	if d.Total > 0 {
		d.Longest = time.Duration(longest * float64(time.Second))
	}
	return d, err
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
