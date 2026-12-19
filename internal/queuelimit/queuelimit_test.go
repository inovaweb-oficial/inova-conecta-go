// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package queuelimit

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestApplyAndCheck(t *testing.T) {
	var lastPolicy map[string]any
	deleted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "usuario" || p != "senha" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPut && r.URL.EscapedPath() == "/api/policies/%2F/"+PolicyName:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &lastPolicy)
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodDelete:
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/queues//":
			_, _ = w.Write([]byte(`[{"name":"empresa.loja.abc.message","messages":15000},{"name":"empresa.loja.abc.receipt","messages":10}]`))
		default:
			t.Errorf("chamada inesperada %s %s", r.Method, r.URL.EscapedPath())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	l, err := New("amqp://usuario:senha@rabbit:5672/", srv.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := l.Want(ctx, 15000); err != nil {
		t.Fatal(err)
	}
	def, _ := lastPolicy["definition"].(map[string]any)
	if lastPolicy["pattern"] != ".*" || lastPolicy["apply-to"] != "queues" || def["overflow"] != "drop-head" || def["max-length"] != float64(15000) {
		t.Fatalf("política errada: %v", lastPolicy)
	}
	l.Check(ctx)
	st := l.Status()
	if !st.Applied || len(st.AtLimit) != 1 || st.AtLimit[0].Name != "empresa.loja.abc.message" {
		t.Fatalf("status errado: %+v", st)
	}
	if err := l.Want(ctx, 0); err != nil || !deleted {
		t.Fatalf("sem limite devia apagar a política (err=%v, apagou=%v)", err, deleted)
	}
	if st := l.Status(); st.Applied || len(st.AtLimit) != 0 {
		t.Fatalf("depois de tirar o limite: %+v", st)
	}
}

func TestNewDerivesManagementURL(t *testing.T) {
	l, err := New("amqp://u:p@rabbitmq:5672/vh", "", slog.Default())
	if err != nil || l.base != "http://rabbitmq:15672" || l.vhost != "vh" || l.user != "u" {
		t.Fatalf("base=%q vhost=%q user=%q err=%v", l.base, l.vhost, l.user, err)
	}
	if l, _ := New("", "", slog.Default()); l != nil {
		t.Fatal("sem AMQP_URL devia ser nil")
	}
}
