// Package outbound entrega os eventos no RabbitMQ e no webhook sem perder nada:
// se o destino estiver fora, o evento vai para a fila de saída no Postgres
// (ic_outbox) e um entregador manda depois, na ordem, destino por destino.
package outbound

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"inova-conecta-go/internal/metrics"
	"inova-conecta-go/internal/netguard"
)

type Target string

const (
	TargetRabbit  Target = "rabbitmq"
	TargetWebhook Target = "webhook"
)

// Quanto tempo um evento pode esperar na fila de saída antes de ser descartado.
var maxAge = map[Target]time.Duration{
	TargetRabbit:  7 * 24 * time.Hour,
	TargetWebhook: 24 * time.Hour,
}

type Delivery struct {
	InstanceID  string
	Target      Target
	Destination string // nome da fila ou URL do webhook
	Body        []byte
}

type Dispatcher struct {
	db     *sql.DB
	rabbit *Rabbit // nil: sem AMQP_URL
	http   *http.Client
	log    *slog.Logger

	mu      sync.Mutex
	pending map[string]int // destino → eventos esperando na fila de saída
	wake    chan struct{}

	queuesMu    sync.Mutex
	knownQueues map[string]bool // conexão|fila já anotadas em ic_instance_queues
}

func NewDispatcher(db *sql.DB, rabbit *Rabbit, log *slog.Logger) *Dispatcher {
	return &Dispatcher{
		db:     db,
		rabbit: rabbit,
		log:    log,
		// Webhook não segue redirecionamento (evita mandar o evento para outro lugar)
		// nem fala com a rede interna, salvo as redes liberadas (netguard).
		http:        netguard.Client(10*time.Second, false),
		pending:     map[string]int{},
		wake:        make(chan struct{}, 1),
		knownQueues: map[string]bool{},
	}
}

