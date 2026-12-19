// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"reflect"
	"testing"

	"inova-conecta-go/internal/instances"
)

func TestMainQueues(t *testing.T) {
	m := &Manager{opts: Options{QueueNaming: "descriptive"}}
	p := &Profile{ID: "abc", Name: "Comercial", Tenant: "Loja", Settings: instances.Settings{
		RabbitMQ: true, Events: []string{"MESSAGE", "CONNECTION"},
	}}
	want := []string{
		"loja.comercial.abc.message",
		"loja.comercial.abc.connected",
		"loja.comercial.abc.disconnected",
		"loja.comercial.abc.loggedout",
		"loja.comercial.abc.pairsuccess",
	}
	if got := m.mainQueues(p); !reflect.DeepEqual(got, want) {
		t.Errorf("filas principais = %v, queria %v", got, want)
	}

	// Sem RabbitMQ na conexão: nenhuma fila.
	p.Settings.RabbitMQ = false
	if got := m.mainQueues(p); len(got) != 0 {
		t.Errorf("sem RabbitMQ não deveria criar filas: %v", got)
	}

	// ALL: as 10 principais.
	p.Settings = instances.Settings{RabbitMQ: true, Events: []string{"ALL"}}
	if got := m.mainQueues(p); len(got) != len(mainEvents) {
		t.Errorf("ALL deveria criar %d filas, criou %d: %v", len(mainEvents), len(got), got)
	}
}
