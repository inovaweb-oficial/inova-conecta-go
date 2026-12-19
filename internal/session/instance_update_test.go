// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"slices"
	"testing"

	"inova-conecta-go/internal/instances"
)

func TestInstanceChanges(t *testing.T) {
	base := instances.Instance{Name: "comercial", Tenant: "Empresa", Settings: instances.Settings{
		WebhookURL: "https://a", Events: []string{"MESSAGE", "QRCODE"}, RejectCall: true,
	}}
	same := base
	same.Settings.Events = []string{"QRCODE", "MESSAGE"} // ordem diferente não é mudança
	if got := instanceChanges(base, same); len(got) != 0 {
		t.Fatalf("sem mudança, veio %v", got)
	}
	next := base
	next.Settings.Events = []string{"MESSAGE"}
	next.Settings.AlwaysOnline = true
	next.Proxy = &instances.Proxy{Protocol: "http", Host: "10.0.0.1", Port: "3128"}
	got := instanceChanges(base, next)
	for _, want := range []string{"events", "alwaysOnline", "proxy"} {
		if !slices.Contains(got, want) {
			t.Errorf("faltou %q em %v", want, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("mudanças a mais: %v", got)
	}
}
