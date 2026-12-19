// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
)

// quotedBody é a mensagem citada. Só o ID e o autor fazem a ligação, mas o
// WhatsApp só mostra a prévia (e abre a original ao tocar) se a citação levar
// o conteúdo: "text" (texto simples) ou "message" (a mensagem completa, no
// formato dos eventos). "fromMe" diz que a citada foi enviada pela própria
// conta (o autor vira o número da conexão).
type quotedBody struct {
	MessageID   string          `json:"messageId"`
	Participant string          `json:"participant"`
	FromMe      bool            `json:"fromMe,omitempty"`
	Text        string          `json:"text,omitempty"`
	Message     json.RawMessage `json:"message,omitempty"`
}

// sendCommon são os campos comuns a todos os envios (formato da Evolution Go).
type sendCommon struct {
	Number          string     `json:"number"`
	ID              string     `json:"id"`    // ID próprio da mensagem (opcional)
	Delay           int32      `json:"delay"` // ms "digitando" antes de enviar
	MentionedJID    []string   `json:"mentionedJid"`
	MentionAll      bool       `json:"mentionAll"`
	FormatJid       *bool      `json:"formatJid,omitempty"`
	Quoted          quotedBody `json:"quoted"`
	ForwardingScore *uint32    `json:"forwardingScore,omitempty"`
}

// sentResponse é o que a Evolution Go devolve num envio: Info.ID é o ID que o
// braço grava como "wid" da mensagem.
type sentResponse struct {
	Info               types.MessageInfo  `json:"Info"`
	Message            *waE2E.Message     `json:"Message"`
	MessageContextInfo *waE2E.ContextInfo `json:"MessageContextInfo,omitempty"`
}

// prepared é um envio pronto: cliente, destino e contexto (citação, menções...).
type prepared struct {
	instanceID string
	client     *whatsmeow.Client
	to         types.JID
	ctx        *waE2E.ContextInfo // nil quando não há citação, menção nem encaminhamento
}

// prepare resolve o destinatário e monta o contexto. Escreve o erro e devolve
// false se não der.
func (h *Handler) prepare(w http.ResponseWriter, r *http.Request, inst instances.Instance, c sendCommon) (prepared, bool) {
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return prepared{}, false
	}
	to, err := h.resolveRecipient(r.Context(), client, inst.ID, c.Number, c.FormatJid)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return prepared{}, false
	}
	ci := h.contextInfo(r.Context(), client, to, c)
	// Conversa com mensagens temporárias: sai com o mesmo tempo (senão quem
	// recebe vê "esta mensagem não vai desaparecer").
	if exp := h.sessions.Ephemeral(r.Context(), inst.ID, to); exp > 0 {
		if ci == nil {
			ci = &waE2E.ContextInfo{}
		}
		ci.Expiration = proto.Uint32(exp)
	}
	return prepared{instanceID: inst.ID, client: client, to: to, ctx: ci}, true
}

func (h *Handler) contextInfo(ctx context.Context, client *whatsmeow.Client, to types.JID, c sendCommon) *waE2E.ContextInfo {
	ci := &waE2E.ContextInfo{}
	used := false
	if c.Quoted.MessageID != "" {
		ci.StanzaID = proto.String(c.Quoted.MessageID)
		ci.Participant = proto.String(quotedAuthor(client, to, c.Quoted))
		ci.QuotedMessage = quotedContent(c.Quoted)
		used = true
	}
	mentions := []string{}
	for _, m := range c.MentionedJID {
		if jid, err := parseLoose(m, false); err == nil {
			mentions = append(mentions, jid.String())
		}
	}
	if c.MentionAll && to.Server == types.GroupServer {
		gctx, cancel := context.WithTimeout(ctx, 30*time.Second) // ver Session.groupInfo
		info, err := client.GetGroupInfo(gctx, to)
		cancel()
		if err == nil {
			for _, p := range info.Participants {
				mentions = append(mentions, p.JID.String())
			}
		} else {
			h.log.Warn("não foi possível ler os participantes para mencionar todos", "erro", err)
		}
	}
	if len(mentions) > 0 {
		ci.MentionedJID = mentions
		used = true
	}
	if c.ForwardingScore != nil && *c.ForwardingScore > 0 {
		ci.ForwardingScore = proto.Uint32(*c.ForwardingScore)
		ci.IsForwarded = proto.Bool(true)
		used = true
	}
	if !used {
		return nil
	}
	return ci
}

