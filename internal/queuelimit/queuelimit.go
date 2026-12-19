// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package queuelimit limita quantas mensagens cada fila do RabbitMQ guarda.
//
// O limite é uma POLÍTICA do RabbitMQ (max-length + overflow drop-head) que vale
// para todas as filas do vhost: passou do limite, o RabbitMQ descarta só as
// mensagens MAIS ANTIGAS da fila (nunca a fila inteira). Por ser política, dá
// para trocar o valor a qualquer hora sem recriar fila. Limite 0 apaga a
// política (sem limite).
//
// A política é gravada pela API de administração do RabbitMQ (porta 15672):
// mesma máquina e usuário do AMQP_URL, ou RABBITMQ_MANAGEMENT_URL. Um vigia
// confere de minuto em minuto quais filas estão no limite (estão descartando)
// para o painel avisar.
package queuelimit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// PolicyName é o nome da política no RabbitMQ.
const PolicyName = "inova-conecta-limite-filas"

// FullQueue é uma fila que chegou ao limite (descartando as mais antigas).
type FullQueue struct {
	Name     string `json:"name"`
	Messages int    `json:"messages"`
}

// Status é o que o painel mostra.
type Status struct {
	Limit     int         `json:"limit"`               // 0 = sem limite
	Applied   bool        `json:"applied"`             // política gravada no RabbitMQ
	Error     string      `json:"error,omitempty"`     // último erro ao gravar ou conferir
	AtLimit   []FullQueue `json:"atLimit"`             // filas no limite agora
	CheckedAt *time.Time  `json:"checkedAt,omitempty"` // última conferência
}

// Limiter grava a política e vigia as filas.
type Limiter struct {
	base  string // http(s)://host:porta
	user  string
	pass  string
	vhost string
	http  *http.Client
	log   *slog.Logger

	mu       sync.Mutex
	status   Status
	pending  bool // limite pedido ainda não gravado no RabbitMQ (o vigia tenta de novo)
	desired  int
	warnedAt map[string]time.Time
}

// New monta o cliente da API de administração. mgmtURL vazio = deduz do
// amqpURL (mesmo host e usuário, porta 15672). Sem RabbitMQ, devolve nil.
func New(amqpURL, mgmtURL string, log *slog.Logger) (*Limiter, error) {
	if strings.TrimSpace(amqpURL) == "" {
		return nil, nil
	}
	a, err := url.Parse(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("AMQP_URL inválida: %w", err)
	}
	l := &Limiter{http: &http.Client{Timeout: 10 * time.Second}, log: log, warnedAt: map[string]time.Time{}}
	l.vhost = strings.TrimPrefix(a.Path, "/")
	if l.vhost == "" {
		l.vhost = "/"
	} else if v, err := url.PathUnescape(l.vhost); err == nil {
		l.vhost = v
	}
	if a.User != nil {
		l.user = a.User.Username()
		l.pass, _ = a.User.Password()
	}
	if strings.TrimSpace(mgmtURL) != "" {
		m, err := url.Parse(strings.TrimSpace(mgmtURL))
		if err != nil || m.Host == "" {
			return nil, errors.New("RABBITMQ_MANAGEMENT_URL inválida")
		}
		if m.User != nil {
			l.user = m.User.Username()
			l.pass, _ = m.User.Password()
		}
		l.base = m.Scheme + "://" + m.Host
	} else {
		scheme := "http"
		if a.Scheme == "amqps" {
			scheme = "https"
		}
		l.base = scheme + "://" + net.JoinHostPort(a.Hostname(), "15672")
	}
	return l, nil
}

