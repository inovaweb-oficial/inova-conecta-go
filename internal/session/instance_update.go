// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

// Aviso de configuração alterada (evento InstanceUpdated).
//
// Quem usa o serviço guarda uma cópia da configuração da conexão (o InovaWeb
// guarda eventos e opções). Quando ela muda por outro caminho (painel, API
// nativa, MCP), essa cópia ficava velha. Toda mudança gravada manda, só pelo
// webhook da conexão e sem depender dos eventos assinados, o que mudou e a
// configuração inteira já atualizada. Sem mudança de fato, nada sai.

import (
	"context"
	"encoding/json"
	"slices"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/metrics"
	"inova-conecta-go/internal/outbound"
)

// Origem da mudança, no campo "source" do aviso.
const (
	SourceInova     = "inova"     // API nativa /instances (painel, MCP, quem usa a chave global)
	SourceEvolution = "evolution" // rotas no formato Evolution Go (/instance/..., chave da conexão)
)

// InstanceUpdate é o que mudou além da configuração (hoje, só a chave).
type InstanceUpdate struct {
	// NewToken: chave nova da conexão (troca de chave). O aviso sai assinado
	// com a chave ANTIGA (quem recebe ainda só conhece ela) e leva a nova em
	// data.token, para quem recebe trocar a sua cópia.
	NewToken string
	OldToken string
}

// NotifyInstanceUpdate compara a conexão antes da mudança com a gravada agora e,
// se algo mudou, avisa pelo webhook (InstanceUpdated). Falha aqui não desfaz a
// mudança: só fica no log.
func (m *Manager) NotifyInstanceUpdate(ctx context.Context, before instances.Instance, source string, extra *InstanceUpdate) {
	if m.dispatcher == nil {
		return
	}
	// Em segundo plano: a entrega espera o webhook responder e a rota não deve esperar.
	ctx = context.WithoutCancel(ctx)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				metrics.Inc("inova_conecta_panics_total", "task", "aviso de configuração")
				m.log.Error("falha inesperada no aviso de configuração", "erro", r)
			}
		}()
		m.notifyInstanceUpdate(ctx, before, source, extra)
	}()
}

func (m *Manager) notifyInstanceUpdate(ctx context.Context, before instances.Instance, source string, extra *InstanceUpdate) {
	after, err := m.repo.Get(ctx, before.ID)
	if err != nil {
		m.log.Warn("aviso de configuração não enviado: conexão não lida", "instancia", before.Name, "erro", err)
		return
	}
	changed := instanceChanges(before, after)
	if extra != nil && extra.NewToken != "" {
		changed = append(changed, "token")
	}
	if len(changed) == 0 {
		return
	}
	// Webhook trocado ou apagado: avisa no novo; sem novo, no antigo (quem
	// recebia fica sabendo que deixou de receber).
	dest := after.Settings.WebhookURL
	if dest == "" {
		dest = before.Settings.WebhookURL
	}
	if dest == "" {
		return
	}
	token := ""
	if extra != nil && extra.OldToken != "" {
		token = extra.OldToken
	} else if t, err := m.repo.Token(ctx, after.ID); err == nil {
		token = t
	}

	data := map[string]any{
		"source":   source,
		"changed":  changed,
		"name":     after.Name,
		"tenant":   after.Tenant,
		"settings": after.Settings,
		"proxy":    after.Proxy, // sem a senha (só hasPassword)
	}
	if extra != nil && extra.NewToken != "" {
		data["token"] = extra.NewToken
	}
	body, err := json.Marshal(envelope{
		Event: "InstanceUpdated", InstanceID: after.ID, InstanceName: after.Name,
		Tenant: after.Tenant, InstanceToken: token, Data: data,
	})
	if err != nil {
		m.log.Error("não foi possível montar o aviso de configuração", "erro", err)
		return
	}
	metrics.Inc("inova_conecta_events_total", "event", "InstanceUpdated")
	m.dispatcher.Deliver(outbound.Delivery{
		InstanceID: after.ID, Target: outbound.TargetWebhook, Destination: dest, Body: body,
	})
	m.log.Info("configuração da conexão alterada; aviso enviado", "instancia", after.Name, "origem", source, "mudou", changed)
}

// instanceChanges lista os campos que mudaram (nomes iguais aos do JSON).
func instanceChanges(a, b instances.Instance) []string {
	var out []string
	add := func(name string, differ bool) {
		if differ {
			out = append(out, name)
		}
	}
	add("name", a.Name != b.Name)
	add("tenant", a.Tenant != b.Tenant)
	sa, sb := a.Settings, b.Settings
	add("webhookUrl", sa.WebhookURL != sb.WebhookURL)
	add("events", !sameEvents(sa.Events, sb.Events))
	add("rabbitmq", sa.RabbitMQ != sb.RabbitMQ)
	add("alwaysOnline", sa.AlwaysOnline != sb.AlwaysOnline)
	add("rejectCall", sa.RejectCall != sb.RejectCall)
	add("msgRejectCall", sa.MsgRejectCall != sb.MsgRejectCall)
	add("readMessages", sa.ReadMessages != sb.ReadMessages)
	add("ignoreGroups", sa.IgnoreGroups != sb.IgnoreGroups)
	add("ignoreStatus", sa.IgnoreStatus != sb.IgnoreStatus)
	add("proxy", !sameProxy(a.Proxy, b.Proxy))
	return out
}

func sameEvents(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func sameProxy(a, b *instances.Proxy) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Protocol == b.Protocol && a.Host == b.Host && a.Port == b.Port &&
		a.Username == b.Username && a.HasPassword == b.HasPassword
}
