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
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// opsClient abre um cliente MCP de verdade contra o servidor, com a API trocada.
func opsClient(t *testing.T, api http.HandlerFunc) *mcp.ClientSession {
	t.Helper()
	s := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{GlobalKey: "global", Version: "teste", Flags: &fakeFlags{mcpKey: "chave-mcp"}})
	s.SetBackend(api)
	mux := http.NewServeMux()
	s.Register(mux)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("apikey", "chave-mcp")
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := mcp.NewClient(&mcp.Implementation{Name: "teste"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestOpsTools(t *testing.T) {
	var method, path string
	var body map[string]any
	c := opsClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			method, path, body = r.Method, r.URL.Path, nil
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		switch r.URL.Path {
		case "/server/alerts":
			_, _ = io.WriteString(w, `{"settings":{"waitMinutes":5,"health":true,"muted":["a"],"telegram":{"enabled":true,"chatId":"1"},"webhook":{"enabled":true,"url":"https://hooks.example.com/services/SEGREDO"}}}`)
		case "/server/backups", "/server/backups/settings":
			_, _ = io.WriteString(w, `{"settings":{"enabled":true,"time":"03:00","daily":7,"weekly":4,"s3":{"enabled":false,"accessKey":"SEGREDO"}}}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	call := func(name string, args map[string]any) string {
		t.Helper()
		method, path, body = "", "", nil
		res, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out := textOf(res)
		if strings.Contains(out, "SEGREDO") {
			t.Fatalf("%s mostrou um segredo: %s", name, out)
		}
		return out
	}

	if out := call("ver_alertas", nil); !strings.Contains(out, "https://hooks.example.com/***") {
		t.Fatalf("o servidor do webhook deveria aparecer: %s", out)
	}
	call("listar_backups", nil)

	// Só o campo pedido muda; o resto (inclusive o destino) volta igual.
	call("alterar_alertas", map[string]any{"esperaMinutos": 10})
	if method != http.MethodPut || body["waitMinutes"] != 10.0 || body["health"] != true ||
		body["webhook"].(map[string]any)["url"] != "https://hooks.example.com/services/SEGREDO" || len(body["muted"].([]any)) != 1 {
		t.Fatalf("alterar_alertas: %s %v", method, body)
	}
	call("alterar_backup", map[string]any{"horario": "04:30", "s3": true})
	s3 := body["s3"].(map[string]any)
	if path != "/server/backups/settings" || body["time"] != "04:30" || body["daily"] != 7.0 || s3["enabled"] != true || s3["accessKey"] != "SEGREDO" {
		t.Fatalf("alterar_backup: %s %v", path, body)
	}
	call("testar_alerta", map[string]any{"canal": "Telegram"})
	if path != "/server/alerts/test" || body["channel"] != "telegram" {
		t.Fatalf("testar_alerta: %s %v", path, body)
	}

	// Apagar e retomar: nada acontece sem o código.
	for name, args := range map[string]map[string]any{"apagar_backup": {"nome": "manual-20261222-101500.icb"}, "retomar_conexoes": {}} {
		out := call(name, args)
		if method != "" || !strings.Contains(out, "CONFIRMAÇÃO NECESSÁRIA") {
			t.Fatalf("%s sem código: %q %s", name, method, out)
		}
		code := strings.SplitN(strings.SplitN(out, `confirmacao="`, 2)[1], `"`, 2)[0]
		args["confirmacao"] = code
		call(name, args)
		if method == "" {
			t.Fatalf("%s com o código deveria agir", name)
		}
	}
}

// Toda ferramenta aparece no guia (dois idiomas) e na lista do painel.
func TestToolsDocumented(t *testing.T) {
	c := opsClient(t, func(http.ResponseWriter, *http.Request) {})
	list, err := c.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"../../docs/api.md", "../../docs/pt-BR/api.md", "../../web/src/pages/ServerSettings.tsx"} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range list.Tools {
			if !strings.Contains(string(raw), "`"+tool.Name+"` |") && !strings.Contains(string(raw), `name: "`+tool.Name+`"`) {
				t.Errorf("%s não está em %s", tool.Name, file)
			}
		}
	}
	if len(list.Tools) != 41 {
		t.Errorf("total de ferramentas: %d", len(list.Tools))
	}
}
