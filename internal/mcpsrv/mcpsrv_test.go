// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package mcpsrv

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

// fakeFlags simula o MCP ligado com uma chave própria.
type fakeFlags struct{ mcpKey string }

func (f *fakeFlags) MCPEnabled() bool  { return true }
func (f *fakeFlags) MCPReadOnly() bool { return false }
func (f *fakeFlags) CheckMCPKey(k string) bool {
	return f.mcpKey != "" && k == f.mcpKey
}

func TestAuthMCPKeyAndGlobalKey(t *testing.T) {
	flags := &fakeFlags{mcpKey: "icmcp_chave-do-mcp-de-teste"}
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil)), opts: Options{GlobalKey: "chave-global-de-teste-1234", Flags: flags}}
	var got caller
	h := s.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = callerOf(r.Context()) }))
	do := func(header, value string) int {
		got = caller{}
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if header != "" {
			req.Header.Set(header, value)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// Chave do MCP (Bearer ou apikey): passa, e por dentro chama a API com a global.
	for _, hv := range [][2]string{{"Authorization", "Bearer icmcp_chave-do-mcp-de-teste"}, {"apikey", "icmcp_chave-do-mcp-de-teste"}} {
		if code := do(hv[0], hv[1]); code != http.StatusOK {
			t.Fatalf("chave do MCP em %s deveria passar: %d", hv[0], code)
		}
		if got.instanceID != "" || got.apiKey != "chave-global-de-teste-1234" || got.key != "icmcp_chave-do-mcp-de-teste" {
			t.Fatalf("chave do MCP: caller errado %+v", got)
		}
	}
	// Chave global: recusada no MCP.
	if code := do("Authorization", "Bearer chave-global-de-teste-1234"); code != http.StatusUnauthorized {
		t.Fatalf("a chave global não pode valer no MCP: %d", code)
	}
	// Sem chave: recusada.
	if code := do("", ""); code != http.StatusUnauthorized {
		t.Fatalf("sem chave: %d", code)
	}
}
