// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"inova-conecta-go/internal/instances"
)

// Queda antiga é informação: só a recente deixa o diagnóstico em alerta.
func TestDropsCheck(t *testing.T) {
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	for _, c := range []struct {
		name   string
		drops  instances.Drops
		online bool
		status string
		hint   bool
		detail string
	}{
		{"nenhuma", instances.Drops{}, true, "ok", false, ""},
		{"muitas, todas antigas", instances.Drops{Total: 10, Last: ago(9*time.Hour + time.Minute)}, true, "info", true, "9 h"},
		{"poucas e antigas", instances.Drops{Total: 2, Last: ago(2*time.Hour + time.Minute)}, true, "info", false, "2 h"},
		{"uma recente", instances.Drops{Total: 10, Recent: 1, Last: ago(8*time.Minute + time.Second)}, true, "warn", true, "8 min"},
		{"instável agora", instances.Drops{Total: 4, Recent: 4, Last: ago(0)}, false, "fail", true, "1 min"},
	} {
		got := dropsCheck(httptest.NewRecorder(), c.drops, c.online)
		if got.Status != c.status || (got.Hint != "") != c.hint || !strings.Contains(got.Detail, c.detail) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
