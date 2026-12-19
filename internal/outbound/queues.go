// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package outbound

import (
	"context"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"inova-conecta-go/internal/metrics"
)

// rememberQueue anota (uma vez por fila) que a conexão usa esta fila do
// RabbitMQ, para apagá-la quando a conexão for apagada. Falha aqui não atrapalha
// a entrega: na próxima vez tenta anotar de novo.
func (d *Dispatcher) rememberQueue(instanceID, queue string) {
	k := instanceID + "|" + queue
	d.queuesMu.Lock()
	known := d.knownQueues[k]
	d.queuesMu.Unlock()
	if known {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := d.db.ExecContext(ctx,
		`INSERT INTO ic_instance_queues (instance_id, queue) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		instanceID, queue); err != nil {
		d.log.Warn("não foi possível anotar a fila da conexão", "fila", queue, "erro", err)
		return
	}
	d.queuesMu.Lock()
	d.knownQueues[k] = true
	d.queuesMu.Unlock()
}

// DeclareQueues cria agora as filas da conexão (sem mensagem) e as anota para
// a limpeza. Com o RabbitMQ fora do ar, não espera: devolve o erro e as filas
// nascem no primeiro evento.
func (d *Dispatcher) DeclareQueues(ctx context.Context, instanceID string, queues []string) error {
	if d.rabbit == nil || len(queues) == 0 {
		return nil
	}
	for _, q := range queues {
		d.rememberQueue(instanceID, q)
	}
	return d.rabbit.DeclareIfConnected(queues)
}

// ForgetInstance é chamada depois que a conexão foi apagada: descarta os
// eventos dela parados na fila de saída (senão o entregador recriaria as filas)
// e apaga as filas dela no RabbitMQ.
func (d *Dispatcher) ForgetInstance(ctx context.Context, instanceID string) (queues int) {
	res, err := d.db.ExecContext(ctx, `DELETE FROM ic_outbox WHERE instance_id = $1`, instanceID)
	if err != nil {
		d.log.Warn("não foi possível limpar a fila de saída da conexão apagada", "erro", err)
	} else if n, _ := res.RowsAffected(); n > 0 {
		d.log.Info("eventos da conexão apagada descartados da fila de saída", "total", n)
	}
	return d.CleanupQueues(ctx)
}

// CleanupQueues apaga do RabbitMQ as filas de conexões que não existem mais.
// Roda ao apagar uma conexão e de hora em hora (pega o que ficou para trás
// quando o RabbitMQ estava fora). Devolve quantas filas apagou.
func (d *Dispatcher) CleanupQueues(ctx context.Context) int {
	if d.rabbit == nil {
		return 0
	}
	rows, err := d.db.QueryContext(ctx, `SELECT q.instance_id, q.queue FROM ic_instance_queues q
		WHERE NOT EXISTS (SELECT 1 FROM ic_instances i WHERE i.id = q.instance_id)`)
	if err != nil {
		d.log.Warn("não foi possível ler as filas de conexões apagadas", "erro", err)
		return 0
	}
	type item struct{ instanceID, queue string }
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.instanceID, &it.queue); err == nil {
			list = append(list, it)
		}
	}
	rows.Close()

	deleted := 0
	for _, it := range list {
		if err := d.rabbit.DeleteQueue(ctx, it.queue); err != nil {
			d.log.Warn("não foi possível apagar a fila no RabbitMQ; tenta de novo mais tarde", "fila", it.queue, "erro", err)
			return deleted // RabbitMQ fora: as outras também vão falhar agora
		}
		_, _ = d.db.ExecContext(ctx, `DELETE FROM ic_instance_queues WHERE instance_id = $1 AND queue = $2`, it.instanceID, it.queue)
		d.queuesMu.Lock()
		delete(d.knownQueues, it.instanceID+"|"+it.queue)
		d.queuesMu.Unlock()
		deleted++
	}
	if deleted > 0 {
		metrics.Add("inova_conecta_queues_deleted_total", uint64(deleted))
		d.log.Info("filas de conexões apagadas removidas do RabbitMQ", "total", deleted)
	}
	return deleted
}

// DeleteQueue apaga a fila (com o que estiver nela). Fila que já não existe
// conta como apagada.
func (r *Rabbit) DeleteQueue(ctx context.Context, queue string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.ensure(); err != nil {
		return err
	}
	delete(r.declared, queue)
	_, err := r.ch.QueueDelete(queue, false, false, false)
	if err == nil {
		return nil
	}
	// Erro do servidor fecha o canal: abre outro na mesma conexão (sem esperar
	// o intervalo entre reconexões), para a próxima fila.
	if cerr := r.reopenChannel(); cerr != nil {
		r.reset()
	}
	var amqpErr *amqp.Error
	if errors.As(err, &amqpErr) && amqpErr.Code == amqp.NotFound {
		return nil
	}
	return err
}

func (r *Rabbit) reopenChannel() error {
	if r.conn == nil || r.conn.IsClosed() {
		return amqp.ErrClosed
	}
	if r.ch != nil {
		_ = r.ch.Close()
	}
	ch, err := r.conn.Channel()
	if err != nil {
		return err
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return err
	}
	r.ch = ch
	return nil
}
