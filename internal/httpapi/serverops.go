// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

// Operação do servidor à distância (usada pelo painel, pela API e pelo MCP):
// filas do RabbitMQ (ver e esvaziar), recursos (CPU, memória, disco),
// auditoria do MCP e reiniciar o serviço. Tudo só com a chave global.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"inova-conecta-go/internal/live"
	"inova-conecta-go/internal/mcpaudit"
	"inova-conecta-go/internal/queuelimit"
	"inova-conecta-go/internal/sysinfo"
)

// SetOperations liga a auditoria do MCP e o reinício do serviço (restart
// encerra o processo com calma; o Docker o sobe de novo).
func (s *Server) SetOperations(audit *mcpaudit.Store, restart func()) {
	s.audit, s.restart = audit, restart
}

func (s *Server) registerOperations(route func(string, access, http.HandlerFunc)) {
	route("GET /server/queues", globalOnly, s.listQueues)
	route("DELETE /server/queues/{name}/messages", globalOnly, s.purgeQueue)
	route("GET /server/resources", globalOnly, s.resources)
	route("GET /server/mcp-audit", globalOnly, s.mcpAudit)
	route("GET /server/security", globalOnly, s.getSecurity)
	route("PUT /server/security", globalOnly, s.putSecurity)
	route("DELETE /server/security/blocked/{ip}", globalOnly, s.unblockIP)
	route("GET /server/mcp-key", globalOnly, s.getMCPKey)
	route("POST /server/mcp-key", globalOnly, s.newMCPKey)
	route("DELETE /server/mcp-key", globalOnly, s.revokeMCPKey)
	route("POST /server/restart", globalOnly, s.restartServer)
	route("GET /server/email", globalOnly, s.getServerEmail)
	route("PUT /server/email", globalOnly, s.putServerEmail)
	route("GET /server/events", globalOnly, s.events)
	s.registerBackup(route)
	s.registerAlerts(route)
}

func (s *Server) listQueues(w http.ResponseWriter, r *http.Request) {
	list, err := s.limiter.ListQueues(r.Context())
	if err != nil {
		s.queueError(w, err)
		return
	}
	totalMsgs, noConsumer := 0, 0
	for _, q := range list {
		totalMsgs += q.Messages
		if q.Consumers == 0 {
			noConsumer++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"queues": list, "total": len(list), "messages": totalMsgs, "withoutConsumer": noConsumer,
		"limit": s.limiter.Status().Limit,
	})
}

func (s *Server) purgeQueue(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, "informe a fila")
		return
	}
	n, err := s.limiter.Purge(r.Context(), name)
	if err != nil {
		s.queueError(w, err)
		return
	}
	s.log.Warn("fila do RabbitMQ esvaziada pela API", "fila", name, "mensagens_apagadas", n)
	go s.limiter.Check(context.WithoutCancel(r.Context()))
	writeJSON(w, http.StatusOK, map[string]any{"queue": name, "purged": n})
}

func (s *Server) queueError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, queuelimit.ErrUnavailable):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, queuelimit.ErrQueueNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusBadGateway, err.Error())
	}
}

func (s *Server) resources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, sysinfo.Take(r.Context(), 500*time.Millisecond))
}

func (s *Server) mcpAudit(w http.ResponseWriter, r *http.Request) {
	if s.audit == nil {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []mcpaudit.Entry{}})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.audit.List(r.Context(), limit, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": list, "retentionDays": int(mcpaudit.Retention.Hours() / 24)})
}

var restartOnce sync.Once

func (s *Server) restartServer(w http.ResponseWriter, r *http.Request) {
	if s.restart == nil {
		writeError(w, http.StatusNotImplemented, "reinício indisponível")
		return
	}
	s.log.Warn("reinício do serviço pedido pela API")
	writeJSON(w, http.StatusAccepted, map[string]any{
		"restarting": true,
		"message":    "o serviço vai se encerrar em 1 s e o Docker o sobe de novo (as conexões voltam sozinhas em alguns segundos)",
	})
	restartOnce.Do(func() {
		go func() {
			time.Sleep(time.Second) // dá tempo de a resposta sair
			s.restart()
		}()
	})
}

// SetLive liga os avisos em tempo real do painel.
func (s *Server) SetLive(h *live.Hub) { s.live = h }

// events é o canal em tempo real do painel (Server-Sent Events): manda
// "instance" com a ID a cada mudança numa conexão (criada, apagada, status,
// configuração), "resync" quando avisos se perderam e um "ping" a cada 25 s.
// O painel lê com fetch (para mandar a chave no cabeçalho) e recarrega a tela.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok || s.live == nil {
		writeError(w, http.StatusNotImplemented, "eventos em tempo real indisponíveis")
		return
	}
	// Conexão longa: sem o prazo de escrita do servidor.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx: não segurar o fluxo
	w.WriteHeader(http.StatusOK)

	ch, stop := s.live.Subscribe()
	defer stop()
	write := func(event, data string) bool {
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !write("ready", `{"version":"`+s.version+`"}`) {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case e, open := <-ch:
			if !open {
				return
			}
			b, _ := json.Marshal(e)
			if !write(e.Kind, string(b)) {
				return
			}
		}
	}
}
