// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"inova-conecta-go/internal/outbound"
)

// ErrNoWebhook: a conexão não tem webhook configurado.
var ErrNoWebhook = errors.New("a conexão não tem webhook configurado")

// TestWebhook manda ao webhook da conexão um evento "WebhookTest", no mesmo
// envelope dos eventos reais, direto (sem fila), e devolve o que ele respondeu.
func (m *Manager) TestWebhook(ctx context.Context, id string) (outbound.WebhookResult, error) {
	inst, err := m.repo.Get(ctx, id)
	if err != nil {
		return outbound.WebhookResult{}, err
	}
	if inst.Settings.WebhookURL == "" {
		return outbound.WebhookResult{}, ErrNoWebhook
	}
	p := m.profileFor(ctx, inst)
	body, err := json.Marshal(envelope{
		Event: "WebhookTest", InstanceID: p.ID, InstanceName: p.Name, Tenant: p.Tenant, InstanceToken: p.Token,
		Data: map[string]any{"message": "Teste de webhook do Inova Conecta Go", "at": time.Now().Format(time.RFC3339)},
	})
	if err != nil {
		return outbound.WebhookResult{}, err
	}
	tctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	return m.dispatcher.TestWebhook(tctx, inst.Settings.WebhookURL, body), nil
}
