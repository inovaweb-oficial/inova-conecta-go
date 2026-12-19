// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/media"
)

// Mensagens interativas (botões, lista, carrossel). Formato aceito pelo
// servidor hoje (medido em 14/12/2026; a Evolution Go ainda usa o antigo):
//   - tudo vai como InteractiveMessage de fluxo nativo, sem embrulho: botão de
//     resposta = quick_reply, ação = cta_url/cta_copy/cta_call. O formato antigo
//     de botões (ButtonsMessage) o servidor recusa com erro 405. Lista: fora
//     do projeto (ver sendList);
//   - um segredo de 32 bytes em messageContextInfo (o iPhone exige);
//   - marcas extras: <biz><interactive type="native_flow" v="1"><native_flow
//     v="9" name="mixed"/></interactive></biz> (sem o v="9": erro 473). Pix
//     usa name="payment_info". Sem a marca <bot biz_bot="1"/> que a Evolution
//     põe: com ela o servidor aceita e não entrega (medido: sem recibo).

type buttonBody struct {
	Type        string `json:"type"` // reply, copy, url, call, pix
	DisplayText string `json:"displayText"`
	ID          string `json:"id"`
	CopyCode    string `json:"copyCode"`
	URL         string `json:"url"`
	PhoneNumber string `json:"phoneNumber"`
	Currency    string `json:"currency"`
	Name        string `json:"name"`
	KeyType     string `json:"keyType"`
	Key         string `json:"key"`
}

func messageSecret() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}

// interactiveNodes monta a marca <biz> do fluxo nativo. Sem <bot biz_bot="1"/>
// (a Evolution manda): com ele o servidor aceita e não entrega ao aparelho.
func interactiveNodes(flow string) []waBinary.Node {
	return []waBinary.Node{{Tag: "biz", Content: []waBinary.Node{{
		Tag:   "interactive",
		Attrs: waBinary.Attrs{"type": "native_flow", "v": "1"},
		Content: []waBinary.Node{{
			Tag: "native_flow", Attrs: nativeFlowAttrs(flow),
		}},
	}}}}
}

// nativeFlowAttrs: o servidor exige v="9" no fluxo "mixed" (sem ele: erro 473).
func nativeFlowAttrs(flow string) waBinary.Attrs {
	if flow == "mixed" {
		return waBinary.Attrs{"v": "9", "name": flow}
	}
	return waBinary.Attrs{"name": flow}
}

func paramsJSON(v any) *string {
	b, _ := json.Marshal(v)
	return proto.String(string(b))
}

// titled junta o título em negrito com o texto (o formato de botões que o
// celular mostra não tem campo de título próprio).
func titled(title, text string) string {
	title, text = strings.TrimSpace(title), strings.TrimSpace(text)
	switch {
	case title == "":
		return text
	case text == "":
		return "*" + title + "*"
	default:
		return "*" + title + "*\n\n" + text
	}
}

// validateButtons aplica as regras da Evolution Go: até 3 de resposta, sem
// misturar resposta com ação, Pix sozinho.
func validateButtons(buttons []buttonBody) (kind string, err error) {
	if len(buttons) == 0 {
		return "", errors.New("at least one button is required")
	}
	replies, pix, cta := 0, 0, 0
	for i := range buttons {
		buttons[i].Type = strings.ToLower(strings.TrimSpace(buttons[i].Type))
		if buttons[i].Type == "" {
			buttons[i].Type = "reply"
		}
		switch buttons[i].Type {
		case "reply":
			replies++
		case "pix":
			pix++
		case "copy", "url", "call":
			cta++
		default:
			return "", fmt.Errorf("invalid button type: %s", buttons[i].Type)
		}
	}
	switch {
	case replies > 3:
		return "", errors.New("at most 3 reply buttons are allowed")
	case replies > 0 && (cta > 0 || pix > 0):
		return "", errors.New("reply buttons cannot be mixed with other types")
	case pix > 0 && len(buttons) > 1:
		return "", errors.New("pix button must be sent alone")
	case replies > 0:
		return "reply", nil
	case pix > 0:
		return "pix", nil
	}
	return "cta", nil
}

