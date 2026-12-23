// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package compat expõe as rotas no formato da Evolution Go (/instance, /send,
// /message, /user), para o braço evolution-go-service do InovaWeb comandar o
// Inova Conecta Go sem mudança nenhuma. Contrato: docs/api.md, seção 6.
//
// Regras do formato:
//   - autenticação no cabeçalho "apikey": a chave global nas rotas de
//     administração; a chave da conexão nas demais (é ela que diz qual conexão);
//   - sucesso: {"message":"success","data":...}; erro: {"error":"..."}.
package compat

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/media"
	"inova-conecta-go/internal/session"
)

type Handler struct {
	repo        *instances.Repository
	sessions    *session.Manager
	log         *slog.Logger
	globalKey   string
	deviceName  string
	recipients  *recipientCache
	checkExists bool
	loader      *media.Loader
	ffmpeg      *media.FFmpeg
}

type Options struct {
	GlobalKey  string
	DeviceName string
	// CheckUserExists: antes de enviar, confere se o número tem conta (e usa o
	// número que o servidor devolve, já resolvendo o 9º dígito). Padrão: ligado.
	CheckUserExists bool
	// MediaMaxBytes: tamanho máximo de uma mídia recebida para envio.
	MediaMaxBytes int64
	// FFmpeg: conversões de áudio, figurinha e prévia de vídeo (pode faltar).
	FFmpeg *media.FFmpeg
}

func New(repo *instances.Repository, sessions *session.Manager, log *slog.Logger, opts Options) *Handler {
	return &Handler{
		repo: repo, sessions: sessions, log: log.With("api", "compat"),
		globalKey: opts.GlobalKey, deviceName: opts.DeviceName,
		recipients: newRecipientCache(), checkExists: opts.CheckUserExists,
		loader: media.NewLoader(opts.MediaMaxBytes), ffmpeg: opts.FFmpeg,
	}
}

// Register registra as rotas no mux.
func (h *Handler) Register(mux *http.ServeMux) {
	global := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, h.requireGlobal(fn)) }
	inst := func(pattern string, fn func(http.ResponseWriter, *http.Request, instances.Instance)) {
		mux.Handle(pattern, h.requireInstance(fn))
	}

	// Instâncias (administração: chave global).
	global("POST /instance/create", h.createInstance)
	global("GET /instance/all", h.listInstances)
	global("DELETE /instance/delete/{id}", h.deleteInstance)
	mux.Handle("POST /instance/forcereconnect/{id}", h.requireGlobalOrOwner(h.forceReconnect))

	// Instância da chave.
	inst("POST /instance/connect", h.connect)
	inst("POST /instance/connect/{$}", h.connect)
	inst("GET /instance/qr", h.qr)
	inst("GET /instance/qr/{$}", h.qr)
	inst("GET /instance/status", h.status)
	inst("POST /instance/disconnect", h.disconnect)
	inst("DELETE /instance/history", h.cancelHistory)
	inst("POST /instance/reconnect", h.reconnect)
	inst("DELETE /instance/logout", h.logout)
	// "/instance/info/{id}" e "/instance/{id}/advanced-settings" se sobrepõem no
	// roteador: uma rota só decide pelo caminho.
	mux.HandleFunc("GET /instance/{a}/{b}", func(w http.ResponseWriter, r *http.Request) {
		a, b := r.PathValue("a"), r.PathValue("b")
		switch {
		case a == "info":
			r.SetPathValue("id", b)
			h.requireGlobal(h.instanceInfo).ServeHTTP(w, r)
		case b == "advanced-settings":
			r.SetPathValue("id", a)
			h.requireInstance(h.getAdvanced).ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	inst("PUT /instance/{id}/advanced-settings", h.putAdvanced)

	// Envio.
	inst("POST /send/text", h.sendText)
	inst("POST /send/media", h.sendMedia)
	inst("POST /send/sticker", h.sendSticker)
	inst("POST /send/location", h.sendLocation)
	inst("POST /send/contact", h.sendContact)
	inst("POST /send/poll", h.sendPoll)
	inst("POST /send/link", h.sendLink)
	inst("POST /send/button", h.sendButton)
	inst("POST /send/list", h.sendList)
	inst("POST /send/carousel", h.sendCarousel)
	inst("POST /send/story", h.sendStory)

	// Mensagens.
	inst("POST /message/react", h.react)
	inst("POST /message/presence", h.presence)
	inst("POST /message/markread", h.markRead)
	inst("POST /message/delete", h.deleteMessage)
	inst("POST /message/edit", h.editMessage)
	inst("POST /message/status", h.messageStatus)

	// Usuário.
	inst("POST /user/check", h.checkUser)
	inst("POST /user/avatar", h.avatar)
	inst("GET /user/contacts", h.contacts)
	inst("POST /user/profileName", h.profileName)
	inst("POST /user/profilePicture", h.profilePicture)
}

func apikey(r *http.Request) string {
	key := strings.TrimSpace(r.Header.Get("apikey"))
	if key == "" {
		key, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		key = strings.TrimSpace(key)
	}
	return key
}

func (h *Handler) isGlobal(key string) bool {
	return key != "" && subtle.ConstantTimeCompare([]byte(key), []byte(h.globalKey)) == 1
}

func (h *Handler) requireGlobal(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.isGlobal(apikey(r)) {
			fail(w, http.StatusUnauthorized, "not authorized")
			return
		}
		fn(w, r)
	})
}

// requireInstance acha a conexão pela chave do cabeçalho.
func (h *Handler) requireInstance(fn func(http.ResponseWriter, *http.Request, instances.Instance)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := apikey(r)
		if key == "" {
			fail(w, http.StatusUnauthorized, "not authorized")
			return
		}
		inst, err := h.repo.FindByToken(r.Context(), key)
		if err != nil {
			if errors.Is(err, instances.ErrNotFound) {
				fail(w, http.StatusUnauthorized, "not authorized")
				return
			}
			h.log.Error("falha ao procurar a conexão pela chave", "erro", err)
			fail(w, http.StatusInternalServerError, "internal error")
			return
		}
		// Rotas com {id} no caminho: a chave tem que ser da mesma conexão.
		if id := r.PathValue("id"); id != "" && id != inst.ID {
			fail(w, http.StatusUnauthorized, "not authorized")
			return
		}
		fn(w, r, inst)
	})
}

// requireGlobalOrOwner aceita a chave global ou a chave da própria conexão do {id}.
func (h *Handler) requireGlobalOrOwner(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := apikey(r)
		if h.isGlobal(key) {
			fn(w, r)
			return
		}
		if key != "" {
			if ok, err := h.repo.CheckToken(r.Context(), r.PathValue("id"), key); err == nil && ok {
				fn(w, r)
				return
			}
		}
		fail(w, http.StatusUnauthorized, "not authorized")
	})
}

func ok(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{"message": "success", "data": data})
}

func okEmpty(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{"message": "success"})
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// readBody lê o JSON; corpo vazio é aceito (vira o zero do tipo).
func readBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	return readBodyLimit(w, r, dst, 32<<20)
}

// readBodyLimit lê o JSON com limite próprio (mídia em base64 passa de 32 MB).
func readBodyLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil && err.Error() != "EOF" {
		fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

// qrDataURI monta a imagem do QR em data URI (formato da Evolution Go).
func qrDataURI(code string) string {
	png, err := qrcode.Encode(code, qrcode.Medium, 256)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}
