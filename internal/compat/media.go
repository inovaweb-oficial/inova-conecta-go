// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/media"
)

// mediaBody é o corpo do /send/media (JSON) e também o que se lê do multipart.
type mediaBody struct {
	sendCommon
	URL      string `json:"url"`
	Type     string `json:"type"` // image, video, ptv, audio, document
	Caption  string `json:"caption"`
	Filename string `json:"filename"`
	FileName string `json:"fileName"`
	Mimetype string `json:"mimetype"`
	MimeType string `json:"mimeType"`
}

func (b mediaBody) name() string {
	if b.Filename != "" {
		return b.Filename
	}
	return b.FileName
}

func (b mediaBody) declaredMime() string {
	if b.Mimetype != "" {
		return b.Mimetype
	}
	return b.MimeType
}

// sendMedia aceita JSON (url com endereço http(s), data URI ou base64 puro) ou
// multipart com o arquivo no campo "file", como o braço manda.
func (h *Handler) sendMedia(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body mediaBody
	var data []byte
	var origin string
	multipart := strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
	if multipart {
		var okb bool
		body, data, okb = h.readMultipartMedia(w, r)
		if !okb {
			return
		}
	} else if !readBodyLimit(w, r, &body, h.loader.Max()*4/3+(1<<20)) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	if !multipart && body.URL == "" {
		fail(w, http.StatusBadRequest, "URL is required")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(body.Type))
	switch kind {
	case "image", "video", "ptv", "audio", "document":
	case "":
		fail(w, http.StatusBadRequest, "media type is required")
		return
	default:
		fail(w, http.StatusBadRequest, "invalid media type")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if !multipart {
		var err error
		data, origin, err = h.loader.Load(ctx, body.URL)
		if err != nil {
			h.failMedia(w, err)
			return
		}
	}
	if len(data) == 0 {
		fail(w, http.StatusBadRequest, "file is empty")
		return
	}
	declared := body.declaredMime()
	if declared == "" {
		declared = origin
	}
	msg, msgType, err := h.buildMedia(ctx, p, kind, body, declared, data)
	if err != nil {
		h.failMedia(w, err)
		return
	}
	setContext(msg, p.ctx)
	h.deliver(w, r, inst, body.sendCommon, p, msg, msgType)
}

// readMultipartMedia lê o formulário do envio de mídia por arquivo.
func (h *Handler) readMultipartMedia(w http.ResponseWriter, r *http.Request) (mediaBody, []byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, h.loader.Max()+(2<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, media.ErrTooLarge.Error())
		} else {
			fail(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
		}
		return mediaBody{}, nil, false
	}
	defer r.MultipartForm.RemoveAll()
	v := r.FormValue
	b := mediaBody{
		Type: v("type"), Caption: v("caption"),
		Filename: v("filename"), FileName: v("fileName"),
		Mimetype: v("mimetype"), MimeType: v("mimeType"),
	}
	b.Number, b.ID = v("number"), v("id")
	if d, err := strconv.ParseInt(v("delay"), 10, 32); err == nil {
		b.Delay = int32(d)
	}
	b.MentionAll, _ = strconv.ParseBool(strings.TrimSpace(v("mentionAll")))
	for _, raw := range r.MultipartForm.Value["mentionedJid"] {
		for _, j := range strings.Split(raw, ",") {
			if j = strings.TrimSpace(j); j != "" {
				b.MentionedJID = append(b.MentionedJID, j)
			}
		}
	}
	if f := v("formatJid"); f != "" {
		val, _ := strconv.ParseBool(strings.TrimSpace(f))
		b.FormatJid = &val
	}
	// O braço manda "quoted" como JSON; a Evolution lia "quoted.messageId".
	if q := v("quoted"); q != "" {
		_ = json.Unmarshal([]byte(q), &b.Quoted)
	}
	if b.Quoted.MessageID == "" {
		b.Quoted.MessageID, b.Quoted.Participant = v("quoted.messageId"), v("quoted.participant")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, http.StatusBadRequest, "file is required")
		return mediaBody{}, nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		fail(w, http.StatusInternalServerError, "cannot read file")
		return mediaBody{}, nil, false
	}
	if b.name() == "" {
		b.Filename = header.Filename
	}
	if b.declaredMime() == "" {
		b.Mimetype = header.Header.Get("Content-Type")
	}
	return b, data, true
}

