// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import "context"

// Ping confere se o banco responde (GET /health).
func (r *Repository) Ping(ctx context.Context) error {
	return r.db.PingContext(ctx)
}
