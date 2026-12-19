// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package outbound

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var ErrRabbitUnavailable = errors.New("RabbitMQ indisponível")

// Rabbit publica no RabbitMQ com confirmação do servidor (publisher confirms):
// só conta como entregue depois que o RabbitMQ gravou a mensagem.
type Rabbit struct {
	url string
	log *slog.Logger

	mu       sync.Mutex
	conn     *amqp.Connection
	ch       *amqp.Channel
	declared map[string]bool
	lastDial time.Time
}

func NewRabbit(url string, log *slog.Logger) *Rabbit {
	return &Rabbit{url: url, log: log}
}

// Publish grava na fila (criando-a como quorum, igual ao que o braço do InovaWeb espera).
func (r *Rabbit) Publish(ctx context.Context, queue string, body []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.ensure(); err != nil {
		return err
	}
	if err := r.declareLocked(queue); err != nil {
		return err
	}
	dc, err := r.ch.PublishWithDeferredConfirmWithContext(ctx, "", queue, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
		Body:         body,
	})
	if err != nil {
		r.reset()
		return fmt.Errorf("publicar: %w", err)
	}
	ok, err := dc.WaitContext(ctx)
	if err != nil {
		r.reset()
		return fmt.Errorf("aguardar confirmação: %w", err)
	}
	if !ok {
		return errors.New("o RabbitMQ recusou a mensagem (nack)")
	}
	return nil
}

// declareLocked cria a fila (quorum, durável) uma vez por conexão com o RabbitMQ.
// Precisa de r.mu travado e da conexão aberta.
func (r *Rabbit) declareLocked(queue string) error {
	if r.declared[queue] {
		return nil
	}
	if _, err := r.ch.QueueDeclare(queue, true, false, false, false, amqp.Table{"x-queue-type": "quorum"}); err != nil {
		r.reset()
		return fmt.Errorf("declarar a fila %s: %w", queue, err)
	}
	r.declared[queue] = true
	return nil
}

// DeclareIfConnected cria as filas só se a conexão com o RabbitMQ já estiver
// aberta (não espera conectar). Devolve ErrRabbitUnavailable se estiver fora.
func (r *Rabbit) DeclareIfConnected(queues []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil || r.conn.IsClosed() || r.ch == nil || r.ch.IsClosed() {
		return ErrRabbitUnavailable
	}
	for _, q := range queues {
		if err := r.declareLocked(q); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rabbit) ensure() error {
	if r.conn != nil && !r.conn.IsClosed() && r.ch != nil && !r.ch.IsClosed() {
		return nil
	}
	r.reset()
	// Não martela o servidor: no máximo uma tentativa de conexão a cada 3 s.
	if time.Since(r.lastDial) < 3*time.Second {
		return ErrRabbitUnavailable
	}
	r.lastDial = time.Now()

	conn, err := amqp.DialConfig(r.url, amqp.Config{
		Heartbeat:  30 * time.Second,
		Locale:     "en_US",
		Properties: amqp.Table{"connection_name": "inova-conecta-go"},
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRabbitUnavailable, err)
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("%w: %v", ErrRabbitUnavailable, err)
	}
	if err := ch.Confirm(false); err != nil {
		ch.Close()
		conn.Close()
		return fmt.Errorf("%w: %v", ErrRabbitUnavailable, err)
	}
	r.conn, r.ch = conn, ch
	r.declared = map[string]bool{}
	r.log.Info("RabbitMQ conectado")
	return nil
}

func (r *Rabbit) reset() {
	if r.ch != nil {
		_ = r.ch.Close()
	}
	if r.conn != nil {
		_ = r.conn.Close()
	}
	r.ch, r.conn = nil, nil
}

func (r *Rabbit) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reset()
}

// Watch liga ao RabbitMQ já na subida e confere a ligação a cada 30 s. Assim o
// status (painel, /metrics, diagnóstico) mostra a verdade mesmo sem eventos, e
// um endereço ou senha errados aparecem no log logo ao subir. Avisa só quando o
// estado muda, para não encher o log.
func (r *Rabbit) Watch(ctx context.Context) {
	wasUp := true // a primeira falha sempre aparece no log
	check := func() {
		r.mu.Lock()
		err := r.ensure()
		r.mu.Unlock()
		switch {
		case err == nil:
			wasUp = true
		case errors.Is(err, ErrRabbitUnavailable) && err.Error() == ErrRabbitUnavailable.Error():
			// tentativa adiada pelo intervalo mínimo entre conexões: nada a dizer
		case wasUp:
			r.log.Warn("RabbitMQ fora do ar; os eventos esperam na fila de saída", "erro", err)
			wasUp = false
		}
	}
	check()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}
