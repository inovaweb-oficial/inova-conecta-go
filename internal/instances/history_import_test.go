// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseHistoryImport(t *testing.T) {
	if h, keep, err := ParseHistoryImport(nil); err != nil || !keep || h != nil {
		t.Fatalf("ausente deveria manter: %v %v %v", h, keep, err)
	}
	for _, raw := range []string{"null", "{}", `{"from":""}`} {
		if h, keep, err := ParseHistoryImport(json.RawMessage(raw)); err != nil || keep || h != nil {
			t.Errorf("%s deveria limpar: %v %v %v", raw, h, keep, err)
		}
	}

	h, keep, err := ParseHistoryImport(json.RawMessage(`{"from":"2026-11-01","to":"2026-11-30","groups":true}`))
	if err != nil || keep || h == nil {
		t.Fatalf("período válido: %v %v %v", h, keep, err)
	}
	if !h.Groups || h.To == nil {
		t.Fatalf("faltou grupos ou fim: %+v", h)
	}
	inside := time.Date(2026, 11, 30, 23, 0, 0, 0, time.Local)
	before := time.Date(2026, 10, 31, 23, 59, 0, 0, time.Local)
	after := time.Date(2026, 12, 1, 0, 0, 1, 0, time.Local)
	if !h.Contains(inside) || h.Contains(before) || h.Contains(after) {
		t.Errorf("filtro do período errado: dentro=%v antes=%v depois=%v", h.Contains(inside), h.Contains(before), h.Contains(after))
	}

	// Sem fim: até agora.
	h, _, _ = ParseHistoryImport(json.RawMessage(`{"from":"2026-12-01T08:30"}`))
	if h == nil || h.To != nil || !h.Contains(time.Now()) {
		t.Errorf("sem fim deveria valer até agora: %+v", h)
	}

	for _, bad := range []string{`{"from":"ontem"}`, `{"to":"2026-12-01"}`, `{"from":"2026-12-10","to":"2026-12-01"}`, `{"from":"2999-01-01"}`, `[1]`} {
		if _, _, err := ParseHistoryImport(json.RawMessage(bad)); err == nil {
			t.Errorf("%s deveria dar erro", bad)
		}
	}
}

func TestDaysBack(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	h := &HistoryImport{From: now.AddDate(0, 0, -30)}
	if d := h.DaysBack(now); d != 32 {
		t.Errorf("30 dias atrás deveria pedir 32 (com folga), pediu %d", d)
	}
	h.From = now.AddDate(-20, 0, 0)
	if d := h.DaysBack(now); d != 3650 {
		t.Errorf("teto de 3650 dias, veio %d", d)
	}
}
