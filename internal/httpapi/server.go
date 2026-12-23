// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package httpapi expõe a API REST do Inova Conecta Go.
//
// Autenticação pelo cabeçalho "apikey" (ou "Authorization: Bearer <chave>"):
//   - chave global (GLOBAL_API_KEY): acesso total;
//   - chave da conexão: só as rotas /instances/{id}/... daquela conexão.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"inova-conecta-go/internal/alerts"
	"inova-conecta-go/internal/authguard"
	"inova-conecta-go/internal/backup"
	"inova-conecta-go/internal/health"
	"inova-conecta-go/internal/heartbeat"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/live"
	"inova-conecta-go/internal/logbuf"
	"inova-conecta-go/internal/mcpaudit"
	"inova-conecta-go/internal/outbound"
	"inova-conecta-go/internal/queuelimit"
	"inova-conecta-go/internal/serverconf"
	"inova-conecta-go/internal/session"
)

type Server struct {
	repo      *instances.Repository
	sessions  *session.Manager
	log       *slog.Logger
	globalKey string
	version   string
	cors      map[string]bool // origens liberadas para chamar a API de outro endereço

	started    time.Time
	logs       *logbuf.Buffer
	dispatcher *outbound.Dispatcher
	info       Info
	flags      *serverconf.Flags
	guard      *authguard.Guard // limite de tentativas com chave errada
	// trustedProxies: há TRUSTED_PROXIES (o IP real vem dos cabeçalhos do proxy).
	trustedProxies bool
	limiter        *queuelimit.Limiter
	audit          *mcpaudit.Store
	live           *live.Hub
	restart        func()
	metricsKey     string // chave só para GET /metrics (opcional)
	backups        *backup.Service
	alerts         *alerts.Service
	healthOf       *health.Service    // saúde do número
	contact        *heartbeat.Service // e-mail de contato opcional e sinal de vida
}

// AllowOrigins libera chamadas do navegador vindas desses endereços (ex.: o
// painel hospedado em outro domínio). "*" libera qualquer um.
func (s *Server) AllowOrigins(origins []string) {
	s.cors = map[string]bool{}
	for _, o := range origins {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			s.cors[o] = true
		}
	}
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (s.cors["*"] || s.cors[origin]) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "apikey, Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func New(repo *instances.Repository, sessions *session.Manager, log *slog.Logger, globalKey, version string) *Server {
	return &Server{repo: repo, sessions: sessions, log: log, globalKey: globalKey, version: version, started: time.Now()}
}

type access int

const (
	globalOnly access = iota // só a chave global
	instanceOK               // chave global ou a da própria conexão
)

// Handler monta as rotas. extra registra rotas de outros pacotes (ex.: as
// compatíveis com a Evolution Go).
func (s *Server) Handler(extra ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	for _, register := range extra {
		register(mux)
	}
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /metrics", s.metricsAuth(s.metrics))
	s.registerSetup(mux)

	route := func(pattern string, a access, h http.HandlerFunc) {
		mux.Handle(pattern, s.auth(a, h))
	}
	route("POST /instances", globalOnly, s.createInstance)
	route("GET /instances", globalOnly, s.listInstances)
	route("DELETE /instances/{id}", globalOnly, s.deleteInstance)
	route("POST /instances/{id}/token", globalOnly, s.rotateToken)
	route("GET /instances/{id}/token", instanceOK, s.getToken)
	route("PUT /instances/{id}/name", instanceOK, s.renameInstance)
	route("PUT /instances/{id}/settings", instanceOK, s.updateSettings)
	route("PUT /instances/{id}/proxy", instanceOK, s.updateProxy)

	route("GET /instances/{id}", instanceOK, s.getInstance)
	route("GET /instances/{id}/catalog", instanceOK, s.catalog)
	route("GET /instances/{id}/health", instanceOK, s.numberHealth)
	route("POST /instances/{id}/connect", instanceOK, s.connect)
	route("GET /instances/{id}/qr", instanceOK, s.qr)
	route("GET /instances/{id}/qr.png", instanceOK, s.qrPNG)
	route("POST /instances/{id}/disconnect", instanceOK, s.disconnect)
	route("POST /instances/{id}/logout", instanceOK, s.logout)
	route("POST /instances/{id}/send/text", instanceOK, s.sendText)
	s.registerObservability(route)

	return s.withCORS(withLang(s.withGuard(s.recoverer(mux))))
}

