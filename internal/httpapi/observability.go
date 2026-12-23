// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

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
	"inova-conecta-go/internal/netguard"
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
	writeJSON(w, http.StatusOK, translateHistory(w, list))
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
	if isEnglish(w) {
		res.Error = translateError(res.Error)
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
		add(Check{ID: "pareada", Label: tr(w, "Sessão pareada", "Paired session"), Status: "ok", Detail: tr(w, "Número ", "Number ") + strings.SplitN(inst.JID, ":", 2)[0]})
	} else {
		add(Check{ID: "pareada", Label: tr(w, "Sessão pareada", "Paired session"), Status: "fail", Detail: tr(w, "A conexão não tem sessão salva (nunca pareou ou saiu do aparelho).", "The connection has no saved session (never paired or logged out)."),
			Hint: tr(w, "Conecte e leia o QR code (ou use o código de pareamento).", "Connect and scan the QR code (or use the pairing code).")})
	}

	// 2. Conectada agora
	status := Check{ID: "conectada", Label: tr(w, "Conectada agora", "Connected now")}
	switch {
	case v.Connected && v.LoggedIn:
		status.Status, status.Detail = "ok", tr(w, "Conectada e pronta para enviar e receber.", "Connected and ready to send and receive.")
	case inst.Status == instances.StatusQR:
		status.Status, status.Detail, status.Hint = "warn", tr(w, "Esperando a leitura do QR code.", "Waiting for the QR code to be scanned."), tr(w, "Leia o QR no celular em Aparelhos conectados.", "Scan the QR on the phone under Linked devices.")
	case inst.Status == instances.StatusConnecting || inst.Status == instances.StatusReconnecting:
		status.Status, status.Detail, status.Hint = "warn", tr(w, "Tentando conectar agora.", "Trying to connect now."), tr(w, "Aguarde alguns segundos; se não voltar, veja os logs e as quedas abaixo.", "Wait a few seconds; if it does not come back, check the logs and drops below.")
	case inst.Status == instances.StatusLoggedOut:
		status.Status, status.Detail, status.Hint = "fail", tr(w, "O aparelho foi desconectado pelo celular.", "The device was unlinked from the phone."), tr(w, "Pareie de novo (conectar e ler o QR).", "Pair again (connect and scan the QR).")
	case inst.Status == instances.StatusQRExpired:
		status.Status, status.Detail, status.Hint = "fail", tr(w, "O limite de QR codes acabou sem leitura.", "The QR code limit ran out without a scan."), tr(w, "Peça a conexão de novo e leia o QR.", "Request the connection again and scan the QR.")
	case inst.Status == instances.StatusBanned:
		status.Status, status.Detail, status.Hint = "fail", tr(w, "Bloqueio temporário da conta: ", "Temporary account ban: ")+translateReason(w, inst.StatusReason), tr(w, "Espere o prazo do bloqueio e revise o volume de envios.", "Wait for the ban to expire and review your sending volume.")
	case inst.Status == instances.StatusReplaced:
		status.Status, status.Detail, status.Hint = "fail", tr(w, "Outra conexão abriu com a mesma sessão.", "Another connection opened with the same session."), tr(w, "Verifique se não há outro serviço usando este número; depois reconecte.", "Check that no other service is using this number; then reconnect.")
	default:
		status.Status, status.Detail = "warn", tr(w, "Desconectada", "Disconnected")+suffix(translateReason(w, inst.StatusReason))+"."
		status.Hint = tr(w, "Conecte de novo (com sessão salva, não precisa de QR).", "Connect again (with a saved session, no QR is needed).")
	}
	add(status)

	// 3. Volta sozinha
	if inst.AutoConnect {
		add(Check{ID: "automatica", Label: tr(w, "Volta sozinha ao reiniciar", "Comes back on restart"), Status: "ok", Detail: tr(w, "Reconecta sozinha quando o serviço sobe.", "Reconnects on its own when the service starts.")})
	} else {
		add(Check{ID: "automatica", Label: tr(w, "Volta sozinha ao reiniciar", "Comes back on restart"), Status: "info", Detail: tr(w, "Não: foi parada pela API ou ainda não pareou.", "No: it was stopped through the API or has not paired yet.")})
	}

	// 4. Quedas nas últimas 24 h
	if d, err := s.repo.DropsSince(ctx, inst.ID, time.Now().Add(-24*time.Hour), time.Now().Add(-dropsRecent)); err == nil {
		add(dropsCheck(w, d, v.Connected && v.LoggedIn))
	}

	// 5. Destinos dos eventos
	set := inst.Settings
	if set.WebhookURL == "" && !set.RabbitMQ {
		add(Check{ID: "destino", Label: tr(w, "Destino dos eventos", "Event destination"), Status: "warn", Detail: tr(w, "Nem webhook nem RabbitMQ: as mensagens recebidas não vão para lugar nenhum.", "Neither webhook nor RabbitMQ: received messages go nowhere."),
			Hint: tr(w, "Configure a URL do webhook ou ligue o RabbitMQ em Eventos.", "Set the webhook URL or turn RabbitMQ on under Events.")})
	}
	if set.WebhookURL != "" {
		add(s.webhookReachable(ctx, w, set.WebhookURL))
	}
	var pending []outbound.Pending
	if s.dispatcher != nil {
		pending, _ = s.dispatcher.PendingList(ctx, inst.ID)
	}
	if set.RabbitMQ {
		c := Check{ID: "rabbitmq", Label: "RabbitMQ"}
		switch {
		case s.dispatcher == nil || !s.dispatcher.RabbitConfigured():
			c.Status, c.Detail, c.Hint = "fail", tr(w, "Ligado na conexão, mas o servidor não tem AMQP_URL.", "On for this connection, but the server has no AMQP_URL."), tr(w, "Configure AMQP_URL no servidor ou desligue o RabbitMQ nesta conexão.", "Set AMQP_URL on the server or turn RabbitMQ off for this connection.")
		case s.dispatcher.RabbitConnected():
			c.Status, c.Detail = "ok", tr(w, "Conectado.", "Connected.")
		default:
			c.Status, c.Detail = "info", tr(w, "Sem conexão aberta agora (conecta no próximo evento).", "No open connection right now (connects on the next event).")
			for _, p := range pending {
				if p.Target == outbound.TargetRabbit {
					c.Status, c.Detail, c.Hint = "fail", tr(w, "Não conecta e há eventos esperando: ", "Cannot connect and there are events waiting: ")+p.LastError, tr(w, "Confira se o RabbitMQ está no ar e se o AMQP_URL está certo.", "Check that RabbitMQ is up and AMQP_URL is right.")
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
		add(Check{ID: "fila", Label: tr(w, "Eventos parados na fila", "Events waiting in the outbox"), Status: "ok", Detail: tr(w, "Nenhum: tudo entregue.", "None: everything delivered.")})
	} else {
		oldest := pending[0]
		c := Check{ID: "fila", Label: tr(w, "Eventos parados na fila", "Events waiting in the outbox"), Status: "warn",
			Detail: fmt.Sprintf(tr(w, "%d evento(s) esperando; o mais antigo há %s (%s %s). Último erro: %s", "%d event(s) waiting; the oldest for %s (%s %s). Last error: %s"), total,
				time.Since(oldest.Oldest).Round(time.Second), oldest.Target, oldest.Destination, oldest.LastError),
			Hint: tr(w, "Eles serão entregues em ordem quando o destino voltar. Corrija o destino (webhook ou RabbitMQ).", "They will be delivered in order when the destination comes back. Fix the destination (webhook or RabbitMQ).")}
		if time.Since(oldest.Oldest) > 30*time.Minute {
			c.Status = "fail"
		}
		add(c)
	}

	// 7. Proxy
	if inst.Proxy != nil {
		add(Check{ID: "proxy", Label: "Proxy", Status: "info", Detail: fmt.Sprintf(tr(w, "Usando %s://%s:%s.", "Using %s://%s:%s."), inst.Proxy.Protocol, inst.Proxy.Host, inst.Proxy.Port),
			Hint: tr(w, "Se a conexão não abre ou cai muito, teste sem o proxy.", "If the connection does not open or drops a lot, test without the proxy.")})
	}

	// 8. Eventos assinados
	ev := strings.Join(set.Events, ", ")
	if ev == "" {
		ev = tr(w, "padrão (", "default (") + strings.Join(session.DefaultEvents, ", ") + ")"
	}
	add(Check{ID: "eventos", Label: tr(w, "Eventos enviados", "Events sent"), Status: "info", Detail: ev})

	// 9. Erros recentes no log
	var recent []logbuf.Entry
	if s.logs != nil {
		recent = s.logs.Query(logbuf.Filter{Instance: inst.Name, Limit: 40})
		bad := s.logs.Query(logbuf.Filter{Instance: inst.Name, MinLevel: slog.LevelWarn, Since: time.Now().Add(-30 * time.Minute), Limit: 100})
		c := Check{ID: "log", Label: tr(w, "Avisos e erros (30 min)", "Warnings and errors (30 min)"), Status: "ok", Detail: tr(w, "Nenhum.", "None.")}
		if len(bad) > 0 {
			last := bad[len(bad)-1]
			c.Status = "warn"
			c.Detail = fmt.Sprintf(tr(w, "%d registro(s). Último: %s", "%d record(s). Last: %s"), len(bad), last.Message)
			c.Hint = tr(w, "Veja os logs da conexão para o detalhe.", "See the connection logs for details.")
		}
		add(c)
	}

	worst := "ok"
	for _, c := range checks {
		if severity[c.Status] > severity[worst] {
			worst = c.Status
		}
	}
	summary := map[string]string{"ok": tr(w, "Tudo certo com esta conexão.", "All good with this connection."), "warn": tr(w, "Há pontos de atenção.", "There are points that need attention."), "fail": tr(w, "Há problemas a corrigir.", "There are problems to fix.")}[worst]
	hist, _ := s.repo.History(ctx, inst.ID, 15)

	writeJSON(w, http.StatusOK, map[string]any{
		"instance":    v,
		"status":      worst,
		"summary":     summary,
		"checks":      checks,
		"history":     translateHistory(w, hist),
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
func (s *Server) webhookReachable(ctx context.Context, w http.ResponseWriter, dest string) Check {
	c := Check{ID: "webhook", Label: tr(w, "Webhook responde", "Webhook responds")}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, dest, nil)
	if err != nil {
		c.Status, c.Detail = "fail", tr(w, "URL inválida.", "Invalid URL.")
		return c
	}
	client := netguard.Client(5*time.Second, false) // só internet pública e redes liberadas
	started := time.Now()
	resp, err := client.Do(req)
	if errors.Is(err, netguard.ErrBlocked) {
		c.Status, c.Detail = "fail", tr(w, "Endereço interno bloqueado (proteção contra SSRF): o webhook aponta para a rede interna.", "Internal address blocked (SSRF protection): the webhook points to the internal network.")
		c.Hint = tr(w, "Se esse destino é de confiança (ex.: o sistema que recebe os eventos na mesma rede), libere o IP ou a rede em OUTBOUND_ALLOW_NETWORKS e reinicie o serviço.", "If this destination is trusted (e.g. the system receiving the events on the same network), allow its IP or network in OUTBOUND_ALLOW_NETWORKS and restart the service.")
		return c
	}
	if err != nil {
		c.Status, c.Detail = "fail", tr(w, "Não respondeu: ", "Did not answer: ")+shortErr(err)
		c.Hint = tr(w, "Confira se o sistema que recebe os eventos está no ar e se a URL está certa. Use \"Testar webhook\" para um envio de verdade.", "Check that the system receiving the events is up and the URL is right. Use \"Test webhook\" for a real delivery.")
		return c
	}
	resp.Body.Close()
	c.Status = "ok"
	c.Detail = fmt.Sprintf(tr(w, "Respondeu HTTP %d em %d ms (teste sem enviar evento).", "Answered HTTP %d in %d ms (test without sending an event)."), resp.StatusCode, time.Since(started).Milliseconds())
	if resp.StatusCode >= 500 {
		c.Status, c.Hint = "warn", tr(w, "O endereço está com erro interno; um evento real pode falhar.", "The address returns an internal error; a real event may fail.")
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

// dropsRecent é até quando uma queda conta como problema de agora. Depois disso
// ela só aparece como informação: já passou, e rodar de novo não mudaria nada.
const dropsRecent = time.Hour

// dropsCheck avalia as quedas das últimas 24 h pelo que aconteceu há pouco.
func dropsCheck(w http.ResponseWriter, d instances.Drops, online bool) Check {
	c := Check{ID: "quedas", Label: tr(w, "Quedas nas últimas 24 h", "Drops in the last 24 h"), Status: "ok",
		Detail: fmt.Sprintf(tr(w, "%d queda(s).", "%d drop(s)."), d.Total)}
	if d.Total == 0 {
		return c
	}
	c.Detail = fmt.Sprintf(tr(w, "%d queda(s), a última há %s.", "%d drop(s), the last one %s ago."), d.Total, agoText(time.Since(d.Last)))
	switch {
	case d.Recent > 3:
		c.Status = "fail"
		c.Hint = tr(w, "Conexão instável: confira a rede do servidor, o proxy e se o celular está com internet.", "Unstable connection: check the server's network, the proxy and whether the phone has internet.")
	case d.Recent > 0:
		c.Status = "warn"
		c.Hint = tr(w, "Uma queda ou outra é normal (rede). Se aumentar, veja a internet do servidor e o proxy.", "A drop now and then is normal (network). If it grows, check the server's internet and the proxy.")
	default:
		c.Status = "info"
		if online {
			c.Detail += tr(w, " Estável desde então.", " Stable since then.")
		}
		if d.Total > 3 {
			c.Hint = tr(w, "Nada agora. Se voltar a acontecer, confira a internet do servidor e o proxy.", "Nothing now. If it happens again, check the server's internet and the proxy.")
		}
	}
	return c
}

// agoText resume um tempo decorrido: "8 min" ou "9 h".
func agoText(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d min", max(1, int(d.Minutes())))
	}
	return fmt.Sprintf("%d h", int(d.Hours()))
}
