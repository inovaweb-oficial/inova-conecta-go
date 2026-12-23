// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import "context"

// PausedKey marca, em ic_settings, que as conexões foram paradas para a mudança
// de servidor. A restauração em outro servidor não leva essa marca.
const PausedKey = "connections_paused"

// Paused diz se as conexões estão paradas para a mudança de servidor.
func (r *Repository) Paused(ctx context.Context) (yes bool, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ic_settings WHERE key = $1)`, PausedKey).Scan(&yes)
	return
}

// SetPaused grava ou tira a marca.
func (r *Repository) SetPaused(ctx context.Context, yes bool) error {
	q := `DELETE FROM ic_settings WHERE key = $1`
	if yes {
		q = `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, 'true', now()) ON CONFLICT (key) DO NOTHING`
	}
	_, err := r.db.ExecContext(ctx, q, PausedKey)
	return err
}
