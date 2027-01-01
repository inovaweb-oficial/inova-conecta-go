// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"os"
	"testing"
	"time"

	"inova-conecta-go/internal/database"
)

// TestDropsSince separa a reconexão de segundos da queda de verdade. Usa
// TEST_DATABASE_URL (banco só para teste).
func TestDropsSince(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	r := NewRepository(db, nil)
	const id = "teste-quedas"
	now := time.Now()
	type step struct {
		ago    time.Duration
		status Status
	}
	for _, c := range []struct {
		name                              string
		steps                             []step
		total, recent, quick, quickRecent int
		last, longest                     time.Duration
	}{
		{"nada", []step{{2 * time.Hour, StatusConnected}}, 0, 0, 0, 0, 0, 0},
		{"rápidas", []step{{5 * time.Hour, StatusReconnecting}, {5*time.Hour - 2*time.Second, StatusConnected}, {7 * time.Minute, StatusReconnecting}, {7*time.Minute - time.Second, StatusConnected}}, 0, 0, 2, 1, 0, 0},
		{"longa antiga e rápida recente", []step{{3 * time.Hour, StatusReconnecting}, {3*time.Hour - 10*time.Minute, StatusConnected}, {7 * time.Minute, StatusReconnecting}, {7*time.Minute - time.Second, StatusConnected}}, 1, 0, 1, 1, 3 * time.Hour, 10 * time.Minute},
		// "conectando" no meio não encerra a queda.
		{"tentou e demorou", []step{{20 * time.Minute, StatusReconnecting}, {20*time.Minute - 5*time.Second, StatusConnecting}, {18 * time.Minute, StatusConnected}}, 1, 1, 0, 0, 20 * time.Minute, 2 * time.Minute},
		{"ainda fora", []step{{2 * time.Hour, StatusConnected}, {5 * time.Minute, StatusReconnecting}}, 1, 1, 0, 0, 5 * time.Minute, 5 * time.Minute},
		{"acabou de cair", []step{{2 * time.Hour, StatusConnected}, {3 * time.Second, StatusReconnecting}}, 0, 0, 1, 1, 0, 0},
		{"reinício do serviço e fora das 24 h", []step{{30 * time.Hour, StatusReconnecting}, {29 * time.Hour, StatusConnected}, {time.Hour, StatusDisconnected}, {30 * time.Minute, StatusConnected}}, 0, 0, 0, 0, 0, 0},
	} {
		r.DeleteHistory(ctx, id)
		for _, s := range c.steps {
			if _, err := db.ExecContext(ctx, `INSERT INTO ic_instance_events (instance_id, status, at) VALUES ($1, $2, $3)`, id, string(s.status), now.Add(-s.ago)); err != nil {
				t.Fatal(err)
			}
		}
		d, err := r.DropsSince(ctx, id, now.Add(-24*time.Hour), now.Add(-time.Hour))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if d.Total != c.total || d.Recent != c.recent || d.Quick != c.quick || d.QuickRecent != c.quickRecent {
			t.Errorf("%s: %+v", c.name, d)
		}
		near := func(a, b time.Duration) bool { return (a - b).Abs() < 5*time.Second }
		if c.total > 0 && (!near(now.Sub(d.Last), c.last) || !near(d.Longest, c.longest)) {
			t.Errorf("%s: última há %s, mais longa %s", c.name, now.Sub(d.Last), d.Longest)
		}
		if c.total == 0 && (!d.Last.IsZero() || d.Longest != 0) {
			t.Errorf("%s: não deveria ter queda: %+v", c.name, d)
		}
	}
	r.DeleteHistory(ctx, id)
}
