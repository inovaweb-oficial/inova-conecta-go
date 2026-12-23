// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/secret"
	"inova-conecta-go/internal/session"
)

// PUT /instances/{id}/name. Usa TEST_DATABASE_URL (banco só para teste).
func TestRenameRoute(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	box, _ := secret.New("chave-de-teste-123456")
	repo := instances.NewRepository(db, box)
	m, err := session.NewManager(ctx, db, repo, nil, log, session.Options{})
	if err != nil {
		t.Fatal(err)
	}
	const global = "chave-global-de-teste-0123456789abcdef"
	h := New(repo, m, log, global, "teste").Handler()

	settings := instances.Settings{Events: []string{"MESSAGE"}, RabbitMQ: true, RejectCall: true}
	inst, token, err := repo.Create(ctx, instances.CreateParams{Name: "antigo", Tenant: "Loja", Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Delete(ctx, inst.ID)
	other, otherToken, err := repo.Create(ctx, instances.CreateParams{Name: "outra"})
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Delete(ctx, other.ID)

	put := func(id, key, body string) (int, string) {
		req := httptest.NewRequest(http.MethodPut, "/instances/"+id+"/name", strings.NewReader(body))
		req.Header.Set("apikey", key)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var out struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Name
	}
	cases := []struct {
		label, id, key, body string
		code                 int
		name                 string
	}{
		{"chave global", inst.ID, global, `{"name":" novo-1 "}`, 200, "novo-1"},
		{"mesmo nome", inst.ID, global, `{"name":"novo-1"}`, 200, "novo-1"},
		{"chave da conexão", inst.ID, token, `{"name":"novo-2"}`, 200, "novo-2"},
		{"chave de outra conexão", inst.ID, otherToken, `{"name":"x"}`, 401, ""},
		{"nome com espaço", inst.ID, global, `{"name":"com espaco"}`, 400, ""},
		{"nome vazio", inst.ID, global, `{"name":""}`, 400, ""},
		{"nome grande", inst.ID, global, `{"name":"` + strings.Repeat("a", 65) + `"}`, 400, ""},
		{"conexão que não existe", "nao-existe", global, `{"name":"x"}`, 404, ""},
	}
	for _, c := range cases {
		if code, name := put(c.id, c.key, c.body); code != c.code || name != c.name {
			t.Errorf("%s: %d %q, quero %d %q", c.label, code, name, c.code, c.name)
		}
	}
	got, err := repo.Get(ctx, inst.ID)
	if err != nil || got.Name != "novo-2" || got.Tenant != "Loja" || !got.Settings.RabbitMQ || !got.Settings.RejectCall {
		t.Errorf("só o nome podia mudar: %+v, %v", got, err)
	}
}
