package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/logbuf"
	"inova-conecta-go/internal/outbound"
	"inova-conecta-go/internal/session"
)

// Info são dados do servidor mostrados em GET /server/status.
type Info struct {
	FFmpeg      string `json:"ffmpeg"` // caminho, vazio = sem ffmpeg
	QueueNaming string `json:"queueNaming"`
	QRMaxCodes  int    `json:"qrMaxCodes"`
	Panel       bool   `json:"panel"`
	MCP         bool   `json:"mcp"`
	MCPReadOnly bool   `json:"mcpReadOnly"`
}

// SetObservability liga logs, fila de saída e dados do servidor às rotas de
// diagnóstico.
func (s *Server) SetObservability(logs *logbuf.Buffer, dispatcher *outbound.Dispatcher, info Info) {
	s.logs, s.dispatcher, s.info = logs, dispatcher, info
}

func (s *Server) registerObservability(route func(string, access, http.HandlerFunc)) {
	s.registerOperations(route)
	route("GET /server/status", globalOnly, s.serverStatus)
	route("GET /server/settings", globalOnly, s.getServerSettings)
	route("PUT /server/settings", globalOnly, s.putServerSettings)
	route("GET /logs", globalOnly, s.allLogs)
	route("GET /outbox", globalOnly, s.outbox)
	route("GET /instances/{id}/logs", instanceOK, s.instanceLogs)
	route("GET /instances/{id}/history", instanceOK, s.history)
	route("GET /instances/{id}/diagnostics", instanceOK, s.diagnostics)
	route("DELETE /instances/{id}/diagnostics", instanceOK, s.clearDiagnostics)
	route("POST /instances/{id}/reconnect", instanceOK, s.reconnect)
	route("POST /instances/{id}/webhook/test", instanceOK, s.webhookTest)
}

func (s *Server) serverStatus(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	counts := map[string]int{"total": len(list), "online": 0}
	for _, i := range list {
		if c, l := s.sessions.Live(i.ID); c && l {
			counts["online"]++
		}
		counts[string(i.Status)]++
	}
	pending := 0
	if s.dispatcher != nil {
		if p, err := s.dispatcher.PendingList(r.Context(), ""); err == nil {
			for _, x := range p {
				pending += x.Count
			}
		}
	}
	info := s.info
	cur := s.currentSettings()
	info.MCP, info.MCPReadOnly = cur.MCPEnabled, cur.MCPReadOnly
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	writeJSON(w, http.StatusOK, map[string]any{
		"version":   s.version,
		"startedAt": s.started,
		"uptime":    time.Since(s.started).Round(time.Second).String(),
		"go":        runtime.Version(),
		"memoryMB":  mem.Alloc / (1 << 20),
		"instances": counts,
		"rabbitmq": map[string]bool{
			"configured": s.dispatcher != nil && s.dispatcher.RabbitConfigured(),
			"connected":  s.dispatcher != nil && s.dispatcher.RabbitConnected(),
		},
		"outboxPending": pending,
		"queueLimit":    s.limiter.Status(),
		"settings":      info,
	})
}

// logFilter lê os filtros da query: level, q, limit (até 1000) e since
// (RFC3339 ou duração como 30m, 2h).
func logFilter(r *http.Request) logbuf.Filter {
	q := r.URL.Query()
	f := logbuf.Filter{MinLevel: logbuf.ParseLevel(q.Get("level")), Contains: q.Get("q")}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil {
		f.Limit = min(max(n, 1), 1000)
	}
	if v := q.Get("since"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			f.Since = time.Now().Add(-d)
		} else if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.Since = t
		}
	}
	return f
}

func (s *Server) allLogs(w http.ResponseWriter, r *http.Request) {
	if s.logs == nil {
		writeJSON(w, http.StatusOK, []logbuf.Entry{})
		return
	}
	f := logFilter(r)
	if inst := r.URL.Query().Get("instance"); inst != "" {
		// Aceita o nome ou a ID da conexão.
		if i, err := s.repo.Get(r.Context(), inst); err == nil {
			inst = i.Name
		}
		f.Instance = inst
	}
	writeJSON(w, http.StatusOK, s.logs.Query(f))
}