// Status devolve uma cópia do estado atual.
func (l *Limiter) Status() Status {
	if l == nil {
		return Status{AtLimit: []FullQueue{}}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.status
	s.AtLimit = append([]FullQueue{}, s.AtLimit...)
	return s
}

// Want pede um limite: grava agora e, se o RabbitMQ estiver fora, o vigia
// tenta de novo a cada rodada.
func (l *Limiter) Want(ctx context.Context, limit int) error {
	if l == nil {
		return l.Apply(ctx, limit)
	}
	l.mu.Lock()
	l.desired, l.pending = limit, true
	l.status.Limit = limit
	l.mu.Unlock()
	return l.Apply(ctx, limit)
}

// Apply grava (limit > 0) ou apaga (limit == 0) a política. Vale na hora para
// todas as filas, inclusive as que já existem.
func (l *Limiter) Apply(ctx context.Context, limit int) error {
	if l == nil {
		if limit > 0 {
			return errors.New("RabbitMQ não configurado (AMQP_URL)")
		}
		return nil
	}
	path := "/api/policies/" + url.PathEscape(l.vhost) + "/" + PolicyName
	var err error
	if limit > 0 {
		body, _ := json.Marshal(map[string]any{
			"pattern":  ".*",
			"apply-to": "queues",
			// Prioridade baixa: se alguém tiver uma política própria com prioridade
			// maior para alguma fila, a dele vale.
			"priority":   0,
			"definition": map[string]any{"max-length": limit, "overflow": "drop-head"},
		})
		err = l.do(ctx, http.MethodPut, path, body, nil)
	} else {
		err = l.do(ctx, http.MethodDelete, path, nil, nil)
		if errors.Is(err, errNotFound) {
			err = nil
		}
	}
	l.mu.Lock()
	l.status.Limit = limit
	l.status.Applied = err == nil && limit > 0
	if err == nil && l.desired == limit {
		l.pending = false
	}
	if err != nil {
		l.status.Error = "não foi possível gravar a política: " + err.Error()
	} else {
		l.status.Error = ""
	}
	if limit == 0 {
		l.status.AtLimit = []FullQueue{}
	}
	l.mu.Unlock()
	if err != nil {
		return err
	}
	if limit > 0 {
		l.log.Info("limite das filas do RabbitMQ aplicado", "max_mensagens_por_fila", limit, "politica", PolicyName)
	} else {
		l.log.Info("limite das filas do RabbitMQ retirado")
	}
	return nil
}

// Check confere as filas no limite (mensagens >= limite: a próxima que chegar
// tira a mais antiga).
func (l *Limiter) Check(ctx context.Context) {
	if l == nil {
		return
	}
	l.mu.Lock()
	limit := l.status.Limit
	l.mu.Unlock()
	if limit <= 0 {
		return
	}
	var list []struct {
		Name     string `json:"name"`
		Messages int    `json:"messages"`
	}
	err := l.do(ctx, http.MethodGet, "/api/queues/"+url.PathEscape(l.vhost)+"?columns=name,messages", nil, &list)
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.status.CheckedAt = &now
	if err != nil {
		l.status.Error = "não foi possível conferir as filas: " + err.Error()
		return
	}
	if strings.HasPrefix(l.status.Error, "não foi possível conferir") {
		l.status.Error = ""
	}
	full := []FullQueue{}
	for _, q := range list {
		if q.Messages >= limit {
			full = append(full, FullQueue{Name: q.Name, Messages: q.Messages})
		}
	}
	sort.Slice(full, func(i, j int) bool { return full[i].Messages > full[j].Messages })
	l.status.AtLimit = full
	for _, q := range full {
		if t, ok := l.warnedAt[q.Name]; ok && now.Sub(t) < 10*time.Minute {
			continue
		}
		l.warnedAt[q.Name] = now
		l.log.Warn("fila do RabbitMQ no limite: as mensagens mais antigas estão sendo descartadas",
			"fila", q.Name, "mensagens", q.Messages, "limite", limit)
	}
}

// Run vigia as filas até o contexto acabar.
func (l *Limiter) Run(ctx context.Context, every time.Duration) {
	if l == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		l.mu.Lock()
		pending, desired := l.pending, l.desired
		l.mu.Unlock()
		if pending {
			_ = l.Apply(c, desired)
		}
		l.Check(c)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

var errNotFound = errors.New("não encontrado")

func (l *Limiter) do(ctx context.Context, method, path string, body []byte, out any) error {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.base+path, r)
	if err != nil {
		return err
	}
	req.SetBasicAuth(l.user, l.pass)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := l.http.Do(req)
	if err != nil {
		return fmt.Errorf("API de administração do RabbitMQ fora do ar (%s): %w", l.base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("RabbitMQ respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// QueueInfo é o retrato de uma fila (para o painel, a API e o MCP).
type QueueInfo struct {
	Name      string `json:"name"`
	Messages  int    `json:"messages"`  // total na fila
	Ready     int    `json:"ready"`     // esperando quem consome
	Unacked   int    `json:"unacked"`   // entregues e ainda não confirmadas
	Consumers int    `json:"consumers"` // quem está lendo (0 = ninguém)
	State     string `json:"state"`
}

// ErrUnavailable: sem RabbitMQ configurado.
var ErrUnavailable = errors.New("RabbitMQ não configurado (AMQP_URL)")

// ErrQueueNotFound: a fila não existe.
var ErrQueueNotFound = errors.New("fila não encontrada")

// ListQueues lista as filas do vhost, as maiores primeiro.
func (l *Limiter) ListQueues(ctx context.Context) ([]QueueInfo, error) {
	if l == nil {
		return nil, ErrUnavailable
	}
	var raw []struct {
		Name      string `json:"name"`
		Messages  int    `json:"messages"`
		Ready     int    `json:"messages_ready"`
		Unacked   int    `json:"messages_unacknowledged"`
		Consumers int    `json:"consumers"`
		State     string `json:"state"`
	}
	path := "/api/queues/" + url.PathEscape(l.vhost) + "?columns=name,messages,messages_ready,messages_unacknowledged,consumers,state"
	if err := l.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]QueueInfo, 0, len(raw))
	for _, q := range raw {
		out = append(out, QueueInfo{Name: q.Name, Messages: q.Messages, Ready: q.Ready, Unacked: q.Unacked, Consumers: q.Consumers, State: q.State})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Messages != out[j].Messages {
			return out[i].Messages > out[j].Messages
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Purge esvazia uma fila (apaga as mensagens prontas; a fila continua
// existindo e os consumidores seguem ligados). Devolve quantas havia antes.
func (l *Limiter) Purge(ctx context.Context, name string) (int, error) {
	if l == nil {
		return 0, ErrUnavailable
	}
	var info struct {
		Messages int `json:"messages"`
	}
	base := "/api/queues/" + url.PathEscape(l.vhost) + "/" + url.PathEscape(name)
	if err := l.do(ctx, http.MethodGet, base+"?columns=messages", nil, &info); err != nil {
		if errors.Is(err, errNotFound) {
			return 0, ErrQueueNotFound
		}
		return 0, err
	}
	if err := l.do(ctx, http.MethodDelete, base+"/contents", nil, nil); err != nil {
		if errors.Is(err, errNotFound) {
			return 0, ErrQueueNotFound
		}
		return 0, err
	}
	l.log.Warn("fila do RabbitMQ esvaziada", "fila", name, "mensagens_apagadas", info.Messages)
	return info.Messages, nil
}
