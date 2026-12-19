// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Enquetes (tabela ic_polls): nome e opções de cada enquete enviada ou
// recebida, para traduzir o voto decifrado (que traz só o SHA-256 das opções).

// SavePoll guarda (ou atualiza) as opções da enquete.
func (r *Repository) SavePoll(ctx context.Context, instanceID, messageID, name string, options []string) error {
	raw, err := json.Marshal(options)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx,
		`INSERT INTO ic_polls (instance_id, message_id, name, options) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (instance_id, message_id) DO UPDATE SET name = EXCLUDED.name, options = EXCLUDED.options`,
		instanceID, messageID, name, string(raw))
	return err
}

// GetPoll devolve o nome e as opções da enquete (ErrNotFound se não conhece).
func (r *Repository) GetPoll(ctx context.Context, instanceID, messageID string) (string, []string, error) {
	var name, raw string
	err := r.db.QueryRowContext(ctx,
		`SELECT name, options FROM ic_polls WHERE instance_id = $1 AND message_id = $2`,
		instanceID, messageID).Scan(&name, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	var options []string
	if err := json.Unmarshal([]byte(raw), &options); err != nil {
		return "", nil, err
	}
	return name, options, nil
}

// PurgePolls apaga enquetes com mais de 30 dias.
func (r *Repository) PurgePolls(ctx context.Context) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM ic_polls WHERE created_at < now() - interval '30 days'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