func (s *Server) instanceLogs(w http.ResponseWriter, r *http.Request) {
	inst, err := s.repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	f := logFilter(r)
	f.Instance = inst.Name
	if s.logs == nil {
		writeJSON(w, http.StatusOK, []logbuf.Entry{})
		return
	}
	writeJSON(w, http.StatusOK, s.logs.Query(f))
}

func (s *Server) outbox(w http.ResponseWriter, r *http.Request) {
	if s.dispatcher == nil {
		writeJSON(w, http.StatusOK, []outbound.Pending{})
		return
	}
	list, err := s.dispatcher.PendingList(r.Context(), r.URL.Query().Get("instance"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.repo.Get(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.repo.History(r.Context(), id, limit)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) reconnect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, err := s.sessions.Reconnect(ctx, r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	s.getInstance(w, r)
}

func (s *Server) webhookTest(w http.ResponseWriter, r *http.Request) {
	res, err := s.sessions.TestWebhook(r.Context(), r.PathValue("id"))
	if errors.Is(err, session.ErrNoWebhook) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---------- diagnóstico ----------

// Check é um item do diagnóstico.
type Check struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"` // ok, warn, fail, info
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"` // o que fazer
}

var severity = map[string]int{"ok": 0, "info": 0, "warn": 1, "fail": 2}

func (s *Server) diagnostics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	inst, err := s.repo.Get(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	v := s.view(inst)
	checks := []Check{}
	add := func(c Check) { checks = append(checks, c) }

	// 1. Sessão pareada
	if inst.JID != "" {
		add(Check{ID: "pareada", Label: "Sessão pareada", Status: "ok", Detail: "Número " + strings.SplitN(inst.JID, ":", 2)[0]})
	} else {
		add(Check{ID: "pareada", Label: "Sessão pareada", Status: "fail", Detail: "A conexão não tem sessão salva (nunca pareou ou saiu do aparelho).",
			Hint: "Conecte e leia o QR code (ou use o código de pareamento)."})
	}

	// 2. Conectada agora
	status := Check{ID: "conectada", Label: "Conectada agora"}
	switch {
	case v.Connected && v.LoggedIn:
		status.Status, status.Detail = "ok", "Conectada e pronta para enviar e receber."
	case inst.Status == instances.StatusQR:
		status.Status, status.Detail, status.Hint = "warn", "Esperando a leitura do QR code.", "Leia o QR no celular em Aparelhos conectados."
	case inst.Status == instances.StatusConnecting || inst.Status == instances.StatusReconnecting:
		status.Status, status.Detail, status.Hint = "warn", "Tentando conectar agora.", "Aguarde alguns segundos; se não voltar, veja os logs e as quedas abaixo."
	case inst.Status == instances.StatusLoggedOut:
		status.Status, status.Detail, status.Hint = "fail", "O aparelho foi desconectado pelo celular.", "Pareie de novo (conectar e ler o QR)."
	case inst.Status == instances.StatusQRExpired:
		status.Status, status.Detail, status.Hint = "fail", "O limite de QR codes acabou sem leitura.", "Peça a conexão de novo e leia o QR."
	case inst.Status == instances.StatusBanned:
		status.Status, status.Detail, status.Hint = "fail", "Bloqueio temporário da conta: "+inst.StatusReason, "Espere o prazo do bloqueio e revise o volume de envios."
	case inst.Status == instances.StatusReplaced:
		status.Status, status.Detail, status.Hint = "fail", "Outra conexão abriu com a mesma sessão.", "Verifique se não há outro serviço usando este número; depois reconecte."
	default:
		status.Status, status.Detail = "warn", "Desconectada"+suffix(inst.StatusReason)+"."
		status.Hint = "Conecte de novo (com sessão salva, não precisa de QR)."
	}
	add(status)

	// 3. Volta sozinha
	if inst.AutoConnect {
		add(Check{ID: "automatica", Label: "Volta sozinha ao reiniciar", Status: "ok", Detail: "Reconecta sozinha quando o serviço sobe."})
	} else {
		add(Check{ID: "automatica", Label: "Volta sozinha ao reiniciar", Status: "info", Detail: "Não: foi parada pela API ou ainda não pareou."})
	}

	// 4. Quedas nas últimas 24 h
	if n, err := s.repo.CountSince(ctx, inst.ID, time.Now().Add(-24*time.Hour), "reconnecting"); err == nil {
		c := Check{ID: "quedas", Label: "Quedas nas últimas 24 h", Detail: fmt.Sprintf("%d queda(s).", n)}
		switch {
		case n == 0:
			c.Status = "ok"
		case n <= 3:
			c.Status = "warn"
			c.Hint = "Algumas quedas são normais (rede, reinício). Se aumentar, veja a internet do servidor e o proxy."
		default:
			c.Status = "fail"
			c.Hint = "Conexão instável: confira a rede do servidor, o proxy e se o celular está com internet."
		}
		add(c)
	}

	// 5. Destinos dos eventos
	set := inst.Settings
	if set.WebhookURL == "" && !set.RabbitMQ {
		add(Check{ID: "destino", Label: "Destino dos eventos", Status: "warn", Detail: "Nem webhook nem RabbitMQ: as mensagens recebidas não vão para lugar nenhum.",
			Hint: "Configure a URL do webhook ou ligue o RabbitMQ em Eventos."})
	}
	if set.WebhookURL != "" {
		add(s.webhookReachable(ctx, set.WebhookURL))
	}
	var pending []outbound.Pending
	if s.dispatcher != nil {
		pending, _ = s.dispatcher.PendingList(ctx, inst.ID)
	}
	if set.RabbitMQ {
		c := Check{ID: "rabbitmq", Label: "RabbitMQ"}
		switch {
		case s.dispatcher == nil || !s.dispatcher.RabbitConfigured():
			c.Status, c.Detail, c.Hint = "fail", "Ligado na conexão, mas o servidor não tem AMQP_URL.", "Configure AMQP_URL no servidor ou desligue o RabbitMQ nesta conexão."
		case s.dispatcher.RabbitConnected():
			c.Status, c.Detail = "ok", "Conectado."
		default:
			c.Status, c.Detail = "info", "Sem conexão aberta agora (conecta no próximo evento)."
			for _, p := range pending {
				if p.Target == outbound.TargetRabbit {
					c.Status, c.Detail, c.Hint = "fail", "Não conecta e há eventos esperando: "+p.LastError, "Confira se o RabbitMQ está no ar e se o AMQP_URL está certo."
				}
			}
		}
		add(c)
	}

	// 6. Fila de saída
	total := 0
	for _, p := range pending {
		total += p.Count
	}
	if total == 0 {
		add(Check{ID: "fila", Label: "Eventos parados na fila", Status: "ok", Detail: "Nenhum: tudo entregue."})
	} else {
		oldest := pending[0]
		c := Check{ID: "fila", Label: "Eventos parados na fila", Status: "warn",
			Detail: fmt.Sprintf("%d evento(s) esperando; o mais antigo há %s (%s %s). Último erro: %s", total,
				time.Since(oldest.Oldest).Round(time.Second), oldest.Target, oldest.Destination, oldest.LastError),
			Hint: "Eles serão entregues em ordem quando o destino voltar. Corrija o destino (webhook ou RabbitMQ)."}
		if time.Since(oldest.Oldest) > 30*time.Minute {
			c.Status = "fail"
		}
		add(c)
	}

	// 7. Proxy
	if inst.Proxy != nil {
		add(Check{ID: "proxy", Label: "Proxy", Status: "info", Detail: fmt.Sprintf("Usando %s://%s:%s.", inst.Proxy.Protocol, inst.Proxy.Host, inst.Proxy.Port),
			Hint: "Se a conexão não abre ou cai muito, teste sem o proxy."})
	}

	// 8. Eventos assinados
	ev := strings.Join(set.Events, ", ")
	if ev == "" {
		ev = "padrão (" + strings.Join(session.DefaultEvents, ", ") + ")"
	}
	add(Check{ID: "eventos", Label: "Eventos enviados", Status: "info", Detail: ev})

	// 9. Erros recentes no log
	var recent []logbuf.Entry
	if s.logs != nil {
		recent = s.logs.Query(logbuf.Filter{Instance: inst.Name, Limit: 40})
		bad := s.logs.Query(logbuf.Filter{Instance: inst.Name, MinLevel: slog.LevelWarn, Since: time.Now().Add(-30 * time.Minute), Limit: 100})
		c := Check{ID: "log", Label: "Avisos e erros (30 min)", Status: "ok", Detail: "Nenhum."}
		if len(bad) > 0 {
			last := bad[len(bad)-1]
			c.Status = "warn"
			c.Detail = fmt.Sprintf("%d registro(s). Último: %s", len(bad), last.Message)
			c.Hint = "Veja os logs da conexão para o detalhe."
		}
		add(c)
	}

	worst := "ok"
	for _, c := range checks {
		if severity[c.Status] > severity[worst] {
			worst = c.Status
		}
	}
	summary := map[string]string{"ok": "Tudo certo com esta conexão.", "warn": "Há pontos de atenção.", "fail": "Há problemas a corrigir."}[worst]
	hist, _ := s.repo.History(ctx, inst.ID, 15)

	writeJSON(w, http.StatusOK, map[string]any{
		"instance":    v,
		"status":      worst,
		"summary":     summary,
		"checks":      checks,
		"history":     hist,
		"pending":     pending,
		"recentLogs":  recent,
		"generatedAt": time.Now(),
	})
}

func suffix(reason string) string {
	if reason == "" {
		return ""
	}
	return " (" + reason + ")"
}

// webhookReachable só confere se o endereço responde (HEAD, sem mandar evento).
func (s *Server) webhookReachable(ctx context.Context, dest string) Check {
	c := Check{ID: "webhook", Label: "Webhook responde"}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, dest, nil)
	if err != nil {
		c.Status, c.Detail = "fail", "URL inválida."
		return c
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		c.Status, c.Detail = "fail", "Não respondeu: "+shortErr(err)
		c.Hint = "Confira se o sistema que recebe os eventos está no ar e se a URL está certa. Use \"Testar webhook\" para um envio de verdade."
		return c
	}
	resp.Body.Close()
	c.Status = "ok"
	c.Detail = fmt.Sprintf("Respondeu HTTP %d em %d ms (teste sem enviar evento).", resp.StatusCode, time.Since(started).Milliseconds())
	if resp.StatusCode >= 500 {
		c.Status, c.Hint = "warn", "O endereço está com erro interno; um evento real pode falhar."
	}
	return c
}

func shortErr(err error) string {
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && len(msg)-i < 120 {
		return msg[i+2:]
	}
	if len(msg) > 160 {
		return msg[:160] + "…"
	}
	return msg
}

// clearDiagnostics limpa o diagnóstico da conexão: apaga o histórico de status
// (banco) e os logs dela em memória. O checklist é sempre calculado na hora.
func (s *Server) clearDiagnostics(w http.ResponseWriter, r *http.Request) {
	inst, err := s.repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	hist, err := s.repo.ClearHistory(r.Context(), inst.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	logs := 0
	if s.logs != nil {
		logs = s.logs.ClearInstance(inst.Name)
	}
	s.log.Info("diagnóstico da conexão limpo", "instancia", inst.Name, "historico", hist, "logs", logs)
	writeJSON(w, http.StatusOK, map[string]any{"history": hist, "logs": logs})
}
