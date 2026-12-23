// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
)

// storyTextMax é o limite de letras de um story de texto no celular.
const storyTextMax = 700

// storyFonts são as fontes que o celular oferece no story de texto.
var storyFonts = map[string]waE2E.ExtendedTextMessage_FontType{
	"":           waE2E.ExtendedTextMessage_SYSTEM,
	"system":     waE2E.ExtendedTextMessage_SYSTEM,
	"script":     waE2E.ExtendedTextMessage_FB_SCRIPT,
	"bold":       waE2E.ExtendedTextMessage_SYSTEM_BOLD,
	"breeze":     waE2E.ExtendedTextMessage_MORNINGBREEZE_REGULAR,
	"calistoga":  waE2E.ExtendedTextMessage_CALISTOGA_REGULAR,
	"exo":        waE2E.ExtendedTextMessage_EXO2_EXTRABOLD,
	"typewriter": waE2E.ExtendedTextMessage_COURIERPRIME_BOLD,
}

type storyBody struct {
	mediaBody
	Text            string `json:"text"`
	BackgroundColor string `json:"backgroundColor"` // #RRGGBB (texto e áudio)
	TextColor       string `json:"textColor"`       // #RRGGBB (só texto)
	Font            string `json:"font"`
}

// storyResponse é a resposta de envio com o total de contatos do story.
type storyResponse struct {
	sentResponse
	Recipients int `json:"recipients"`
}

// parseColor converte "#RRGGBB" no número ARGB (sem transparência) do WhatsApp.
func parseColor(s, fallback string) (uint32, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		s = fallback
	}
	hex := strings.TrimPrefix(s, "#")
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 6 {
		return 0, fmt.Errorf("invalid color: %s (use #RRGGBB)", s)
	}
	return 0xFF000000 | uint32(n), nil
}

// storyText monta o story de texto com cor de fundo, cor da letra e fonte.
func storyText(b storyBody) (*waE2E.Message, error) {
	text := strings.TrimSpace(b.Text)
	if text == "" {
		return nil, fmt.Errorf("text is required")
	}
	if utf8.RuneCountInString(text) > storyTextMax {
		return nil, fmt.Errorf("text is too long: the limit of a story is %d characters", storyTextMax)
	}
	background, err := parseColor(b.BackgroundColor, "#075E54")
	if err != nil {
		return nil, err
	}
	color, err := parseColor(b.TextColor, "#FFFFFF")
	if err != nil {
		return nil, err
	}
	font, found := storyFonts[strings.ToLower(strings.TrimSpace(b.Font))]
	if !found {
		return nil, fmt.Errorf("invalid font: %s", b.Font)
	}
	return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String(text), BackgroundArgb: proto.Uint32(background),
		TextArgb: proto.Uint32(color), Font: font.Enum(),
	}}, nil
}

// sendStory posta no Status (stories) da conta: texto, foto, vídeo ou áudio,
// em JSON ou multipart (campo "file"). Quem recebe são os contatos salvos na
// agenda do celular, conforme a privacidade do Status escolhida nele. Para
// apagar: /message/delete com chat "status@broadcast".
func (h *Handler) sendStory(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body storyBody
	var data []byte
	multipart := strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
	if multipart {
		var okb bool
		if body.mediaBody, data, okb = h.readMultipartMedia(w, r); !okb {
			return
		}
		body.BackgroundColor = r.FormValue("backgroundColor")
	} else if !readBodyLimit(w, r, &body, h.loader.Max()*4/3+(1<<20)) {
		return
	}

	// Confere o pedido antes de falar com o WhatsApp ou baixar o arquivo.
	kind := strings.ToLower(strings.TrimSpace(body.Type))
	var msg *waE2E.Message
	var background uint32
	var err error
	switch kind {
	case "text":
		msg, err = storyText(body)
	case "audio":
		background, err = parseColor(body.BackgroundColor, "#075E54")
	case "image", "video":
	default:
		err = fmt.Errorf("type must be text, image, video or audio")
	}
	if err == nil && kind != "text" && !multipart && strings.TrimSpace(body.URL) == "" {
		err = fmt.Errorf("url is required")
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	msgType := "ExtendedTextMessage"
	if kind != "text" {
		origin := ""
		if !multipart {
			if data, origin, err = h.loader.Load(ctx, body.URL); err != nil {
				h.failMedia(w, err)
				return
			}
		}
		if len(data) == 0 {
			fail(w, http.StatusBadRequest, "file is empty")
			return
		}
		p := prepared{instanceID: inst.ID, client: client, to: types.StatusBroadcastJID}
		if msg, msgType, err = h.buildMedia(ctx, p, kind, body.mediaBody, origin, data); err != nil {
			h.failMedia(w, err)
			return
		}
		if msg.AudioMessage != nil {
			msg.AudioMessage.BackgroundArgb = proto.Uint32(background)
		}
	}

	recipients, err := client.DangerousInternals().GetStatusBroadcastRecipients(ctx)
	if err != nil {
		h.failSend(w, err)
		return
	}
	var extra whatsmeow.SendRequestExtra
	if id := strings.TrimSpace(body.ID); id != "" {
		extra.ID = types.MessageID(id)
	}
	resp, err := h.sessions.SendMessage(ctx, inst.ID, types.StatusBroadcastJID, msg, extra)
	if err != nil {
		h.failSend(w, err)
		return
	}
	info := types.MessageInfo{
		MessageSource: types.MessageSource{Chat: types.StatusBroadcastJID, IsFromMe: true},
		ID:            resp.ID, Timestamp: resp.Timestamp, Type: msgType,
	}
	if client.Store.ID != nil {
		info.Sender = client.Store.ID.ToNonAD()
	}
	ok(w, storyResponse{sentResponse: sentResponse{Info: info, Message: msg}, Recipients: len(recipients)})
}
