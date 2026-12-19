// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
)

func (h *Handler) react(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Number      string `json:"number"`
		Reaction    string `json:"reaction"`
		ID          string `json:"id"`
		FromMe      bool   `json:"fromMe"`
		Participant string `json:"participant"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" || body.ID == "" {
		fail(w, http.StatusBadRequest, "number and id are required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	chat, err := parseLoose(body.Number, false)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	// Autor da mensagem reagida: a própria conta, o participante (grupo) ou o contato.
	sender := chat
	switch {
	case body.FromMe && client.Store.ID != nil:
		sender = client.Store.ID.ToNonAD()
	case strings.TrimSpace(body.Participant) != "":
		if p, err := parseLoose(body.Participant, false); err == nil {
			sender = p
		}
	}
	msg := client.BuildReaction(chat, sender, body.ID, body.Reaction)
	h.deliver(w, r, inst, sendCommon{}, prepared{client: client, to: chat}, msg, "ReactionMessage")
}

func (h *Handler) presence(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Number    string `json:"number"`
		State     string `json:"state"`
		IsAudio   bool   `json:"isAudio"`
		Delay     int    `json:"delay"`
		FormatJid *bool  `json:"formatJid,omitempty"`
	}
	if !readBody(w, r, &body) {
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	to, err := parseLoose(body.Number, body.FormatJid != nil && *body.FormatJid)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	state := types.ChatPresence(strings.ToLower(strings.TrimSpace(body.State)))
	media := types.ChatPresenceMediaText
	if state == "recording" {
		state, media = types.ChatPresenceComposing, types.ChatPresenceMediaAudio
	}
	if body.IsAudio {
		media = types.ChatPresenceMediaAudio
	}
	if state != types.ChatPresenceComposing && state != types.ChatPresencePaused {
		fail(w, http.StatusBadRequest, "invalid state: use composing, recording or paused")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	// O servidor só repassa "digitando" de quem está online. Fica online só o
	// tempo do "digitando" (com "sempre online" desligado volta a offline
	// logo depois; senão o celular do dono fica sem notificações).
	h.sessions.Activity(ctx, inst.ID)
	if err := client.SendChatPresence(ctx, to, state, media); err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, map[string]any{"timestamp": time.Now().Format(time.RFC3339)})
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		ID     []string `json:"id"`
		Number string   `json:"number"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if len(body.ID) == 0 || body.Number == "" {
		fail(w, http.StatusBadRequest, "id and number are required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	chat, err := parseLoose(body.Number, false)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ids := make([]types.MessageID, 0, len(body.ID))
	for _, id := range body.ID {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := client.MarkRead(ctx, ids, time.Now(), chat, types.EmptyJID); err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, map[string]any{"timestamp": time.Now().Format(time.RFC3339)})
}

func (h *Handler) deleteMessage(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Chat      string `json:"chat"`
		MessageID string `json:"messageId"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Chat == "" || body.MessageID == "" {
		fail(w, http.StatusBadRequest, "chat and messageId are required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	chat, err := parseLoose(body.Chat, false)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid phone number")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	resp, err := h.sessions.SendMessage(ctx, inst.ID, chat, client.BuildRevoke(chat, types.EmptyJID, body.MessageID))
	if err != nil {
		h.failSend(w, err)
		return
	}
	ok(w, map[string]any{"messageId": body.MessageID, "timestamp": resp.Timestamp.Format(time.RFC3339)})
}

func (h *Handler) editMessage(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Chat      string `json:"chat"`
		Message   string `json:"message"`
		MessageID string `json:"messageId"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Chat == "" || body.MessageID == "" || body.Message == "" {
		fail(w, http.StatusBadRequest, "chat, message and messageId are required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	chat, err := parseLoose(body.Chat, false)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid phone number")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	// Mesmo tipo do envio de texto (ExtendedTextMessage): com outro tipo o
	// WhatsApp ignora a edição sem avisar.
	edit := client.BuildEdit(chat, body.MessageID, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(body.Message)}})
	resp, err := h.sessions.SendMessage(ctx, inst.ID, chat, edit)
	if err != nil {
		h.failSend(w, err)
		return
	}
	ok(w, map[string]any{"messageId": body.MessageID, "timestamp": resp.Timestamp.Format(time.RFC3339)})
}

func (h *Handler) messageStatus(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		ID string `json:"id"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.ID == "" {
		fail(w, http.StatusBadRequest, "id is required")
		return
	}
	st, err := h.repo.GetStatus(r.Context(), inst.ID, body.ID)
	if errors.Is(err, instances.ErrNotFound) {
		fail(w, http.StatusInternalServerError, "record not found")
		return
	}
	if err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, map[string]any{"result": st, "timestamp": st.Timestamp})
}
