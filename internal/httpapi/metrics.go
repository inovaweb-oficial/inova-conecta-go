// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"context"
	"crypto/subtle"
	"inova-conecta-go/internal/panel"
	"net/http"
	"runtime"
	"strings"
	"time"

	"inova-conecta-go/internal/metrics"
)

func init() {
	metrics.Describe("inova_conecta_events_total", "Eventos publicados (RabbitMQ e/ou webhook), por tipo.")
	metrics.Describe("inova_conecta_deliveries_total", "Tentativas de entrega no destino, por destino e resultado.")
	metrics.Describe("inova_conecta_deliveries_dropped_total", "Eventos descartados da fila de saída por ficarem velhos demais.")
	metrics.Describe("inova_conecta_messages_sent_total", "Mensagens enviadas pela API, por resultado.")
	metrics.Describe("inova_conecta_status_changes_total", "Mudanças de status das conexões (reconnecting = quedas).")
	metrics.Describe("inova_conecta_queues_deleted_total", "Filas do RabbitMQ apagadas junto com conexões apagadas.")
	metrics.Describe("inova_conecta_history_messages_total", "Mensagens do histórico mandadas ao webhook (importação de conversas).")
	metrics.Describe("inova_conecta_panics_total", "Erros inesperados (pânico) contidos numa tarefa da conexão, sem derrubar o processo.")
}

// SetMetricsKey define uma chave só para GET /metrics (o Prometheus não
// precisa da chave global). Vazia: só a chave global abre a rota.
func (s *Server) SetMetricsKey(key string) { s.metricsKey = strings.TrimSpace(key) }

// health responde 200 quando o serviço e o banco estão de pé (usado pelo
// healthcheck do Docker); 503 se o banco não responder em 2 s.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.repo.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "erro", "version": s.version, "database": "sem resposta"})
		return
	}
	// panel: arquivo principal do painel embutido; o painel aberto compara com o
	// seu e se atualiza quando o servidor tem uma versão nova.
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": s.version, "database": "ok", "panel": panel.BuildID()})
}

// metricsAuth aceita a chave de métricas ou a global, por apikey ou Bearer.
func (s *Server) metricsAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("apikey")
		if key == "" {
			key, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		key = strings.TrimSpace(key)
		ok := key != "" && (subtle.ConstantTimeCompare([]byte(key), []byte(s.globalKey)) == 1 ||
			(s.metricsKey != "" && subtle.ConstantTimeCompare([]byte(key), []byte(s.metricsKey)) == 1))
		if !ok {
			writeError(w, http.StatusUnauthorized, "chave de acesso ausente ou inválida")
			return
		}
		next(w, r)
	}
}

// metrics escreve os números do servidor no formato de texto do Prometheus.
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	gauges := []metrics.Gauge{
		{Name: "inova_conecta_info", Help: "Versão do serviço e do Go.", Labels: []string{"version", s.version, "go", runtime.Version()}, Value: 1},
		{Name: "inova_conecta_uptime_seconds", Help: "Segundos desde a subida.", Value: float64(int64(time.Since(s.started).Seconds()))},
	}

	if list, err := s.repo.List(r.Context()); err == nil {
		byStatus := map[string]int{}
		online := 0
		for _, i := range list {
			byStatus[string(i.Status)]++
			if c, l := s.sessions.Live(i.ID); c && l {
				online++
			}
		}
		gauges = append(gauges,
			metrics.Gauge{Name: "inova_conecta_instances_total", Help: "Conexões cadastradas.", Value: float64(len(list))},
			metrics.Gauge{Name: "inova_conecta_instances_online", Help: "Conexões no ar agora (conectadas e autenticadas).", Value: float64(online)})
		for st, n := range byStatus {
			gauges = append(gauges, metrics.Gauge{Name: "inova_conecta_instances", Help: "Conexões por status gravado.", Labels: []string{"status", st}, Value: float64(n)})
		}
	}

	if s.dispatcher != nil {
		up := 0.0
		if s.dispatcher.RabbitConnected() {
			up = 1
		}
		if s.dispatcher.RabbitConfigured() {
			gauges = append(gauges, metrics.Gauge{Name: "inova_conecta_rabbitmq_connected", Help: "1 = ligado ao RabbitMQ.", Value: up})
			if ql := s.limiter.Status(); ql.Limit > 0 {
				gauges = append(gauges,
					metrics.Gauge{Name: "inova_conecta_queue_max_length", Help: "Limite de mensagens por fila do RabbitMQ (política).", Value: float64(ql.Limit)},
					metrics.Gauge{Name: "inova_conecta_queues_at_limit", Help: "Filas no limite (descartando as mensagens mais antigas).", Value: float64(len(ql.AtLimit))})
			}
		}
		if list, err := s.dispatcher.PendingList(r.Context(), ""); err == nil {
			byTarget := map[string]int{"rabbitmq": 0, "webhook": 0}
			for _, p := range list {
				byTarget[string(p.Target)] += p.Count
			}
			for t, n := range byTarget {
				gauges = append(gauges, metrics.Gauge{Name: "inova_conecta_outbox_pending", Help: "Eventos parados na fila de saída esperando o destino voltar.", Labels: []string{"target", t}, Value: float64(n)})
			}
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	gauges = append(gauges,
		metrics.Gauge{Name: "inova_conecta_memory_heap_bytes", Help: "Memória em uso pelo Go (heap).", Value: float64(mem.HeapAlloc)},
		metrics.Gauge{Name: "inova_conecta_memory_sys_bytes", Help: "Memória pedida ao sistema pelo Go.", Value: float64(mem.Sys)},
		metrics.Gauge{Name: "inova_conecta_goroutines", Help: "Goroutines em execução.", Value: float64(runtime.NumGoroutine())},
	)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	metrics.Write(w, gauges)
}
