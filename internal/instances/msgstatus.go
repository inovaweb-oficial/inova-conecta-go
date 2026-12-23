// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// MessageStatus é o status de uma mensagem enviada pela API (formato da rota
// /message/status da Evolution Go).
type MessageStatus struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
	Timestamp string `json:"timestamp"`
	Status    string `json:"status"`
	Source    string `json:"source"`
}

// SaveSent grava a mensagem enviada com status "Sent". counted: entra na conta
// da saúde do número (conteúdo novo para uma pessoa).
func (r *Repository) SaveSent(ctx context.Context, instanceID, messageID, chat, source string, counted bool) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO ic_message_status (instance_id, message_id, chat, status, source, counted) VALUES ($1, $2, $3, 'Sent', $4, $5)
		 ON CONFLICT (instance_id, message_id) DO NOTHING`, instanceID, messageID, chat, source, counted)
	return err
}

// UpdateStatus aplica um recibo ("Delivered" ou "Read") às mensagens enviadas
// pela API. Nunca volta de "Read" para "Delivered". at é a hora do recibo.
// Devolve quantas mensagens não foram achadas.
func (r *Repository) UpdateStatus(ctx context.Context, instanceID string, messageIDs []string, status string, at time.Time) (missing []string, err error) {
	for _, id := range messageIDs {
		res, err := r.db.ExecContext(ctx,
			`UPDATE ic_message_status SET status = CASE WHEN status = 'Read' THEN status ELSE $3 END, updated_at = now(), delivered_at = LEAST(delivered_at, $4)
			 WHERE instance_id = $1 AND message_id = $2`,
			instanceID, id, status, at)
		if err != nil {
			return missing, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			missing = append(missing, id)
		}
	}
	return missing, nil
}

func (r *Repository) GetStatus(ctx context.Context, instanceID, messageID string) (MessageStatus, error) {
	var s MessageStatus
	var updated time.Time
	err := r.db.QueryRowContext(ctx,
		`SELECT message_id, status, source, updated_at FROM ic_message_status WHERE instance_id = $1 AND message_id = $2`,
		instanceID, messageID).Scan(&s.MessageID, &s.Status, &s.Source, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	s.ID = s.MessageID
	s.Timestamp = updated.Format(time.RFC3339)
	return s, err
}

// PurgeStatus apaga status com mais de 30 dias.
func (r *Repository) PurgeStatus(ctx context.Context) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM ic_message_status WHERE updated_at < now() - interval '30 days'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
