// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/session"
)

type advancedSettings struct {
	AlwaysOnline  bool   `json:"alwaysOnline"`
	RejectCall    bool   `json:"rejectCall"`
	MsgRejectCall string `json:"msgRejectCall"`
	ReadMessages  bool   `json:"readMessages"`
	IgnoreGroups  bool   `json:"ignoreGroups"`
	IgnoreStatus  bool   `json:"ignoreStatus"`
}

func advancedOf(s instances.Settings) advancedSettings {
	return advancedSettings{
		AlwaysOnline: s.AlwaysOnline, RejectCall: s.RejectCall, MsgRejectCall: s.MsgRejectCall,
		ReadMessages: s.ReadMessages, IgnoreGroups: s.IgnoreGroups, IgnoreStatus: s.IgnoreStatus,
	}
}

func (a advancedSettings) applyTo(s *instances.Settings) {
	s.AlwaysOnline, s.RejectCall, s.MsgRejectCall = a.AlwaysOnline, a.RejectCall, a.MsgRejectCall
	s.ReadMessages, s.IgnoreGroups, s.IgnoreStatus = a.ReadMessages, a.IgnoreGroups, a.IgnoreStatus
}

// instanceView é a conexão no formato da Evolution Go (o braço lê id, name,
// token, jid, connected e events).
func (h *Handler) instanceView(ctx context.Context, inst instances.Instance) map[string]any {
	token, _ := h.repo.Token(ctx, inst.ID)
	connected, loggedIn := h.sessions.Live(inst.ID)
	qr := ""
	if code, _, err := h.sessions.QR(ctx, inst.ID); err == nil && code != "" {
		qr = qrDataURI(code) + "|" + code
	}
	rabbit := ""
	if inst.Settings.RabbitMQ {
		rabbit = "enabled"
	}
	adv := advancedOf(inst.Settings)
	return map[string]any{
		"id":                inst.ID,
		"name":              inst.Name,
		"token":             token,
		"webhook":           inst.Settings.WebhookURL,
		"rabbitmqEnable":    rabbit,
		"websocketEnable":   "",
		"natsEnable":        "",
		"jid":               inst.JID,
		"qrcode":            qr,
		"connected":         connected && loggedIn,
		"expiration":        0,
		"disconnect_reason": inst.StatusReason,
		"events":            strings.Join(inst.Settings.Events, ","),
		"os_name":           h.deviceName,
		"proxy":             "",
		"client_name":       "",
		"createdAt":         inst.CreatedAt,
		"alwaysOnline":      adv.AlwaysOnline,
		"rejectCall":        adv.RejectCall,
		"msgRejectCall":     adv.MsgRejectCall,
		"readMessages":      adv.ReadMessages,
		"ignoreGroups":      adv.IgnoreGroups,
		"ignoreStatus":      adv.IgnoreStatus,
		// Extras do Inova Conecta Go (o braço ignora).
		"tenant": inst.Tenant,
		"status": inst.Status,
	}
}

func (h *Handler) createInstance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name             string            `json:"name"`
		Token            string            `json:"token"`
		InstanceID       string            `json:"instanceId"`
		Tenant           string            `json:"tenant"`
		AdvancedSettings *advancedSettings `json:"advancedSettings"`
	}
	if !readBody(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Token = strings.TrimSpace(body.Token)
	if body.Name == "" {
		fail(w, http.StatusBadRequest, "name is required")
		return
	}
	if len(body.Name) > 100 || strings.ContainsAny(body.Name, "\r\n\t") {
		fail(w, http.StatusBadRequest, "invalid name")
		return
	}
	if body.Token == "" {
		fail(w, http.StatusBadRequest, "token is required")
		return
	}
	if len(body.Token) < 16 || len(body.Token) > 128 || strings.ContainsAny(body.Token, " \t\r\n") {
		fail(w, http.StatusBadRequest, "invalid token: 16 to 128 characters, no spaces")
		return
	}
	settings := instances.Settings{Events: append([]string(nil), session.DefaultEvents...)}
	if body.AdvancedSettings != nil {
		body.AdvancedSettings.applyTo(&settings)
	}
	inst, _, err := h.repo.Create(r.Context(), instances.CreateParams{
		Name: body.Name, Tenant: strings.TrimSpace(body.Tenant), Token: body.Token, Settings: settings,
	})
	if err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, h.instanceView(r.Context(), inst))
}

