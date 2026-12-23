// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.mau.fi/whatsmeow/types"

	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/outbound"
	"inova-conecta-go/internal/secret"
)

// Os logs de uma conexão aberta passam a sair com o nome novo, inclusive os da biblioteca.
func TestLogsFollowRename(t *testing.T) {
	var buf bytes.Buffer
	m := &Manager{log: slog.New(slog.NewTextHandler(&buf, nil))}
	s := newSession(m, instances.Instance{ID: "x", Name: "antigo"}, &Profile{ID: "x", Name: "antigo"})
	lib := newLibLogger(m.log, "warn").forSession(s.currentName, nil)
	socket := lib.Sub("Socket")

	s.log.Info("um")
	s.profile.Store(&Profile{ID: "x", Name: "novo"})
	s.log.With("a", 1).Info("dois")
	lib.Warnf("tres")
	socket.Warnf("quatro")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for i, want := range []string{"instancia=antigo", "instancia=novo", "modulo=novo", "modulo=novo/Socket"} {
		if !strings.HasSuffix(lines[i], want) {
			t.Errorf("linha %d = %q, quero %s", i, lines[i], want)
		}
	}
}

// Renomear com a conexão aberta: as filas com o nome novo já existem quando o
// aviso InstanceUpdated chega ao webhook, e o próximo evento vai para elas.
// Usa TEST_DATABASE_URL e TEST_AMQP_URL.
func TestRenameQueuesBeforeNotice(t *testing.T) {
	dbURL, mqURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_AMQP_URL")
	if dbURL == "" || mqURL == "" {
		t.Skip("TEST_DATABASE_URL ou TEST_AMQP_URL vazio")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := database.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	mq, err := amqp.Dial(mqURL)
	if err != nil {
		t.Fatal(err)
	}
	defer mq.Close()
	// Mensagens na fila (-1 = a fila não existe).
	count := func(queue string) int {
		ch, err := mq.Channel()
		if err != nil {
			t.Error(err)
			return -1
		}
		defer ch.Close()
		q, err := ch.QueueDeclarePassive(queue, true, false, false, false, amqp.Table{"x-queue-type": "quorum"})
		if err != nil {
			return -1
		}
		return q.Messages
	}

	type notice struct {
		Event        string `json:"event"`
		InstanceName string `json:"instanceName"`
		Data         struct {
			Changed []string `json:"changed"`
			Name    string   `json:"name"`
		} `json:"data"`
		queueReady bool
	}
	got := make(chan notice, 10)
	newQueue := ""
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var n notice
		_ = json.NewDecoder(r.Body).Decode(&n)
		if n.Event == "InstanceUpdated" {
			n.queueReady = count(newQueue) >= 0
			got <- n
		}
	}))
	defer hook.Close()

	log := slog.New(slog.DiscardHandler)
	box, _ := secret.New("chave-de-teste-123456")
	repo := instances.NewRepository(db, box)
	d := outbound.NewDispatcher(db, outbound.NewRabbit(mqURL, log), log)
	if err := d.Start(ctx); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(ctx, db, repo, d, log, Options{QueueNaming: "descriptive", LibLogLevel: "warn"})
	if err != nil {
		t.Fatal(err)
	}
	inst, token, err := repo.Create(ctx, instances.CreateParams{Name: "antigo", Tenant: "Loja", Settings: instances.Settings{
		WebhookURL: hook.URL, RabbitMQ: true, Events: []string{"MESSAGE"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = repo.Delete(context.Background(), inst.ID)
		d.ForgetInstance(context.Background(), inst.ID)
	}()
	oldQueue := "loja.antigo." + inst.ID + ".message"
	newQueue = "loja.novo." + inst.ID + ".message"

	s, _ := m.getOrCreate(inst)
	s.publish("Message", "", types.JID{}, map[string]any{"n": 1})
	wait := func(queue string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if count(queue) == 1 {
				return
			}
		}
		t.Fatalf("a fila %s tem %d mensagens, quero 1", queue, count(queue))
	}
	wait(oldQueue)

	if err := repo.Rename(ctx, inst.ID, "novo"); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyProfile(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	m.NotifyInstanceUpdate(ctx, inst, SourceInova, nil)
	select {
	case n := <-got:
		if !n.queueReady || n.InstanceName != "novo" || n.Data.Name != "novo" || len(n.Data.Changed) != 1 || n.Data.Changed[0] != "name" {
			t.Errorf("aviso errado: %+v", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("o aviso InstanceUpdated não chegou")
	}

	s.publish("Message", "", types.JID{}, map[string]any{"n": 2})
	wait(newQueue)
	if n := count(oldQueue); n != 1 {
		t.Errorf("a fila antiga tem %d mensagens; a que não foi lida deve continuar lá", n)
	}

	// Mesma ID e chave; a configuração não muda.
	after, err := repo.FindByToken(ctx, token)
	if err != nil || after.ID != inst.ID || after.Name != "novo" || after.Tenant != "Loja" || !after.Settings.RabbitMQ {
		t.Errorf("conexão depois de renomear: %+v, %v", after, err)
	}

	// Apagar a conexão leva as filas dos dois nomes.
	if err := repo.Delete(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	d.ForgetInstance(ctx, inst.ID)
	if count(oldQueue) != -1 || count(newQueue) != -1 {
		t.Error("as filas (nome antigo e novo) deviam ser apagadas com a conexão")
	}
}
