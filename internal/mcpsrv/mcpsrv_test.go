package mcpsrv

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"inova-conecta-go/internal/instances"
)

func TestMask(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"token":"abc","instance":{"name":"x","instanceToken":"y"},"list":[{"apikey":"z","ok":1}]}`), &v)
	out, _ := json.Marshal(mask(v))
	s := string(out)
	if strings.Contains(s, "abc") || strings.Contains(s, `"y"`) || strings.Contains(s, `"z"`) || !strings.Contains(s, `"name":"x"`) {
		t.Fatalf("chaves devem sair mascaradas: %s", s)
	}
}

func textOf(r *mcp.CallToolResult) string {
	if r == nil || len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].(*mcp.TextContent).Text
}

func TestConfirmTwoSteps(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil)), confirms: map[string]confirmation{}}
	ctx := context.WithValue(context.Background(), ctxKey{}, caller{key: "chave-a"})
	inst := instances.Instance{ID: "id-1", Name: "comercial"}

	ok, res := s.needConfirm(ctx, "apagar_conexao", inst, "", "apagar")
	if ok || !strings.Contains(textOf(res), "CONFIRMAÇÃO NECESSÁRIA") {
		t.Fatal("primeira chamada só pede confirmação")
	}
	var code string
	for k := range s.confirms {
		code = k
	}
	// Outra ferramenta, outra conexão ou outra chave não usam o código.
	if ok, _ := s.needConfirm(ctx, "sair_do_aparelho", inst, code, "x"); ok {
		t.Fatal("código vale só para a mesma ferramenta")
	}
	other := context.WithValue(context.Background(), ctxKey{}, caller{key: "chave-b"})
	if ok, _ := s.needConfirm(other, "apagar_conexao", inst, code, "x"); ok {
		t.Fatal("código vale só para a mesma chave")
	}
	if ok, _ := s.needConfirm(ctx, "apagar_conexao", inst, strings.ToLower(code), "x"); !ok {
		t.Fatal("código certo confirma (sem diferenciar maiúsculas)")
	}
	if ok, _ := s.needConfirm(ctx, "apagar_conexao", inst, code, "x"); ok {
		t.Fatal("código só vale uma vez")
	}
}
