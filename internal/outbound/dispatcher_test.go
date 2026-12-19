// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package outbound

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/secret"
)

// Usam TEST_DATABASE_URL (banco só para teste). O de RabbitMQ, TEST_AMQP_URL.

type receiver struct {
	*httptest.Server
	mu    sync.Mutex
	got   []string
	fail  int           // quantas respostas 503 ainda dar
	delay time.Duration // demora de cada resposta
}

func newReceiver(t *testing.T, delay time.Duration, fail int) *receiver {
	r := &receiver{delay: delay, fail: fail}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		select {
		case <-time.After(r.delay):
		case <-req.Context().Done():
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fail > 0 {
			r.fail--
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		r.got = append(r.got, string(b))
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

func (r *receiver) waitFor(t *testing.T, n int, limit time.Duration) []string {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if len(r.list()) >= n {
			break
		}
	}
	got := r.list()
	if len(got) != n {
		t.Fatalf("chegaram %d eventos, esperava %d: %v", len(got), n, got)
	}
	return got
}

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func setup(t *testing.T) (*sql.DB, string) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	box, err := secret.New("chave-de-teste-123456")
	if err != nil {
		t.Fatal(err)
	}
	repo := instances.NewRepository(db, box)
	inst, _, err := repo.Create(ctx, instances.CreateParams{Name: "teste-entrega", Tenant: "teste"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM ic_outbox WHERE instance_id LIKE $1`, inst.ID+"%")
		_, _ = db.Exec(`DELETE FROM ic_instance_queues WHERE instance_id = $1`, inst.ID)
		_ = repo.Delete(context.Background(), inst.ID)
		db.Close()
	})
	return db, inst.ID
}

func start(t *testing.T, db *sql.DB, rabbit *Rabbit) (*Dispatcher, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	d := NewDispatcher(db, rabbit, testLog())
	if err := d.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return d, cancel
}

func outboxCount(t *testing.T, db *sql.DB, id string) (n int) {
	t.Helper()
	if err := db.QueryRow(`SELECT count(*) FROM ic_outbox WHERE instance_id LIKE $1`, id+"%").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSlowWebhookDoesNotHoldTheConnection(t *testing.T) {
	db, id := setup(t)
	d, _ := start(t, db, nil)
	slow := newReceiver(t, 400*time.Millisecond, 0)
	began := time.Now()
	for i := range 5 {
		d.Deliver(Delivery{InstanceID: id, Target: TargetWebhook, Destination: slow.URL, Body: fmt.Append(nil, i)})
	}
	if took := time.Since(began); took > 400*time.Millisecond {
		t.Errorf("o webhook lento segurou a conexão por %s", took)
	}
	if got := slow.waitFor(t, 5, 10*time.Second); strings.Join(got, "") != "01234" {
		t.Errorf("fora de ordem: %v", got)
	}
}

func TestFailingWebhookKeepsOrderAndDoesNotBlockOthers(t *testing.T) {
	db, id := setup(t)
	d, _ := start(t, db, nil)
	bad, good := newReceiver(t, 0, 1), newReceiver(t, 0, 0)
	for i := range 3 {
		d.Deliver(Delivery{InstanceID: id, Target: TargetWebhook, Destination: bad.URL, Body: fmt.Append(nil, i)})
		d.Deliver(Delivery{InstanceID: id, Target: TargetWebhook, Destination: good.URL, Body: fmt.Append(nil, i)})
	}
	good.waitFor(t, 3, 3*time.Second)
	// A falha é anotada no banco logo depois da resposta; a nova tentativa, só em 5 s.
	var list []Pending
	var err error
	for range 150 {
		if list, err = d.PendingList(context.Background(), id); err != nil || len(list) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || len(list) != 1 || list[0].Count != 3 {
		t.Errorf("fila de saída = %+v, %v", list, err)
	}
	if got := bad.waitFor(t, 3, 15*time.Second); strings.Join(got, "") != "012" {
		t.Errorf("fora de ordem: %v", got)
	}
}

func TestManyConnectionsSameWebhookExactlyOnceInOrder(t *testing.T) {
	db, id := setup(t)
	d, _ := start(t, db, nil)
	r := newReceiver(t, 0, 0)
	const conns, events = 15, 30
	var wg sync.WaitGroup
	for c := range conns {
		wg.Go(func() {
			for i := range events {
				d.Deliver(Delivery{InstanceID: fmt.Sprintf("%s-%02d", id, c), Target: TargetWebhook, Destination: r.URL, Body: fmt.Appendf(nil, "%02d:%d", c, i)})
			}
		})
	}
	wg.Wait()
	next := map[string]int{}
	for _, g := range r.waitFor(t, conns*events, 20*time.Second) {
		c, n, _ := strings.Cut(g, ":")
		if n != fmt.Sprint(next[c]) {
			t.Fatalf("conexão %s: chegou %s, esperava %d", c, n, next[c])
		}
		next[c]++
	}
	time.Sleep(300 * time.Millisecond)
	if n := outboxCount(t, db, id); n != 0 {
		t.Errorf("sobraram %d eventos na fila de saída", n)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.lanes) != 0 {
		t.Errorf("sobraram %d entregadores", len(d.lanes))
	}
}

func TestRestartDoesNotLoseEvents(t *testing.T) {
	db, id := setup(t)
	r := newReceiver(t, 500*time.Millisecond, 0)
	before, stop := start(t, db, nil)
	for i := range 4 {
		before.Deliver(Delivery{InstanceID: id, Target: TargetWebhook, Destination: r.URL, Body: fmt.Append(nil, i)})
	}
	stop() // desliga com o primeiro evento no meio do envio
	time.Sleep(200 * time.Millisecond)
	if n := outboxCount(t, db, id); n != 4 {
		t.Fatalf("guardados = %d, esperava 4", n)
	}
	start(t, db, nil)
	if got := r.waitFor(t, 4, 10*time.Second); strings.Join(got, "") != "0123" {
		t.Errorf("depois de reiniciar: %v", got)
	}
}

func TestRabbitIsNotDelayedByWebhook(t *testing.T) {
	url := os.Getenv("TEST_AMQP_URL")
	if url == "" {
		t.Skip("TEST_AMQP_URL vazio")
	}
	db, id := setup(t)
	rabbit := NewRabbit(url, testLog())
	t.Cleanup(rabbit.Close)
	d, _ := start(t, db, rabbit)
	slow := newReceiver(t, time.Second, 0)
	queue := "teste." + id
	t.Cleanup(func() { _ = rabbit.DeleteQueue(context.Background(), queue) })
	if err := rabbit.Publish(context.Background(), queue, []byte("aquece")); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	for i := range 3 {
		d.Deliver(Delivery{InstanceID: id, Target: TargetRabbit, Destination: queue, Body: fmt.Append(nil, i)})
		d.Deliver(Delivery{InstanceID: id, Target: TargetWebhook, Destination: slow.URL, Body: fmt.Append(nil, i)})
	}
	took := time.Since(began)
	t.Logf("3 eventos no RabbitMQ em %s, com webhook de 1 s", took)
	if took > time.Second {
		t.Errorf("o webhook lento atrasou o RabbitMQ: %s", took)
	}
	slow.waitFor(t, 3, 10*time.Second)
	rabbit.mu.Lock()
	defer rabbit.mu.Unlock()
	for _, want := range []string{"aquece", "0", "1", "2"} {
		msg, ok, err := rabbit.ch.Get(queue, true)
		if err != nil || !ok || string(msg.Body) != want {
			t.Fatalf("fila: %q %v %v, esperava %q", msg.Body, ok, err, want)
		}
	}
}
