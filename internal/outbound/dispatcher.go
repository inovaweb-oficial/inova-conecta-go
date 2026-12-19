// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package outbound entrega os eventos no RabbitMQ e no webhook sem perder nada:
// o que ainda não saiu fica na fila de saída no Postgres (ic_outbox), e cada
// destino de cada conexão tem o seu entregador, que manda na ordem.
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

// Quanto esperar a resposta de um destino em cada tentativa.
const sendTimeout = 8 * time.Second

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

	mu    sync.Mutex
	ctx   context.Context  // do Start; nil antes dele
	lanes map[string]*lane // destinos com eventos esperando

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
		lanes:       map[string]*lane{},
		knownQueues: map[string]bool{},
	}
}

// lane é a fila de saída de um destino de uma conexão. Enquanto ela existe há
// eventos esperando e um entregador (worker) só dela: um destino lento ou fora
// do ar não atrasa os outros, e a ordem dentro do destino é mantida.
type lane struct {
	instanceID  string
	target      Target
	destination string
	seq         uint64 // sobe a cada evento guardado (ver worker)
}

// loadPending abre um entregador para cada destino com eventos guardados.
func (d *Dispatcher) loadPending(ctx context.Context) (int, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT instance_id, target, destination, count(*) FROM ic_outbox GROUP BY instance_id, target, destination`)
	if err != nil {
		return 0, fmt.Errorf("ler a fila de saída: %w", err)
	}
	defer rows.Close()
	total := 0
	var list []Delivery
	for rows.Next() {
		var del Delivery
		var t string
		var n int
		if err := rows.Scan(&del.InstanceID, &t, &del.Destination, &n); err != nil {
			return 0, err
		}
		del.Target = Target(t)
		list = append(list, del)
		total += n
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, del := range list {
		d.wakeLane(del)
	}
	return total, nil
}

// Start liga os entregadores e retoma o que ficou na fila de saída.
func (d *Dispatcher) Start(ctx context.Context) error {
	// Eventos de conexões que não existem mais (apagadas com o serviço fora do ar
	// ou antes desta limpeza existir) não têm para quem ir.
	if res, err := d.db.ExecContext(ctx, `DELETE FROM ic_outbox o
		WHERE NOT EXISTS (SELECT 1 FROM ic_instances i WHERE i.id = o.instance_id)`); err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			d.log.Info("eventos de conexões apagadas descartados da fila de saída", "total", n)
		}
	}
	d.mu.Lock()
	d.ctx = ctx
	d.mu.Unlock()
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
	return nil
}

// Deliver entrega o evento sem deixar um destino atrapalhar o outro.
//
// RabbitMQ: publica agora e espera a confirmação; se não der (ou se já houver
// eventos esperando para a mesma fila, para não furar a ordem), guarda.
//
// Webhook: guarda e volta na hora; o entregador da conexão manda em seguida. A
// demora do sistema de quem recebe não segura os próximos eventos da conexão, e
// reiniciar o serviço não perde o que ainda não saiu.
func (d *Dispatcher) Deliver(del Delivery) {
	if del.Target == TargetRabbit {
		d.rememberQueue(del.InstanceID, del.Destination)
		if !d.waiting(del) {
			err := d.sendNow(del)
			if err == nil {
				return
			}
			d.log.Warn("entrega falhou; evento guardado na fila de saída", "destino", del.Target, "para", safeDest(del), "erro", err)
		}
	}
	d.enqueue(del)
}

func (d *Dispatcher) sendNow(del Delivery) error {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	return d.send(ctx, del.Target, del.Destination, del.Body)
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
	for attempt := 1; attempt <= 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err := d.db.ExecContext(ctx,
			`INSERT INTO ic_outbox (instance_id, target, destination, payload) VALUES ($1, $2, $3, $4)`,
			del.InstanceID, string(del.Target), del.Destination, del.Body)
		cancel()
		if err == nil {
			d.wakeLane(del)
			return
		}
		d.log.Error("não foi possível gravar na fila de saída", "tentativa", attempt, "erro", err)
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	// Banco fora: última chance, direto para o destino.
	if err := d.sendNow(del); err == nil {
		return
	}
	d.log.Error("EVENTO PERDIDO: destino e banco indisponíveis", "instancia", del.InstanceID, "destino", del.Target, "para", safeDest(del))
}

// waiting diz se há eventos esperando para o mesmo destino da conexão.
func (d *Dispatcher) waiting(del Delivery) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lanes[key(del)] != nil
}

// wakeLane garante um entregador para o destino. Chamar depois de gravar.
func (d *Dispatcher) wakeLane(del Delivery) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ctx == nil {
		return // antes do Start: loadPending retoma
	}
	k := key(del)
	l := d.lanes[k]
	if l == nil {
		l = &lane{instanceID: del.InstanceID, target: del.Target, destination: del.Destination}
		d.lanes[k] = l
		go d.worker(d.ctx, k, l)
	}
	l.seq++
}

type outboxRow struct {
	id        int64
	payload   []byte
	attempts  int
	nextAt    time.Time
	createdAt time.Time
}

// worker manda, na ordem, o que está guardado para um destino e termina quando
// não sobra nada. Se um evento falha, os seguintes do mesmo destino esperam.
func (d *Dispatcher) worker(ctx context.Context, k string, l *lane) {
	for ctx.Err() == nil {
		d.mu.Lock()
		seq := l.seq
		d.mu.Unlock()
		list, err := d.loadBatch(ctx, l)
		if err != nil {
			if ctx.Err() == nil {
				d.log.Error("não foi possível ler a fila de saída", "erro", err)
			}
			pause(ctx, 2*time.Second)
			continue
		}
		if len(list) == 0 {
			d.mu.Lock()
			// Chegou evento depois da leitura: lê de novo em vez de terminar.
			done := l.seq == seq
			if done {
				delete(d.lanes, k)
			}
			d.mu.Unlock()
			if done {
				return
			}
			continue
		}
		for _, row := range list {
			if !d.deliverRow(ctx, l, row) {
				break
			}
		}
	}
}

// deliverRow manda um evento guardado. false: ler a fila de novo (falhou e já
// esperou, ou o serviço está desligando).
func (d *Dispatcher) deliverRow(ctx context.Context, l *lane, row outboxRow) bool {
	if wait := time.Until(row.nextAt); wait > 0 {
		pause(ctx, wait)
		return false // a conexão pode ter sido apagada durante a espera
	}
	if age := time.Since(row.createdAt); age > maxAge[l.target] {
		d.log.Warn("evento descartado da fila de saída (velho demais)", "destino", l.target, "idade", age.Round(time.Minute), "instancia", l.instanceID)
		metrics.Inc("inova_conecta_deliveries_dropped_total", "target", string(l.target))
		return d.remove(ctx, row.id)
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	err := d.send(sendCtx, l.target, l.destination, row.payload)
	cancel()
	if err == nil {
		return d.remove(ctx, row.id)
	}
	if ctx.Err() != nil {
		return false // desligando: fica guardado para a próxima subida
	}
	if row.attempts == 0 && l.target == TargetWebhook {
		d.log.Warn("entrega falhou; evento guardado na fila de saída", "destino", l.target,
			"para", safeDest(Delivery{Target: l.target, Destination: l.destination}), "erro", scrubURL(err.Error(), l.destination))
	}
	attempts := row.attempts + 1
	wait := min(time.Duration(attempts)*5*time.Second, 5*time.Minute)
	if _, err := d.db.ExecContext(ctx,
		`UPDATE ic_outbox SET attempts = $2, next_attempt_at = now() + $3::interval, last_error = $4 WHERE id = $1`,
		row.id, attempts, fmt.Sprintf("%d seconds", int(wait.Seconds())), truncate(err.Error(), 500)); err != nil {
		pause(ctx, 2*time.Second) // banco fora: não insistir sem intervalo
	}
	return false
}

func (d *Dispatcher) loadBatch(ctx context.Context, l *lane) ([]outboxRow, error) {
	// Poucos por vez: cada evento pode levar uma mídia inteira.
	rows, err := d.db.QueryContext(ctx,
		`SELECT id, payload, attempts, next_attempt_at, created_at FROM ic_outbox
		 WHERE instance_id = $1 AND target = $2 AND destination = $3 ORDER BY id LIMIT 20`,
		l.instanceID, string(l.target), l.destination)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []outboxRow
	for rows.Next() {
		var r outboxRow
		if err := rows.Scan(&r.id, &r.payload, &r.attempts, &r.nextAt, &r.createdAt); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// remove tira o evento da fila de saída. Com o banco fora insiste: seguir sem
// apagar mandaria o mesmo evento de novo.
func (d *Dispatcher) remove(ctx context.Context, id int64) bool {
	for ctx.Err() == nil {
		_, err := d.db.ExecContext(ctx, `DELETE FROM ic_outbox WHERE id = $1`, id)
		if err == nil {
			return true
		}
		d.log.Error("não foi possível tirar o evento da fila de saída", "erro", err)
		pause(ctx, 2*time.Second)
	}
	return false
}

func pause(ctx context.Context, wait time.Duration) {
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// key separa por conexão: várias conexões podem usar o mesmo webhook.
func key(del Delivery) string {
	return del.InstanceID + "|" + string(del.Target) + "|" + del.Destination
}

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