func ctaButton(b buttonBody, i int) (*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton, error) {
	var name string
	var params any
	switch b.Type {
	case "copy":
		code := b.CopyCode
		if code == "" {
			code = b.ID
		}
		if code == "" {
			return nil, errors.New("copy button needs copyCode")
		}
		id := b.ID
		if id == "" {
			id = "copy_" + strconv.Itoa(i+1)
		}
		name, params = "cta_copy", map[string]string{"display_text": b.DisplayText, "id": id, "copy_code": code}
	case "url":
		if b.URL == "" {
			return nil, errors.New("url button needs url")
		}
		name, params = "cta_url", map[string]string{"display_text": b.DisplayText, "url": b.URL, "merchant_url": b.URL}
	case "call":
		if b.PhoneNumber == "" {
			return nil, errors.New("call button needs phoneNumber")
		}
		name, params = "cta_call", map[string]string{"display_text": b.DisplayText, "phone_number": b.PhoneNumber}
	case "pix":
		if b.Key == "" {
			return nil, errors.New("pix button needs key")
		}
		currency := b.Currency
		if currency == "" {
			currency = "BRL"
		}
		zero := map[string]int{"value": 0, "offset": 100}
		name, params = "payment_info", map[string]any{
			"currency": currency, "total_amount": zero, "reference_id": randomRef(), "type": "physical-goods",
			"order": map[string]any{
				"status": "pending", "subtotal": zero, "order_type": "ORDER",
				"items": []map[string]any{{"name": "", "amount": zero, "quantity": 0, "sale_amount": zero}},
			},
			"payment_settings": []map[string]any{{
				"type": "pix_static_code",
				"pix_static_code": map[string]string{
					"merchant_name": b.Name, "key": b.Key, "key_type": pixKeyType(b.KeyType),
				},
			}},
			"share_payment_status": false,
		}
	}
	return &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{Name: proto.String(name), ButtonParamsJSON: paramsJSON(params)}, nil
}

func pixKeyType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "phone", "telefone":
		return "PHONE"
	case "email", "e-mail":
		return "EMAIL"
	case "cpf":
		return "CPF"
	case "cnpj":
		return "CNPJ"
	default:
		return "EVP" // chave aleatória
	}
}

