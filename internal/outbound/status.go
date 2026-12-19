// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package outbound

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Connected diz se há conexão aberta com o RabbitMQ agora (sem tentar conectar).
func (r *Rabbit) Connected() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn != nil && !r.conn.IsClosed() && r.ch != nil && !r.ch.IsClosed()
}

// RabbitConfigured diz se o serviço tem AMQP_URL.
func (d *Dispatcher) RabbitConfigured() bool { return d.rabbit != nil }

// RabbitConnected diz se o RabbitMQ está conectado agora.
func (d *Dispatcher) RabbitConnected() bool { return d.rabbit.Connected() }

// Pending é o que está parado na fila de saída para um destino.
type Pending struct {
	InstanceID  string    `json:"instanceId"`
	Target      Target    `json:"target"`
	Destination string    `json:"destination"` // webhook: só esquema e host
	Count       int       `json:"count"`
	Oldest      time.Time `json:"oldest"`
	Attempts    int       `json:"attempts"` // tentativas do mais antigo
	LastError   string    `json:"lastError,omitempty"`
}

// PendingList resume a fila de saída por conexão e destino (instanceID vazio = todas).
// Evento recém-gravado que ainda nem foi tentado está só de passagem: não conta.
func (d *Dispatcher) PendingList(ctx context.Context, instanceID string) ([]Pending, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT instance_id, target, destination, count(*), min(created_at),
			(array_agg(attempts ORDER BY id))[1], (array_agg(last_error ORDER BY id))[1]
		FROM ic_outbox WHERE ($1 = '' OR instance_id = $1)
		GROUP BY instance_id, target, destination
		HAVING max(attempts) > 0 OR min(created_at) < now() - interval '15 seconds'
		ORDER BY min(created_at)`, instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Pending{}
	for rows.Next() {
		var p Pending
		if err := rows.Scan(&p.InstanceID, &p.Target, &p.Destination, &p.Count, &p.Oldest, &p.Attempts, &p.LastError); err != nil {
			return nil, err
		}
		p.Destination = safeDest(Delivery{Target: p.Target, Destination: p.Destination})
		p.LastError = truncate(p.LastError, 300)
		out = append(out, p)
	}
	return out, rows.Err()
}

// WebhookResult é o resultado de um POST de teste no webhook.
type WebhookResult struct {
	OK       bool   `json:"ok"`
	Status   int    `json:"status,omitempty"`
	Ms       int64  `json:"ms"`
	Error    string `json:"error,omitempty"`
	Response string `json:"response,omitempty"` // começo da resposta (até 500 caracteres)
}

// TestWebhook faz um POST direto (sem fila) e conta o que o endereço respondeu.
func (d *Dispatcher) TestWebhook(ctx context.Context, dest string, body []byte) WebhookResult {
	started := time.Now()
	res := WebhookResult{}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, dest, bytes.NewReader(body))
	if err != nil {
		res.Error = err.Error()
		return res
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "inova-conecta-go")
	resp, err := d.http.Do(req)
	res.Ms = time.Since(started).Milliseconds()
	if err != nil {
		res.Error = scrubURL(err.Error(), dest)
		return res
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
	res.Status, res.Response = resp.StatusCode, string(data)
	res.OK = resp.StatusCode >= 200 && resp.StatusCode < 300
	if !res.OK {
		res.Error = "o webhook respondeu " + resp.Status
	}
	return res
}

// scrubURL tira a query da URL de dentro de mensagens de erro (pode ter segredo).
func scrubURL(msg, dest string) string {
	u, err := url.Parse(dest)
	if err != nil || u.RawQuery == "" {
		return msg
	}
	return strings.ReplaceAll(msg, dest, u.Scheme+"://"+u.Host+u.Path)
}
