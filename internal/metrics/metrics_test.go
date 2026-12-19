// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package metrics

import (
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	Describe("teste_eventos_total", "Eventos de teste.")
	Inc("teste_eventos_total", "evento", "Message")
	Inc("teste_eventos_total", "evento", "Message")
	Add("teste_eventos_total", 3, "evento", `com "aspas"`)
	if v := Value("teste_eventos_total", "evento", "Message"); v != 2 {
		t.Fatalf("esperava 2, veio %d", v)
	}

	var b strings.Builder
	Write(&b, []Gauge{
		{Name: "teste_conexoes", Help: "Conexões.", Labels: []string{"status", "connected"}, Value: 4},
		{Name: "teste_memoria_bytes", Value: 1.5},
	})
	out := b.String()
	for _, want := range []string{
		"# HELP teste_conexoes Conexões.\n# TYPE teste_conexoes gauge\n",
		`teste_conexoes{status="connected"} 4`,
		"teste_memoria_bytes 1.5",
		"# HELP teste_eventos_total Eventos de teste.\n# TYPE teste_eventos_total counter\n",
		`teste_eventos_total{evento="Message"} 2`,
		`teste_eventos_total{evento="com \"aspas\""} 3`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q em:\n%s", want, out)
		}
	}
	if strings.Count(out, "# TYPE teste_eventos_total") != 1 {
		t.Errorf("TYPE repetido:\n%s", out)
	}
}