func randomRef() string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 11)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func (h *Handler) sendButton(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Title       string       `json:"title"`
		Description string       `json:"description"`
		Footer      string       `json:"footer"`
		Buttons     []buttonBody `json:"buttons"`
		ImageURL    string       `json:"imageUrl"`
		VideoURL    string       `json:"videoUrl"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	kind, err := validateButtons(body.Buttons)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	text := titled(body.Title, body.Description)
	if text == "" {
		fail(w, http.StatusBadRequest, "title or description is required")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	if kind == "pix" {
		btn, err := ctaButton(body.Buttons[0], 0)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		im := &waE2E.InteractiveMessage{
			InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				Buttons:           []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{btn},
				MessageParamsJSON: paramsJSON(map[string]any{"native_flow_name": "order_details", "version": 1}),
				MessageVersion:    proto.Int32(1),
			}},
		}
		if body.Title != "" {
			im.Body = &waE2E.InteractiveMessage_Body{Text: proto.String(body.Title)}
		}
		h.sendInteractive(w, r, inst, body.sendCommon, p, im, "payment_info")
		return
	}

	// Resposta e ação vão no formato de fluxo nativo (quick_reply, cta_*): o
	// formato antigo de botões (ButtonsMessage) o servidor recusa (erro 405).
	var buttons []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton
	for i, b := range body.Buttons {
		var btn *waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton
		if b.Type == "reply" {
			id := firstNonEmpty(b.ID, strconv.Itoa(i+1))
			btn = &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
				Name: proto.String("quick_reply"), ButtonParamsJSON: paramsJSON(map[string]string{"display_text": b.DisplayText, "id": id}),
			}
		} else if btn, err = ctaButton(b, i); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		buttons = append(buttons, btn)
	}
	im := &waE2E.InteractiveMessage{
		Body: &waE2E.InteractiveMessage_Body{Text: proto.String(text)},
		InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
			Buttons: buttons, MessageVersion: proto.Int32(1),
		}},
	}
	if body.Footer != "" {
		im.Footer = &waE2E.InteractiveMessage_Footer{Text: proto.String(body.Footer)}
	}
	if body.ImageURL != "" || body.VideoURL != "" {
		header := &waE2E.InteractiveMessage_Header{HasMediaAttachment: proto.Bool(true)}
		if body.ImageURL != "" {
			img, err := h.cardImage(ctx, p.client, body.ImageURL)
			if err != nil {
				h.failMedia(w, err)
				return
			}
			header.Media = &waE2E.InteractiveMessage_Header_ImageMessage{ImageMessage: img}
		} else {
			vid, err := h.cardVideo(ctx, p.client, body.VideoURL)
			if err != nil {
				h.failMedia(w, err)
				return
			}
			header.Media = &waE2E.InteractiveMessage_Header_VideoMessage{VideoMessage: vid}
		}
		im.Header = header
	}
	h.sendInteractive(w, r, inst, body.sendCommon, p, im, "mixed")
}

// sendInteractive envia um InteractiveMessage com a marca de fluxo nativo.
func (h *Handler) sendInteractive(w http.ResponseWriter, r *http.Request, inst instances.Instance, c sendCommon, p prepared, im *waE2E.InteractiveMessage, flow string) {
	inner := &waE2E.Message{InteractiveMessage: im}
	setContext(inner, p.ctx)
	if im.ContextInfo == nil {
		im.ContextInfo = &waE2E.ContextInfo{}
	}
	inner.MessageContextInfo = &waE2E.MessageContextInfo{MessageSecret: messageSecret()}
	h.deliverWithNodes(w, r, inst, c, p, inner, "InteractiveMessage", interactiveNodes(flow))
}

func (h *Handler) cardImage(ctx context.Context, client *whatsmeow.Client, src string) (*waE2E.ImageMessage, error) {
	data, _, err := h.loader.Load(ctx, src)
	if err != nil {
		return nil, err
	}
	img, err := media.PrepareImage(data)
	if err != nil {
		return nil, err
	}
	up, err := client.Upload(ctx, img.Data, whatsmeow.MediaImage)
	if err != nil {
		return nil, err
	}
	return &waE2E.ImageMessage{
		Mimetype: proto.String(img.Mimetype),
		URL:      proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
		Width: proto.Uint32(uint32(img.Width)), Height: proto.Uint32(uint32(img.Height)), JPEGThumbnail: img.Thumbnail,
	}, nil
}

func (h *Handler) cardVideo(ctx context.Context, client *whatsmeow.Client, src string) (*waE2E.VideoMessage, error) {
	data, _, err := h.loader.Load(ctx, src)
	if err != nil {
		return nil, err
	}
	if !media.HasFtyp(data) {
		return nil, errors.New("invalid file format: only video/mp4 is accepted")
	}
	var info media.VideoInfo
	if h.ffmpeg.Available() {
		info, _ = h.ffmpeg.Video(ctx, data)
	}
	up, err := client.Upload(ctx, data, whatsmeow.MediaVideo)
	if err != nil {
		return nil, err
	}
	return &waE2E.VideoMessage{
		Mimetype: proto.String("video/mp4"),
		URL:      proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
		Seconds: positive(info.Seconds), Width: positive(info.Width), Height: positive(info.Height), JPEGThumbnail: info.Thumbnail,
	}, nil
}

// sendList: lista fora do projeto (decisão de 14/12/2026). Nenhum formato
// aparece no iPhone: a lista nova (fluxo nativo single_select) é entregue mas o
// iPhone não mostra; a antiga (ListMessage) o servidor recusa (erro 405) ou, com
// a marca product_list, aceita e também não aparece. A rota responde um erro
// claro porque o braço ainda a chama.
func (h *Handler) sendList(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	fail(w, http.StatusNotImplemented, "list messages are not supported: they do not show on iPhone; use buttons (up to 3) or a numbered text menu")
}

type carouselButton struct {
	Type        string `json:"type"` // REPLY, URL, CALL, COPY
	DisplayText string `json:"displayText"`
	ID          string `json:"id"` // resposta; endereço (URL); telefone (CALL)
	CopyCode    string `json:"copyCode"`
}

func (h *Handler) sendCarousel(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Body   string `json:"body"`
		Footer string `json:"footer"`
		Cards  []struct {
			Header struct {
				Title    string `json:"title"`
				Subtitle string `json:"subtitle"`
				ImageURL string `json:"imageUrl"`
				VideoURL string `json:"videoUrl"`
			} `json:"header"`
			Body struct {
				Text string `json:"text"`
			} `json:"body"`
			Footer  string           `json:"footer"`
			Buttons []carouselButton `json:"buttons"`
		} `json:"cards"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	if len(body.Cards) == 0 || len(body.Cards) > 10 {
		fail(w, http.StatusBadRequest, "carousel needs between 1 and 10 cards")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()

	cards := make([]*waE2E.InteractiveMessage, 0, len(body.Cards))
	for i, c := range body.Cards {
		card := &waE2E.InteractiveMessage{
			Body: &waE2E.InteractiveMessage_Body{Text: proto.String(c.Body.Text)},
			Header: &waE2E.InteractiveMessage_Header{
				Title: proto.String(c.Header.Title), Subtitle: proto.String(c.Header.Subtitle),
				HasMediaAttachment: proto.Bool(false),
			},
		}
		switch {
		case c.Header.ImageURL != "":
			img, err := h.cardImage(ctx, p.client, c.Header.ImageURL)
			if err != nil {
				fail(w, http.StatusBadRequest, fmt.Sprintf("card %d: %v", i+1, err))
				return
			}
			card.Header.HasMediaAttachment = proto.Bool(true)
			card.Header.Media = &waE2E.InteractiveMessage_Header_ImageMessage{ImageMessage: img}
		case c.Header.VideoURL != "":
			vid, err := h.cardVideo(ctx, p.client, c.Header.VideoURL)
			if err != nil {
				fail(w, http.StatusBadRequest, fmt.Sprintf("card %d: %v", i+1, err))
				return
			}
			card.Header.HasMediaAttachment = proto.Bool(true)
			card.Header.Media = &waE2E.InteractiveMessage_Header_VideoMessage{VideoMessage: vid}
		}
		if c.Footer != "" {
			card.Footer = &waE2E.InteractiveMessage_Footer{Text: proto.String(c.Footer)}
		}
		if len(c.Buttons) > 0 {
			var buttons []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton
			for j, b := range c.Buttons {
				btn, err := carouselNativeButton(b, i, j)
				if err != nil {
					fail(w, http.StatusBadRequest, fmt.Sprintf("card %d: %v", i+1, err))
					return
				}
				buttons = append(buttons, btn)
			}
			// Nos cards vai sem messageParamsJSON/version (o iPhone recusa com eles).
			card.InteractiveMessage = &waE2E.InteractiveMessage_NativeFlowMessage_{
				NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{Buttons: buttons},
			}
		}
		cards = append(cards, card)
	}
	im := &waE2E.InteractiveMessage{
		InteractiveMessage: &waE2E.InteractiveMessage_CarouselMessage_{CarouselMessage: &waE2E.InteractiveMessage_CarouselMessage{
			Cards: cards, MessageVersion: proto.Int32(1),
		}},
	}
	if body.Body != "" {
		im.Body = &waE2E.InteractiveMessage_Body{Text: proto.String(body.Body)}
	}
	if body.Footer != "" {
		im.Footer = &waE2E.InteractiveMessage_Footer{Text: proto.String(body.Footer)}
	}
	// O iPhone só mostra o carrossel com contextInfo, mesmo vazio.
	im.ContextInfo = p.ctx
	if im.ContextInfo == nil {
		im.ContextInfo = &waE2E.ContextInfo{}
	}
	msg := &waE2E.Message{
		InteractiveMessage: im,
		MessageContextInfo: &waE2E.MessageContextInfo{DeviceListMetadata: &waE2E.DeviceListMetadata{}},
	}
	h.deliverWithNodes(w, r, inst, body.sendCommon, p, msg, "InteractiveMessage", interactiveNodes("mixed"))
}

func carouselNativeButton(b carouselButton, card, idx int) (*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton, error) {
	t := strings.ToUpper(strings.TrimSpace(b.Type))
	switch t {
	case "URL":
		return ctaButton(buttonBody{Type: "url", DisplayText: b.DisplayText, URL: b.ID}, idx)
	case "CALL":
		return ctaButton(buttonBody{Type: "call", DisplayText: b.DisplayText, PhoneNumber: b.ID}, idx)
	case "COPY":
		return ctaButton(buttonBody{Type: "copy", DisplayText: b.DisplayText, CopyCode: b.CopyCode, ID: b.ID}, idx)
	case "", "REPLY":
		id := b.ID
		if id == "" {
			id = fmt.Sprintf("card%d_%d", card+1, idx+1)
		}
		return &waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
			Name: proto.String("quick_reply"), ButtonParamsJSON: paramsJSON(map[string]string{"display_text": b.DisplayText, "id": id}),
		}, nil
	case "PIX":
		return nil, errors.New("pix is not supported in carousel cards")
	}
	return nil, fmt.Errorf("invalid button type: %s", b.Type)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
