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

// Queda antiga é informação: só a recente deixa o diagnóstico em alerta. A
// reconexão rápida é informação, a não ser que sejam muitas na mesma hora.
func TestDropsCheck(t *testing.T) {
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	const m = time.Minute
	for _, c := range []struct {
		name   string
		drops  instances.Drops
		online bool
		status string
		hint   bool
		label  string
		detail string
	}{
		{"nenhuma", instances.Drops{}, true, "ok", false, "Quedas", "Nenhuma queda."},
		{"muitas, todas antigas", instances.Drops{Total: 10, Last: ago(9*time.Hour + m), Longest: 2 * m}, true, "info", true, "Quedas", "há 9 h; a mais longa durou 2 min. Estável agora."},
		{"poucas e antigas", instances.Drops{Total: 2, Last: ago(2*time.Hour + m), Longest: 45 * time.Second}, true, "info", false, "Quedas", "durou 45 s"},
		{"uma recente", instances.Drops{Total: 10, Recent: 1, Last: ago(8*m + time.Second), Longest: 3 * m}, true, "warn", true, "Quedas", "8 min"},
		{"instável agora", instances.Drops{Total: 4, Recent: 4, Last: ago(0), Longest: m}, false, "fail", true, "Quedas", "1 min"},
		{"só rápidas", instances.Drops{Quick: 2, QuickRecent: 1, QuickLast: ago(7*m + time.Second)}, true, "info", false, "Reconexões rápidas", "2 vez(es), a última há 7 min."},
		{"muitas rápidas na hora", instances.Drops{Quick: 9, QuickRecent: quickMany, QuickLast: ago(m)}, true, "warn", true, "Reconexões rápidas", "6 reconexões rápidas só na última hora (9 em 24 h)."},
		{"rápida com queda antiga", instances.Drops{Total: 1, Last: ago(3*time.Hour + m), Longest: 10 * m, Quick: 3, QuickRecent: 1, QuickLast: ago(m)}, true, "info", false, "Quedas", "Mais 3 reconexão(ões) rápida(s)"},
		{"muitas rápidas com queda antiga", instances.Drops{Total: 1, Last: ago(3*time.Hour + m), Longest: 10 * m, Quick: 8, QuickRecent: 8, QuickLast: ago(m)}, true, "warn", true, "Quedas", "Quedas mais longas: 1, a última há 3 h."},
	} {
		got := dropsCheck(httptest.NewRecorder(), c.drops, c.online)
		if got.Status != c.status || (got.Hint != "") != c.hint || !strings.HasPrefix(got.Label, c.label) || !strings.Contains(got.Detail, c.detail) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// O registro da ligação fechada fica com o item das quedas; o resto alerta.
func TestLinkRecord(t *testing.T) {
	for msg, want := range map[string]bool{
		"conexão caiu; a biblioteca vai reconectar":                                     true,
		"Error reading from websocket: failed to get reader: failed to read frame: EOF": true,
		"Keepalive timed out":        true,
		"servidor recusou a conexão": false,
		"webhook não respondeu":      false,
		"Failed to decrypt message":  false,
	} {
		if linkRecord(msg) != want {
			t.Errorf("linkRecord(%q) deveria ser %v", msg, want)
		}
	}
}
