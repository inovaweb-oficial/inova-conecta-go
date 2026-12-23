// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/netguard"
)

// checkedUser é um item do /user/check (formato da Evolution Go).
type checkedUser struct {
	Query        string  `json:"Query"`
	IsInWhatsapp bool    `json:"IsInWhatsapp"`
	JID          string  `json:"JID"`
	RemoteJID    string  `json:"RemoteJID"`
	LID          *string `json:"LID"`
	VerifiedName string  `json:"VerifiedName"`
	// PhoneNumber não existe na Evolution: é o número (JID de telefone) quando o
	// servidor responde só com o LID. O backend já lê esse campo.
	PhoneNumber string `json:"PhoneNumber,omitempty"`
}

func (h *Handler) checkUser(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Number    []string `json:"number"`
		FormatJid *bool    `json:"formatJid,omitempty"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if len(body.Number) == 0 {
		fail(w, http.StatusBadRequest, "number is required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	// Padrão do /user/check: sem formatar. Com formatJid=true e não achou,
	// tenta de novo sem formatar e fica com o que achou.
	format := body.FormatJid != nil && *body.FormatJid
	users, err := h.check(r.Context(), client, body.Number, format)
	if err != nil {
		h.failErr(w, err)
		return
	}
	if format {
		retry, err := h.check(r.Context(), client, body.Number, false)
		if err == nil {
			for i := range users {
				if !users[i].IsInWhatsapp && i < len(retry) && retry[i].IsInWhatsapp {
					users[i] = retry[i]
				}
			}
		}
	}
	ok(w, map[string]any{"Users": users})
}

func (h *Handler) check(ctx context.Context, client *whatsmeow.Client, numbers []string, format bool) ([]checkedUser, error) {
	queries := make([]string, 0, len(numbers))
	for _, n := range numbers {
		q := strings.TrimSpace(n)
		if strings.Contains(q, "@s.whatsapp.net") {
			q = strings.Split(q, "@")[0]
		}
		if format && !isSpecialJID(q) {
			q = formatNumber(onlyDigits(q))
		}
		queries = append(queries, q)
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := client.IsOnWhatsApp(cctx, queries)
	if err != nil {
		return nil, err
	}
	out := make([]checkedUser, 0, len(resp))
	for _, item := range resp {
		u := checkedUser{Query: item.Query, IsInWhatsapp: item.IsIn, JID: item.JID.String(), RemoteJID: item.Query}
		if item.IsIn {
			u.RemoteJID = item.JID.String()
		}
		// Regra da Fase 2: sempre os dois (LID e número) quando o mapa souber.
		if item.JID.Server == types.HiddenUserServer {
			s := item.JID.String()
			u.LID = &s
			if pn, err := client.Store.LIDs.GetPNForLID(ctx, item.JID); err == nil && !pn.IsEmpty() {
				u.PhoneNumber = pn.String()
			}
		} else if lid, err := client.Store.LIDs.GetLIDForPN(ctx, item.JID); err == nil && !lid.IsEmpty() {
			s := lid.String()
			u.LID = &s
		}
		if item.VerifiedName != nil && item.VerifiedName.Details != nil {
			u.VerifiedName = item.VerifiedName.Details.GetVerifiedName()
		}
		out = append(out, u)
	}
	return out, nil
}

func (h *Handler) avatar(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Number  string `json:"number"`
		Preview bool   `json:"preview"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if body.Number == "" {
		fail(w, http.StatusBadRequest, "phone number is required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	jid, err := parseLoose(body.Number, false)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid phone number")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	pic, err := client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: body.Preview})
	if err != nil {
		// Foto escondida ou inexistente é o normal de muitos contatos, não uma falha.
		if errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized) || errors.Is(err, whatsmeow.ErrProfilePictureNotSet) {
			h.log.Debug("contato sem foto visível", "instancia", inst.Name, "motivo", err)
		} else {
			h.log.Error("falha ao buscar a foto do perfil", "instancia", inst.Name, "erro", err)
		}
		fail(w, http.StatusInternalServerError, "internal error")
		return
	}
	ok(w, pic)
}

type contactInfo struct {
	Jid          string `json:"Jid"`
	Found        bool   `json:"Found"`
	FirstName    string `json:"FirstName"`
	FullName     string `json:"FullName"`
	PushName     string `json:"PushName"`
	BusinessName string `json:"BusinessName"`
}

func (h *Handler) contacts(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	all, err := client.Store.Contacts.GetAllContacts(r.Context())
	if err != nil {
		h.failErr(w, err)
		return
	}
	out := make([]contactInfo, 0, len(all))
	for jid, c := range all {
		out = append(out, contactInfo{
			Jid: jid.String(), Found: c.Found, FirstName: c.FirstName, FullName: c.FullName,
			PushName: c.PushName, BusinessName: c.BusinessName,
		})
	}
	ok(w, out)
}

func (h *Handler) profileName(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Name string `json:"name"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		fail(w, http.StatusBadRequest, "name is required")
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	// Nome do perfil: a mesma operação de "nome do grupo", sem grupo.
	if err := client.SetGroupName(ctx, types.EmptyJID, body.Name); err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, map[string]any{"success": true})
}

func (h *Handler) profilePicture(w http.ResponseWriter, r *http.Request, inst instances.Instance) {
	var body struct {
		Image string `json:"image"`
	}
	if !readBody(w, r, &body) {
		return
	}
	client, err := h.sessions.Client(inst.ID)
	if err != nil {
		h.failErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	img, err := loadImage(ctx, body.Image)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := client.SetGroupPhoto(ctx, types.EmptyJID, img); err != nil {
		h.failErr(w, err)
		return
	}
	ok(w, map[string]any{"success": true})
}

const maxImage = 10 << 20

// loadImage aceita URL http(s), data URI ou base64 puro (até 10 MB).
func loadImage(ctx context.Context, src string) ([]byte, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, fmt.Errorf("image is required")
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			return nil, err
		}
		resp, err := imageClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch image from URL: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("failed to fetch image from URL: status %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxImage+1))
		if err != nil {
			return nil, fmt.Errorf("failed to read image data: %v", err)
		}
		if len(data) > maxImage {
			return nil, fmt.Errorf("image too large")
		}
		return data, nil
	}
	if _, after, found := strings.Cut(src, ";base64,"); found {
		src = after
	}
	data, err := base64.StdEncoding.DecodeString(src)
	if err != nil {
		return nil, fmt.Errorf("image must be an http(s) URL, data URI or base64")
	}
	return data, nil
}

// imageClient baixa a foto do perfil só da internet pública (e das redes
// liberadas em OUTBOUND_ALLOW_NETWORKS): nada de endereço interno (SSRF).
var imageClient = netguard.Client(30*time.Second, true)
