package instances

import "context"

// Ping confere se o banco responde (GET /health).
func (r *Repository) Ping(ctx context.Context) error {
	return r.db.PingContext(ctx)
}