func (h *Handler) listInstances(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.List(r.Context())
	if err != nil {
		h.failErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, inst := range list {
		out = append(out, h.instanceView(r.Context(), inst))
	}
	ok(w, out)
}

func (h *Handler) instanceInfo(w http.ResponseWriter, r *http.Request) {
	inst, err := h.repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, h.instanceView(r.Context(), inst))
}

func (h *Handler) deleteInstance(w http.ResponseWriter, r *http.Request) {
	if err := h.sessions.Delete(r.Context(), r.PathValue("id")); err != nil {
		h.failErr(w, err)
		return
	}
	okEmpty(w)
}

// connect grava webhook, eventos e RabbitMQ e abre a conexão (QR, ou código
// de pareamento se vier "phone"). Chamado também com a conexão já aberta, só
// para atualizar os eventos: nesse caso não reconecta.
func (h *Handler) connect(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		WebhookURL      *string  `json:"webhookUrl"`
		Subscribe       []string `json:"subscribe"`
		RabbitmqEnable  *string  `json:"rabbitmqEnable"`
		WebsocketEnable string   `json:"websocketEnable"`
		NatsEnable      string   `json:"natsEnable"`
		Immediate       bool     `json:"immediate"`
		Phone           string   `json:"phone"`
		// Importação de conversas no próximo pareamento (só do Inova Conecta Go):
		// {"from","to","groups"}; null limpa; ausente mantém. Ver docs/api.md.
		History json.RawMessage `json:"history"`
	}
	if !readBody(w, r, &body) {
		return
	}
	history, keepHistory, err := instances.ParseHistoryImport(body.History)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if !keepHistory {
		if err := h.repo.SetHistoryImport(r.Context(), inst.ID, history); err != nil {
			h.failErr(w, err)
			return
		}
	}
	// O braço manda sempre os três campos; quem chamar sem eles (painel, teste
	// manual) não apaga o webhook, os eventos nem o RabbitMQ já salvos.
	settings := inst.Settings
	if body.WebhookURL != nil {
		settings.WebhookURL = strings.TrimSpace(*body.WebhookURL)
	}
	if body.Subscribe != nil {
		settings.Events = normalizeEvents(body.Subscribe)
	}
	if body.RabbitmqEnable != nil {
		settings.RabbitMQ = strings.EqualFold(strings.TrimSpace(*body.RabbitmqEnable), "enabled")
	}
	if err := h.repo.UpdateSettings(r.Context(), inst.ID, inst.Tenant, settings); err != nil {
		h.failErr(w, err)
		return
	}
	if err := h.sessions.ApplyProfile(r.Context(), inst.ID); err != nil {
		h.failErr(w, err)
		return
	}
	h.sessions.NotifyInstanceUpdate(r.Context(), inst, session.SourceEvolution, nil)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	res, err := h.sessions.Connect(ctx, inst.ID, strings.TrimSpace(body.Phone))
	if err != nil {
		h.failErr(w, err)
		return
	}
	data := map[string]any{
		"jid":         res.Instance.JID,
		"webhookUrl":  settings.WebhookURL,
		"eventString": strings.Join(settings.Events, ","),
	}
	if res.PairingCode != "" {
		data["pairingCode"] = res.PairingCode
	}
	ok(w, data)
}