// buildMedia sobe o arquivo e monta a mensagem do tipo pedido.
func (h *Handler) buildMedia(ctx context.Context, p prepared, kind string, body mediaBody, declared string, data []byte) (*waE2E.Message, string, error) {
	switch kind {
	case "image":
		img, err := media.PrepareImage(data)
		if err != nil {
			return nil, "", err
		}
		up, err := p.client.Upload(ctx, img.Data, whatsmeow.MediaImage)
		if err != nil {
			return nil, "", err
		}
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			Caption: optional(body.Caption), Mimetype: proto.String(img.Mimetype),
			URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			Width: proto.Uint32(uint32(img.Width)), Height: proto.Uint32(uint32(img.Height)),
			JPEGThumbnail: img.Thumbnail,
		}}, "ImageMessage", nil

	case "video", "ptv":
		if !media.HasFtyp(data) {
			return nil, "", errors.New("invalid file format: only video/mp4 is accepted")
		}
		var info media.VideoInfo
		if h.ffmpeg.Available() {
			if vi, err := h.ffmpeg.Video(ctx, data); err == nil {
				info = vi
			} else {
				h.log.Warn("não foi possível ler os dados do vídeo; enviando sem prévia", "erro", err)
			}
		}
		up, err := p.client.Upload(ctx, data, whatsmeow.MediaVideo)
		if err != nil {
			return nil, "", err
		}
		video := &waE2E.VideoMessage{
			Mimetype: proto.String("video/mp4"),
			URL:      proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			Seconds: positive(info.Seconds), Width: positive(info.Width), Height: positive(info.Height),
			JPEGThumbnail: info.Thumbnail,
		}
		if kind == "ptv" {
			return &waE2E.Message{PtvMessage: video}, "PtvMessage", nil
		}
		video.Caption = optional(body.Caption)
		return &waE2E.Message{VideoMessage: video}, "VideoMessage", nil

	case "audio":
		voice, err := h.voiceNote(ctx, data)
		if err != nil {
			return nil, "", err
		}
		seconds, _ := media.OpusSeconds(voice)
		var wave []byte
		if h.ffmpeg.Available() {
			wave, _ = h.ffmpeg.Waveform(ctx, voice)
		}
		up, err := p.client.Upload(ctx, voice, whatsmeow.MediaAudio)
		if err != nil {
			return nil, "", err
		}
		return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
			PTT: proto.Bool(true), Mimetype: proto.String("audio/ogg; codecs=opus"),
			URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
			Seconds: positive(seconds), Waveform: wave,
		}}, "AudioMessage", nil

	default: // document
		name := strings.TrimSpace(body.name())
		if name == "" {
			name = "arquivo"
		}
		mimeType := media.DocumentMime(declared, name, data)
		up, err := p.client.Upload(ctx, data, whatsmeow.MediaDocument)
		if err != nil {
			return nil, "", err
		}
		doc := &waE2E.DocumentMessage{
			FileName: proto.String(name), Title: proto.String(name), Mimetype: proto.String(mimeType),
			Caption: optional(body.Caption),
			URL:     proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
			FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
		}
		if body.Caption != "" {
			// Documento com legenda vai embrulhado, como o celular manda.
			return &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{DocumentMessage: doc},
			}}, "DocumentMessage", nil
		}
		return &waE2E.Message{DocumentMessage: doc}, "DocumentMessage", nil
	}
}

// voiceNote entrega o áudio em ogg/opus: converte com o ffmpeg; sem ele, só
// aceita o que já vier em ogg/opus.
func (h *Handler) voiceNote(ctx context.Context, data []byte) ([]byte, error) {
	if h.ffmpeg.Available() {
		return h.ffmpeg.VoiceNote(ctx, data)
	}
	if media.IsOggOpus(data) {
		return data, nil
	}
	return nil, errors.New("audio must be ogg/opus when ffmpeg is not available (set FFMPEG_PATH)")
}

