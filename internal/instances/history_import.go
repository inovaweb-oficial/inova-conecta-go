// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// HistoryImport é o pedido de importação de conversas: no próximo pareamento
// (ler o QR ou digitar o código), o celular manda o histórico e o serviço
// repassa ao webhook só as mensagens deste período.
type HistoryImport struct {
	From   time.Time  `json:"from"`         // início (inclusive)
	To     *time.Time `json:"to,omitempty"` // fim (inclusive); vazio = até agora
	Groups bool       `json:"groups"`       // incluir conversas de grupo
}

// Contains diz se o momento está dentro do período.
func (h *HistoryImport) Contains(t time.Time) bool {
	if h == nil || t.Before(h.From) {
		return false
	}
	return h.To == nil || !t.After(*h.To)
}

// DaysBack é quantos dias para trás pedir ao celular (do início até agora).
func (h *HistoryImport) DaysBack(now time.Time) uint32 {
	days := int(now.Sub(h.From).Hours()/24) + 2 // folga para fuso e para o dia de início inteiro
	if days < 1 {
		days = 1
	}
	if days > 3650 {
		days = 3650
	}
	return uint32(days)
}

// ParseHistoryImport lê o campo "history" do pedido:
//   - ausente (raw vazio): keep = true (não mexe no que está gravado);
//   - null ou {}: limpa (nenhuma importação);
//   - {"from": "...", "to": "...", "groups": true}: datas em RFC3339 ou AAAA-MM-DD
//     (só a data: "from" vale do começo do dia e "to" até o fim do dia, no
//     fuso do servidor).
func ParseHistoryImport(raw json.RawMessage) (h *HistoryImport, keep bool, err error) {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return nil, true, nil
	}
	if s == "null" || s == "{}" {
		return nil, false, nil
	}
	var body struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Groups bool   `json:"groups"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, false, errors.New("history inválido: use {\"from\": \"AAAA-MM-DD\", \"to\": \"AAAA-MM-DD\", \"groups\": false}")
	}
	if strings.TrimSpace(body.From) == "" {
		if strings.TrimSpace(body.To) == "" {
			return nil, false, nil
		}
		return nil, false, errors.New("history.from é obrigatório quando history.to é informado")
	}
	from, err := parseHistoryDate(body.From, false)
	if err != nil {
		return nil, false, errors.New("history.from inválido: " + err.Error())
	}
	out := &HistoryImport{From: from, Groups: body.Groups}
	if strings.TrimSpace(body.To) != "" {
		to, err := parseHistoryDate(body.To, true)
		if err != nil {
			return nil, false, errors.New("history.to inválido: " + err.Error())
		}
		if to.Before(from) {
			return nil, false, errors.New("history.to não pode ser antes de history.from")
		}
		out.To = &to
	}
	if from.After(time.Now()) {
		return nil, false, errors.New("history.from está no futuro")
	}
	return out, false, nil
}

func parseHistoryDate(v string, endOfDay bool) (time.Time, error) {
	v = strings.TrimSpace(v)
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	// Formato do campo datetime-local do navegador (sem fuso): fuso do servidor.
	if t, err := time.ParseInLocation("2006-01-02T15:04", v, time.Local); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, time.Local)
	if err != nil {
		return time.Time{}, errors.New("use AAAA-MM-DD ou data e hora RFC3339")
	}
	if endOfDay {
		t = t.Add(24*time.Hour - time.Nanosecond)
	}
	return t, nil
}

// SetHistoryImport grava (ou limpa, com nil) o pedido de importação.
func (r *Repository) SetHistoryImport(ctx context.Context, id string, h *HistoryImport) error {
	if h == nil {
		return r.exec(ctx, `UPDATE ic_instances SET history_from = NULL, history_to = NULL, history_groups = FALSE, updated_at = now() WHERE id = $1`, id)
	}
	var to any
	if h.To != nil {
		to = *h.To
	}
	return r.exec(ctx, `UPDATE ic_instances SET history_from = $2, history_to = $3, history_groups = $4, updated_at = now() WHERE id = $1`,
		id, h.From, to, h.Groups)
}