// normalizeEvents deixa em maiúsculas e sem repetir; aceita qualquer nome (o
// braço pode mandar assinaturas que só ele usa).
func normalizeEvents(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, e := range list {
		e = strings.ToUpper(strings.TrimSpace(e))
		if e != "" && !seen[e] && e != "HISTORY_SYNC" && e != "USER_ABOUT" { // retirados: ignorados sem erro
			seen[e] = true
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		out = append(out, session.DefaultEvents...)
	}
	return out
}

func (h *Handler) qr(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	if _, loggedIn := h.sessions.Live(inst.ID); loggedIn {
		fail(w, http.StatusBadRequest, "session already logged in")
		return
	}
	code, _, err := h.sessions.QR(r.Context(), inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	if code == "" {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		if _, err := h.sessions.Connect(ctx, inst.ID, ""); err != nil {
			h.failErr(w, err)
			return
		}
		code = h.sessions.WaitQR(ctx, inst.ID, 15*time.Second)
	}
	if code == "" {
		fail(w, http.StatusBadRequest, "qr code not available yet")
		return
	}
	ok(w, map[string]any{"qrcode": qrDataURI(code), "code": code})
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	connected, loggedIn := h.sessions.Live(inst.ID)
	name := ""
	if loggedIn {
		name = h.sessions.PushName(inst.ID)
	}
	ok(w, map[string]any{"Connected": connected, "LoggedIn": loggedIn, "Name": name})
}

func (h *Handler) disconnect(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	if err := h.sessions.Disconnect(r.Context(), inst.ID); err != nil {
		h.failErr(w, err)
		return
	}
	okEmpty(w)
}

func (h *Handler) reconnect(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, err := h.sessions.Reconnect(ctx, inst.ID); err != nil {
		h.failErr(w, err)
		return
	}
	okEmpty(w)
}

func (h *Handler) forceReconnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Number string `json:"number"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Number) == "" {
		fail(w, http.StatusBadRequest, "number is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := h.sessions.ForceReconnect(ctx, r.PathValue("id"), body.Number); err != nil {
		h.failErr(w, err)
		return
	}
	okEmpty(w)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	if err := h.sessions.Logout(r.Context(), inst.ID); err != nil {
		h.failErr(w, err)
		return
	}
	okEmpty(w)
}

func (h *Handler) getAdvanced(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	ok(w, advancedOf(inst.Settings))
}

func (h *Handler) putAdvanced(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body advancedSettings
	if !readBody(w, r, &body) {
		return
	}
	settings := inst.Settings
	body.applyTo(&settings)
	if err := h.repo.UpdateSettings(r.Context(), inst.ID, inst.Tenant, settings); err != nil {
		h.failErr(w, err)
		return
	}
	if err := h.sessions.ApplyProfile(r.Context(), inst.ID); err != nil {
		h.failErr(w, err)
		return
	}
	h.sessions.NotifyInstanceUpdate(r.Context(), inst, session.SourceEvolution, nil)
	ok(w, body)
}

// failErr traduz os erros internos para o formato da Evolution Go.
func (h *Handler) failErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, instances.ErrNotFound):
		fail(w, http.StatusNotFound, "instance not found")
	case errors.Is(err, instances.ErrTokenTaken):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, session.ErrPaused), errors.Is(err, session.ErrNotConnected):
		fail(w, http.StatusInternalServerError, "no active session found")
	case errors.Is(err, session.ErrInvalidPhone), errors.Is(err, session.ErrNotPairing):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusGatewayTimeout, "timeout")
	default:
		// O detalhe (banco, sistema, WhatsApp) fica só no log.
		h.log.Error("erro na requisição (API compatível)", "erro", err)
		fail(w, http.StatusInternalServerError, "internal error")
	}
}

// failSend é o failErr das falhas de ENVIO de mensagem (/send/*, reação,
// apagar, editar, envio da figurinha): devolve o texto real do erro da
// biblioteca do WhatsApp (ex.: "server returned error 479"), como a Evolution
// Go, porque ajuda quem integra a entender por que a mensagem não saiu. Os
// casos conhecidos (sem sessão, tempo esgotado...) seguem o failErr; os demais
// erros 500 da API continuam genéricos.
func (h *Handler) failSend(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, instances.ErrNotFound), errors.Is(err, instances.ErrTokenTaken),
		errors.Is(err, session.ErrPaused), errors.Is(err, session.ErrNotConnected), errors.Is(err, session.ErrInvalidPhone),
		errors.Is(err, session.ErrNotPairing), errors.Is(err, context.DeadlineExceeded):
		h.failErr(w, err)
	default:
		h.log.Warn("falha ao enviar mensagem (API compatível)", "erro", err)
		fail(w, http.StatusInternalServerError, err.Error())
	}
}

// cancelHistory cancela a importação de conversas: apaga o pedido e, se estiver
// rodando, para de mandar lotes (o webhook recebe HistoryImport "cancelled").
func (h *Handler) cancelHistory(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	running, err := h.sessions.CancelHistory(r.Context(), inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, map[string]any{"cancelled": true, "wasRunning": running})
}