// deliver aplica o "digitando" (delay), envia e responde no formato da Evolution Go.
func (h *Handler) deliver(w http.ResponseWriter, r *http.Request, inst instances.Instance, c sendCommon, p prepared, msg *waE2E.Message, msgType string) {
	h.deliverWithNodes(w, r, inst, c, p, msg, msgType, nil)
}

// deliverWithNodes envia com nós extras na mensagem (marcas biz/bot das
// mensagens interativas).
func (h *Handler) deliverWithNodes(w http.ResponseWriter, r *http.Request, inst instances.Instance, c sendCommon, p prepared, msg *waE2E.Message, msgType string, nodes []waBinary.Node) {
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	if c.Delay > 0 {
		h.typing(ctx, p, time.Duration(c.Delay)*time.Millisecond)
	}
	var extra whatsmeow.SendRequestExtra
	if id := strings.TrimSpace(c.ID); id != "" {
		extra.ID = types.MessageID(id)
	}
	if len(nodes) > 0 {
		extra.AdditionalNodes = &nodes
	}
	resp, err := h.sessions.SendMessage(ctx, inst.ID, p.to, msg, extra)
	if err != nil {
		h.failSend(w, err)
		return
	}
	info := types.MessageInfo{
		MessageSource: types.MessageSource{Chat: p.to, IsFromMe: true, IsGroup: p.to.Server == types.GroupServer},
		ID:            resp.ID,
		Timestamp:     resp.Timestamp,
		ServerID:      resp.ServerID,
		Type:          msgType,
	}
	if p.client.Store.ID != nil {
		info.Sender = p.client.Store.ID.ToNonAD()
	}
	ok(w, sentResponse{Info: info, Message: msg, MessageContextInfo: p.ctx})
}

// typing mostra "digitando..." pelo tempo pedido (no máximo 30 s).
func (h *Handler) typing(ctx context.Context, p prepared, d time.Duration) {
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	h.sessions.Activity(ctx, p.instanceID)
	_ = p.client.SendChatPresence(ctx, p.to, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
	_ = p.client.SendChatPresence(ctx, p.to, types.ChatPresencePaused, types.ChatPresenceMediaText)
}

func (h *Handler) sendText(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Text string `json:"text"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "number is required")
		return
	}
	if body.Text == "" {
		fail(w, http.StatusBadRequest, "text is required")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	msg := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(body.Text), ContextInfo: p.ctx}}
	h.deliver(w, r, inst, body.sendCommon, p, msg, "ExtendedTextMessage")
}

// quotedAuthor é o autor da mensagem citada: o informado; senão, a própria
// conta (fromMe) ou, em conversa individual, o contato.
func quotedAuthor(client *whatsmeow.Client, to types.JID, q quotedBody) string {
	if p := strings.TrimSpace(q.Participant); p != "" {
		return p
	}
	if q.FromMe {
		if client.Store.ID != nil {
			return client.Store.ID.ToNonAD().String()
		}
		return ""
	}
	if to.Server == types.DefaultUserServer || to.Server == types.HiddenUserServer {
		return to.ToNonAD().String()
	}
	return ""
}

// quotedContent é o conteúdo da citação: a mensagem completa, o texto, ou
// vazio (a ligação funciona, mas sem prévia).
func quotedContent(q quotedBody) *waE2E.Message {
	if len(q.Message) > 0 && string(q.Message) != "null" {
		var msg waE2E.Message
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(q.Message, &msg); err == nil && proto.Size(&msg) > 0 {
			return &msg
		}
	}
	text := q.Text
	if len([]rune(text)) > 1000 {
		text = string([]rune(text)[:1000])
	}
	return &waE2E.Message{Conversation: proto.String(text)}
}