// sendSticker: "sticker" com URL, data URI ou base64. WebP vai como veio; outro
// formato vira WebP 512x512 pelo ffmpeg (GIF vira figurinha animada).
func (h *Handler) sendSticker(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		sendCommon
		Sticker string `json:"sticker"`
	}
	if !readBodyLimit(w, r, &body, h.loader.Max()*4/3+(1<<20)) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	if strings.TrimSpace(body.Sticker) == "" {
		fail(w, http.StatusBadRequest, "sticker is required")
		return
	}
	p, okp := h.prepare(w, r, inst, body.sendCommon)
	if !okp {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	data, _, err := h.loader.Load(ctx, body.Sticker)
	if err != nil {
		h.failMedia(w, err)
		return
	}
	if !media.IsWebP(data) {
		if !h.ffmpeg.Available() {
			fail(w, http.StatusBadRequest, "sticker must be WebP when ffmpeg is not available (set FFMPEG_PATH)")
			return
		}
		animated := media.Sniff(data) == "image/gif"
		if data, err = h.ffmpeg.Sticker(ctx, data, animated); err != nil {
			h.failMedia(w, err)
			return
		}
	}
	up, err := p.client.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		h.failSend(w, err)
		return
	}
	msg := &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
		Mimetype: proto.String("image/webp"), IsAnimated: proto.Bool(media.IsAnimatedWebP(data)),
		URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey,
		FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength),
		Width: proto.Uint32(512), Height: proto.Uint32(512),
	}}
	setContext(msg, p.ctx)
	h.deliver(w, r, inst, body.sendCommon, p, msg, "StickerMessage")
}

// failMedia: erro de conteúdo/tamanho vira 400/413; o resto segue o padrão.
func (h *Handler) failMedia(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, media.ErrTooLarge):
		fail(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, media.ErrImageFormat), errors.Is(err, media.ErrNoFFmpeg):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		fail(w, http.StatusBadRequest, err.Error())
	}
}

// setContext põe citação/menções na mensagem, no campo do tipo dela.
func setContext(msg *waE2E.Message, ci *waE2E.ContextInfo) {
	if ci == nil || msg == nil {
		return
	}
	switch {
	case msg.ExtendedTextMessage != nil:
		msg.ExtendedTextMessage.ContextInfo = ci
	case msg.ImageMessage != nil:
		msg.ImageMessage.ContextInfo = ci
	case msg.VideoMessage != nil:
		msg.VideoMessage.ContextInfo = ci
	case msg.PtvMessage != nil:
		msg.PtvMessage.ContextInfo = ci
	case msg.AudioMessage != nil:
		msg.AudioMessage.ContextInfo = ci
	case msg.DocumentMessage != nil:
		msg.DocumentMessage.ContextInfo = ci
	case msg.DocumentWithCaptionMessage.GetMessage().GetDocumentMessage() != nil:
		msg.DocumentWithCaptionMessage.Message.DocumentMessage.ContextInfo = ci
	case msg.StickerMessage != nil:
		msg.StickerMessage.ContextInfo = ci
	case msg.LocationMessage != nil:
		msg.LocationMessage.ContextInfo = ci
	case msg.ContactMessage != nil:
		msg.ContactMessage.ContextInfo = ci
	case msg.PollCreationMessage != nil:
		msg.PollCreationMessage.ContextInfo = ci
	case msg.PollCreationMessageV2 != nil:
		msg.PollCreationMessageV2.ContextInfo = ci
	case msg.PollCreationMessageV3 != nil:
		msg.PollCreationMessageV3.ContextInfo = ci
	case msg.ButtonsMessage != nil:
		msg.ButtonsMessage.ContextInfo = ci
	case msg.ListMessage != nil:
		msg.ListMessage.ContextInfo = ci
	case msg.InteractiveMessage != nil:
		msg.InteractiveMessage.ContextInfo = ci
	}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return proto.String(s)
}

func positive(n int) *uint32 {
	if n <= 0 {
		return nil
	}
	return proto.Uint32(uint32(n))
}
