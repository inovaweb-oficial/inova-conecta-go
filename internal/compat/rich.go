// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/media"
)

func (h *Handler) sendLocation(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Name      string  `json:"name"`
		Address   string  `json:"address"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	if math.Abs(body.Latitude) > 90 || math.Abs(body.Longitude) > 180 || (body.Latitude == 0 && body.Longitude == 0) {
		fail(w, http.StatusBadRequest, "invalid latitude/longitude")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	msg := &waE2E.Message{LocationMessage: &waE2E.LocationMessage{
		DegreesLatitude: proto.Float64(body.Latitude), DegreesLongitude: proto.Float64(body.Longitude),
		Name: optional(body.Name), Address: optional(body.Address),
	}}
	setContext(msg, p.ctx)
	h.deliver(w, r, inst, body.sendCommon, p, msg, "LocationMessage")
}

func (h *Handler) sendContact(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Vcard struct {
			FullName     string `json:"fullName"`
			Organization string `json:"organization"`
			Phone        string `json:"phone"`
		} `json:"vcard"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	name := strings.TrimSpace(body.Vcard.FullName)
	phone := onlyDigits(body.Vcard.Phone)
	if name == "" && phone == "" {
		fail(w, http.StatusBadRequest, "vcard.fullName or vcard.phone is required")
		return
	}
	if name == "" {
		name = "+" + phone
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	msg := &waE2E.Message{ContactMessage: &waE2E.ContactMessage{
		DisplayName: proto.String(name),
		Vcard:       proto.String(buildVCard(name, body.Vcard.Organization, phone)),
	}}
	setContext(msg, p.ctx)
	h.deliver(w, r, inst, body.sendCommon, p, msg, "ContactMessage")
}

// buildVCard monta o cartão no formato que o celular reconhece (waid = número
// com conta, mostra o botão "Conversar").
func buildVCard(name, org, phone string) string {
	esc := func(s string) string {
		return strings.NewReplacer(`\`, `\\`, ",", `\,`, ";", `\;`, "\n", `\n`, "\r", "").Replace(strings.TrimSpace(s))
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\nVERSION:3.0\n")
	b.WriteString("N:;" + esc(name) + ";;;\n")
	b.WriteString("FN:" + esc(name) + "\n")
	if strings.TrimSpace(org) != "" {
		b.WriteString("ORG:" + esc(org) + "\n")
	}
	if phone != "" {
		b.WriteString("TEL;type=CELL;type=VOICE;waid=" + phone + ":+" + phone + "\n")
	}
	b.WriteString("END:VCARD")
	return b.String()
}

func (h *Handler) sendPoll(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Question  string   `json:"question"`
		Options   []string `json:"options"`
		MaxAnswer int      `json:"maxAnswer"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	question := strings.TrimSpace(body.Question)
	options := []string{}
	seen := map[string]bool{}
	for _, o := range body.Options {
		o = strings.TrimSpace(o)
		if o != "" && !seen[o] {
			seen[o] = true
			options = append(options, o)
		}
	}
	if question == "" {
		fail(w, http.StatusBadRequest, "question is required")
		return
	}
	if len(options) < 2 || len(options) > 12 {
		fail(w, http.StatusBadRequest, "poll needs between 2 and 12 different options")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	// maxAnswer: 1 = uma resposta; 0 (ou maior que as opções) = várias.
	msg := p.client.BuildPollCreation(question, options, body.MaxAnswer)
	setContext(msg, p.ctx)
	h.deliver(w, r, inst, body.sendCommon, p, msg, "PollCreationMessage")
}

// sendLink manda texto com prévia do link. Título, descrição e imagem vêm do
// corpo; o que faltar é lido da página. Se a página falhar, sai sem prévia.
func (h *Handler) sendLink(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Text        string `json:"text"`
		URL         string `json:"url"`
		Title       string `json:"title"`
		Description string `json:"description"`
		ImgURL      string `json:"imgUrl"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	text := strings.TrimSpace(body.Text)
	link := strings.TrimSpace(body.URL)
	if link == "" {
		link = media.FindURL(text)
	} else if !strings.Contains(text, link) {
		// O endereço precisa estar no texto para o celular abrir.
		text = strings.TrimSpace(text + "\n" + link)
	}
	if text == "" {
		fail(w, http.StatusBadRequest, "text is required")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	ext := &waE2E.ExtendedTextMessage{Text: proto.String(text)}
	if link != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		preview := h.linkPreview(ctx, link, body.Title, body.Description, body.ImgURL)
		cancel()
		ext.MatchedText = proto.String(link)
		ext.Title = optional(preview.Title)
		ext.Description = optional(preview.Description)
		ext.JPEGThumbnail = preview.thumb
	}
	msg := &waE2E.Message{ExtendedTextMessage: ext}
	setContext(msg, p.ctx)
	h.deliver(w, r, inst, body.sendCommon, p, msg, "ExtendedTextMessage")
}

type preparedPreview struct {
	media.LinkPreview
	thumb []byte
}

func (h *Handler) linkPreview(ctx context.Context, link, title, desc, img string) preparedPreview {
	out := preparedPreview{LinkPreview: media.LinkPreview{Title: title, Description: desc, Image: img}}
	if title == "" || desc == "" || img == "" {
		page, err := h.loader.FetchPreview(ctx, link)
		if err != nil {
			h.log.Info("prévia do link indisponível; enviando sem ela", "erro", err)
		} else {
			if out.Title == "" {
				out.Title = page.Title
			}
			if out.Description == "" {
				out.Description = page.Description
			}
			if out.Image == "" {
				out.Image = page.Image
			}
		}
	}
	if out.Image != "" {
		if data, _, err := h.loader.Load(ctx, out.Image); err == nil {
			if pic, err := media.DecodeImage(data); err == nil {
				out.thumb = media.Thumbnail(pic, 300)
			}
		}
	}
	return out
}