// loadPending recontagem do que está na fila de saída, por destino.
func (d *Dispatcher) loadPending(ctx context.Context) (int, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT target, destination, count(*) FROM ic_outbox GROUP BY target, destination`)
	if err != nil {
		return 0, fmt.Errorf("ler a fila de saída: %w", err)
	}
	defer rows.Close()
	pending := map[string]int{}
	total := 0
	for rows.Next() {
		var t, dest string
		var n int
		if err := rows.Scan(&t, &dest, &n); err != nil {
			return 0, err
		}
		pending[key(Target(t), dest)] = n
		total += n
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	d.mu.Lock()
	d.pending = pending
	d.mu.Unlock()
	return total, nil
}

// Start carrega o que ficou na fila de saída e liga o entregador.
func (d *Dispatcher) Start(ctx context.Context) error {
	// Eventos de conexões que não existem mais (apagadas com o serviço fora do ar
	// ou antes desta limpeza existir) não têm para quem ir.
	if res, err := d.db.ExecContext(ctx, `DELETE FROM ic_outbox o
		WHERE NOT EXISTS (SELECT 1 FROM ic_instances i WHERE i.id = o.instance_id)`); err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			d.log.Info("eventos de conexões apagadas descartados da fila de saída", "total", n)
		}
	}
	total, err := d.loadPending(ctx)
	if err != nil {
		return err
	}
	if total > 0 {
		d.log.Warn("eventos esperando na fila de saída desde a última execução", "total", total)
	}
	if d.rabbit != nil {
		go d.rabbit.Watch(ctx)
	}
	go d.loop(ctx)
	return nil
}

// Deliver entrega agora; se não der (ou se já houver eventos esperando para o
// mesmo destino, para não furar a ordem), guarda na fila de saída.
func (d *Dispatcher) Deliver(del Delivery) {
	if del.Target == TargetRabbit {
		d.rememberQueue(del.InstanceID, del.Destination)
	}
	k := key(del.Target, del.Destination)
	d.mu.Lock()
	waiting := d.pending[k] > 0
	d.mu.Unlock()

	if !waiting {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := d.send(ctx, del.Target, del.Destination, del.Body)
		cancel()
		if err == nil {
			return
		}
		d.log.Warn("entrega falhou; evento guardado na fila de saída", "destino", del.Target, "para", safeDest(del), "erro", err)
	}
	d.enqueue(del)
}

// send entrega uma vez e conta o resultado (GET /metrics).
func (d *Dispatcher) send(ctx context.Context, t Target, dest string, body []byte) error {
	err := d.sendOnce(ctx, t, dest, body)
	if err != nil {
		metrics.Inc("inova_conecta_deliveries_total", "target", string(t), "result", "error")
	} else {
		metrics.Inc("inova_conecta_deliveries_total", "target", string(t), "result", "ok")
	}
	return err
}

func (d *Dispatcher) sendOnce(ctx context.Context, t Target, dest string, body []byte) error {
	switch t {
	case TargetRabbit:
		if d.rabbit == nil {
			return errors.New("AMQP_URL não configurada")
		}
		return d.rabbit.Publish(ctx, dest, body)
	case TargetWebhook:
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, dest, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "inova-conecta-go")
		resp, err := d.http.Do(req)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("webhook respondeu %d", resp.StatusCode)
		}
		return nil
	}
	return fmt.Errorf("destino desconhecido: %s", t)
}

func (d *Dispatcher) enqueue(del Delivery) {
	k := key(del.Target, del.Destination)
	for attempt := 1; attempt <= 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err := d.db.ExecContext(ctx,
			`INSERT INTO ic_outbox (instance_id, target, destination, payload) VALUES ($1, $2, $3, $4)`,
			del.InstanceID, string(del.Target), del.Destination, del.Body)
		cancel()
		if err == nil {
			d.mu.Lock()
			d.pending[k]++
			d.mu.Unlock()
			d.signal()
			return
		}
		d.log.Error("não foi possível gravar na fila de saída", "tentativa", attempt, "erro", err)
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	d.log.Error("EVENTO PERDIDO: destino e banco indisponíveis", "instancia", del.InstanceID, "destino", del.Target, "para", safeDest(del))
}

func (d *Dispatcher) signal() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Dispatcher) loop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-d.wake:
		}
		if d.hasPending() {
			d.drain(ctx)
		}
	}
}

func (d *Dispatcher) hasPending() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.pending) > 0
}

type outboxRow struct {
	id          int64
	instanceID  string
	target      Target
	destination string
	payload     []byte
	attempts    int
	nextAt      time.Time
	createdAt   time.Time
}

// drain manda o que está na fila de saída. Se um evento de um destino falha,
// os seguintes do mesmo destino esperam (a ordem por destino é mantida).
func (d *Dispatcher) drain(ctx context.Context) {
	const batch = 200
	for ctx.Err() == nil {
		list, err := d.loadBatch(ctx, batch)
		if err != nil {
			d.log.Error("não foi possível ler a fila de saída", "erro", err)
			return
		}
		if len(list) == 0 {
			return
		}
		blocked := map[string]bool{}
		progressed := false
		now := time.Now()
		for _, row := range list {
			k := key(row.target, row.destination)
			if blocked[k] {
				continue
			}
			if row.nextAt.After(now) {
				blocked[k] = true
				continue
			}
			if age := now.Sub(row.createdAt); age > maxAge[row.target] {
				d.log.Warn("evento descartado da fila de saída (velho demais)", "destino", row.target, "idade", age.Round(time.Minute), "instancia", row.instanceID)
				d.remove(ctx, row.id, k)
				metrics.Inc("inova_conecta_deliveries_dropped_total", "target", string(row.target))
				progressed = true
				continue
			}
			sendCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			err := d.send(sendCtx, row.target, row.destination, row.payload)
			cancel()
			if err == nil {
				d.remove(ctx, row.id, k)
				progressed = true
				continue
			}
			blocked[k] = true
			attempts := row.attempts + 1
			wait := time.Duration(attempts) * 5 * time.Second
			if wait > 5*time.Minute {
				wait = 5 * time.Minute
			}
			_, _ = d.db.ExecContext(ctx,
				`UPDATE ic_outbox SET attempts = $2, next_attempt_at = now() + $3::interval, last_error = $4 WHERE id = $1`,
				row.id, attempts, fmt.Sprintf("%d seconds", int(wait.Seconds())), truncate(err.Error(), 500))
		}
		if !progressed || len(list) < batch {
			return
		}
	}
}

func (d *Dispatcher) loadBatch(ctx context.Context, limit int) ([]outboxRow, error) {
	rows, err := d.db.QueryContext(ctx,
		`SELECT id, instance_id, target, destination, payload, attempts, next_attempt_at, created_at
		 FROM ic_outbox ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []outboxRow
	for rows.Next() {
		var r outboxRow
		var t string
		if err := rows.Scan(&r.id, &r.instanceID, &t, &r.destination, &r.payload, &r.attempts, &r.nextAt, &r.createdAt); err != nil {
			return nil, err
		}
		r.target = Target(t)
		list = append(list, r)
	}
	return list, rows.Err()
}

func (d *Dispatcher) remove(ctx context.Context, id int64, k string) {
	if _, err := d.db.ExecContext(ctx, `DELETE FROM ic_outbox WHERE id = $1`, id); err != nil {
		d.log.Error("não foi possível tirar o evento da fila de saída", "erro", err)
		return
	}
	d.mu.Lock()
	if d.pending[k] <= 1 {
		delete(d.pending, k)
	} else {
		d.pending[k]--
	}
	d.mu.Unlock()
}

func key(t Target, dest string) string { return string(t) + "|" + dest }

// safeDest mostra só o host do webhook nos logs (a URL pode ter segredo na query).
func safeDest(del Delivery) string {
	if del.Target != TargetWebhook {
		return del.Destination
	}
	if u, err := url.Parse(del.Destination); err == nil {
		return u.Scheme + "://" + u.Host
	}
	return "webhook"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
