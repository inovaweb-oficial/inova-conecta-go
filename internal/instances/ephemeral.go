// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"database/sql"
	"errors"
)

// Mensagens temporárias por conversa (tabela ic_chat_ephemeral).

// SetEphemeral grava o tempo da conversa; 0 apaga (desligado).
func (r *Repository) SetEphemeral(ctx context.Context, instanceID, chat string, seconds uint32) error {
	if seconds == 0 {
		_, err := r.db.ExecContext(ctx, `DELETE FROM ic_chat_ephemeral WHERE instance_id = $1 AND chat = $2`, instanceID, chat)
		return err
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO ic_chat_ephemeral (instance_id, chat, seconds) VALUES ($1, $2, $3)
		 ON CONFLICT (instance_id, chat) DO UPDATE SET seconds = EXCLUDED.seconds, updated_at = now()`,
		instanceID, chat, int64(seconds))
	return err
}

// Ephemeral devolve o tempo da conversa (0 = desligado ou desconhecido).
func (r *Repository) Ephemeral(ctx context.Context, instanceID, chat string) (uint32, error) {
	var seconds int64
	err := r.db.QueryRowContext(ctx,
		`SELECT seconds FROM ic_chat_ephemeral WHERE instance_id = $1 AND chat = $2`, instanceID, chat).Scan(&seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil || seconds < 0 {
		return 0, err
	}
	return uint32(seconds), nil
}