func (s *Server) auth(a access, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("apikey")
		if key == "" {
			key, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		key = strings.TrimSpace(key)
		if key == "" {
			writeError(w, http.StatusUnauthorized, "chave de acesso ausente")
			return
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(s.globalKey)) == 1 {
			next(w, r)
			return
		}
		if a == instanceOK {
			ok, err := s.repo.CheckToken(r.Context(), r.PathValue("id"), key)
			if err != nil {
				s.log.Error("falha ao conferir a chave", "erro", err)
				writeError(w, http.StatusInternalServerError, "erro interno")
				return
			}
			if ok {
				next(w, r)
				return
			}
		}
		writeError(w, http.StatusUnauthorized, "chave de acesso inválida")
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("pânico na requisição", "rota", r.URL.Path, "erro", rec)
				writeError(w, http.StatusInternalServerError, "erro interno")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

var validName = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`)

const errInvalidName = "nome inválido: use de 1 a 64 letras, números, ponto, hífen ou sublinhado"

// settingsBody é a configuração de eventos e comportamento enviada pela API.
type settingsBody struct {
	Tenant       string   `json:"tenant"`
	WebhookURL   string   `json:"webhookUrl"`
	Events       []string `json:"events"`
	RabbitMQ     bool     `json:"rabbitmq"`
	AlwaysOnline bool     `json:"alwaysOnline"`
	RejectCall   bool     `json:"rejectCall"`
	ReadMessages bool     `json:"readMessages"`
	IgnoreGroups bool     `json:"ignoreGroups"`
	IgnoreStatus bool     `json:"ignoreStatus"`
	// Texto enviado a quem ligou quando rejectCall recusa a chamada.
	MsgRejectCall string `json:"msgRejectCall"`
}

// validate confere e normaliza; devolve a mensagem de erro para o usuário.
func (b *settingsBody) validate() (instances.Settings, string) {
	b.Tenant = strings.TrimSpace(b.Tenant)
	if len(b.Tenant) > 64 || strings.ContainsAny(b.Tenant, "\r\n\t") {
		return instances.Settings{}, "empresa (tenant) inválida: até 64 caracteres"
	}
	b.WebhookURL = strings.TrimSpace(b.WebhookURL)
	if b.WebhookURL != "" {
		u, err := url.Parse(b.WebhookURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return instances.Settings{}, "webhookUrl inválida: use http:// ou https://"
		}
	}
	events := []string{}
	seen := map[string]bool{}
	for _, e := range b.Events {
		e = strings.ToUpper(strings.TrimSpace(e))
		if e == "" || seen[e] || e == "HISTORY_SYNC" || e == "USER_ABOUT" { // retirados: ignorados sem erro
			continue
		}
		if !session.KnownEvents[e] {
			return instances.Settings{}, "evento desconhecido: " + e
		}
		seen[e] = true
		events = append(events, e)
	}
	if len(events) == 0 {
		events = append(events, session.DefaultEvents...)
	}
	return instances.Settings{
		WebhookURL: b.WebhookURL, Events: events, RabbitMQ: b.RabbitMQ,
		AlwaysOnline: b.AlwaysOnline, RejectCall: b.RejectCall, ReadMessages: b.ReadMessages,
		IgnoreGroups: b.IgnoreGroups, IgnoreStatus: b.IgnoreStatus, MsgRejectCall: strings.TrimSpace(b.MsgRejectCall),
	}, ""
}

func (s *Server) createInstance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string           `json:"name"`
		Token string           `json:"token"`
		Proxy *instances.Proxy `json:"proxy"`
		settingsBody
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if !validName.MatchString(body.Name) {
		writeError(w, http.StatusBadRequest, errInvalidName)
		return
	}
	body.Token = strings.TrimSpace(body.Token)
	if body.Token != "" && (len(body.Token) < 16 || len(body.Token) > 128 || strings.ContainsAny(body.Token, " \t\r\n")) {
		writeError(w, http.StatusBadRequest, "token inválido: de 16 a 128 caracteres, sem espaços")
		return
	}
	settings, msg := body.settingsBody.validate()
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if body.Proxy != nil && strings.TrimSpace(body.Proxy.Host) == "" {
		body.Proxy = nil
	}
	if body.Proxy != nil {
		if msg := body.Proxy.Normalize(); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}
	inst, token, err := s.repo.Create(r.Context(), instances.CreateParams{
		Name: body.Name, Tenant: body.Tenant, Token: body.Token, Settings: settings,
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if body.Proxy != nil {
		if err := s.repo.SetProxy(r.Context(), inst.ID, body.Proxy); err != nil {
			s.fail(w, err)
			return
		}
		if inst, err = s.repo.Get(r.Context(), inst.ID); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"instance": s.view(inst),
		// A chave só aparece aqui. Guarde: no banco fica apenas o hash.
		"token": token,
	})
}

func (s *Server) listInstances(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.List(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]instanceView, 0, len(list))
	for _, i := range list {
		out = append(out, s.view(i))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getInstance(w http.ResponseWriter, r *http.Request) {
	inst, err := s.repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.view(inst))
}

func (s *Server) deleteInstance(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Delete(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) rotateToken(w http.ResponseWriter, r *http.Request) {
	before, err := s.repo.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	oldToken, _ := s.repo.Token(r.Context(), before.ID)
	token, err := s.repo.RotateToken(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	_ = s.sessions.ApplyProfile(r.Context(), r.PathValue("id"))
	s.sessions.NotifyInstanceUpdate(r.Context(), before, session.SourceInova, &session.InstanceUpdate{NewToken: token, OldToken: oldToken})
	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

// getToken mostra a chave da conexão (o painel tem o botão "mostrar").
func (s *Server) getToken(w http.ResponseWriter, r *http.Request) {
	token, err := s.repo.Token(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

// catalog lê uma página do catálogo da conta (WhatsApp Business), só leitura.
// Query: limit (até 50) e after (o "next" da página anterior).
func (s *Server) catalog(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.repo.Get(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	page, err := s.sessions.Catalog(ctx, id, limit, r.URL.Query().Get("after"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// renameInstance troca o nome da conexão, sem derrubar a sessão. A ID e a chave
// não mudam. No formato "descriptive" as filas do RabbitMQ levam o nome: os
// eventos novos saem nas filas com o nome novo, e as antigas ficam até a conexão
// ser apagada (podem ter mensagens que o consumidor ainda não leu).
func (s *Server) renameInstance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if !validName.MatchString(name) {
		writeError(w, http.StatusBadRequest, errInvalidName)
		return
	}
	id := r.PathValue("id")
	before, err := s.repo.Get(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if name != before.Name {
		if err := s.repo.Rename(r.Context(), id, name); err != nil {
			s.fail(w, err)
			return
		}
		// Primeiro as filas com o nome novo, depois o aviso: quem consome já as encontra.
		if err := s.sessions.ApplyProfile(r.Context(), id); err != nil {
			s.fail(w, err)
			return
		}
		s.log.Info("conexão renomeada", "instancia", name, "nome_anterior", before.Name)
		s.sessions.NotifyInstanceUpdate(r.Context(), before, session.SourceInova, nil)
	}
	s.getInstance(w, r)
}

// updateSettings troca empresa, webhook, eventos, RabbitMQ e as opções avançadas.
// Vale na hora para a conexão aberta.
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var body settingsBody
	if !readJSON(w, r, &body) {
		return
	}
	settings, msg := body.validate()
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	id := r.PathValue("id")
	before, err := s.repo.Get(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.repo.UpdateSettings(r.Context(), id, body.Tenant, settings); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.sessions.ApplyProfile(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	s.sessions.NotifyInstanceUpdate(r.Context(), before, session.SourceInova, nil)
	s.getInstance(w, r)
}

// updateProxy grava ou apaga (host vazio) o proxy da conexão. Vale a partir da
// próxima conexão (desconectar e conectar, ou reiniciar o serviço).
func (s *Server) updateProxy(w http.ResponseWriter, r *http.Request) {
	var body instances.Proxy
	if !readJSON(w, r, &body) {
		return
	}
	id := r.PathValue("id")
	before, err := s.repo.Get(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	var p *instances.Proxy
	if strings.TrimSpace(body.Host) != "" {
		if msg := body.Normalize(); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		p = &body
	}
	if err := s.repo.SetProxy(r.Context(), id, p); err != nil {
		s.fail(w, err)
		return
	}
	s.sessions.NotifyInstanceUpdate(r.Context(), before, session.SourceInova, nil)
	s.getInstance(w, r)
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		// Opcional: número com DDI para parear por código em vez de QR.
		Phone string `json:"phone"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	res, err := s.sessions.Connect(ctx, r.PathValue("id"), body.Phone)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"instance":    s.view(res.Instance),
		"pairingCode": res.PairingCode,
	})
}

func (s *Server) qr(w http.ResponseWriter, r *http.Request) {
	code, count, err := s.sessions.QR(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "count": count, "maxCount": s.sessions.QRMaxCodes()})
}

func (s *Server) qrPNG(w http.ResponseWriter, r *http.Request) {
	code, _, err := s.sessions.QR(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	if code == "" {
		writeError(w, http.StatusNotFound, "nenhum QR disponível agora")
		return
	}
	png, err := qrcode.Encode(code, qrcode.Medium, 320)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func (s *Server) disconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Disconnect(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Logout(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sendText(w http.ResponseWriter, r *http.Request) {
	var body struct {
		To   string `json:"to"`
		Text string `json:"text"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeError(w, http.StatusBadRequest, "texto vazio")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id, ts, err := s.sessions.SendText(ctx, r.PathValue("id"), body.To, body.Text)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "timestamp": ts})
}

type instanceView struct {
	instances.Instance
	Connected   bool   `json:"connected"`
	LoggedIn    bool   `json:"loggedIn"`
	ProfileName string `json:"profileName,omitempty"` // nome do perfil da conta conectada
	Health      string `json:"health,omitempty"`      // saúde do número: learning, green, yellow ou red
}

func (s *Server) view(i instances.Instance) instanceView {
	c, l := s.sessions.Live(i.ID)
	v := instanceView{Instance: i, Connected: c, LoggedIn: l}
	if l {
		v.ProfileName = s.sessions.PushName(i.ID)
	}
	if s.healthOf != nil && i.JID != "" {
		v.Health = s.healthOf.Level(i.ID)
	}
	return v
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, instances.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, instances.ErrTokenTaken):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, session.ErrPaused), errors.Is(err, session.ErrNotConnected), errors.Is(err, session.ErrNotPairing):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, session.ErrCatalogUnavailable):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, session.ErrInvalidPhone):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "tempo esgotado")
	default:
		// O detalhe (banco, sistema) fica só no log: o cliente recebe a mensagem genérica.
		s.log.Error("erro na requisição", "erro", err)
		writeError(w, http.StatusInternalServerError, "erro interno")
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	if isEnglish(w) {
		msg = translateError(msg)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}
