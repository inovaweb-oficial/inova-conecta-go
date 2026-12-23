// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
)

// Catálogo da própria conta (WhatsApp Business), só leitura. A whatsmeow não tem
// função pronta e o WhatsApp deixou de responder à consulta antiga
// ("w:biz:catalog"). O caminho é o mesmo do WhatsApp Web de hoje:
//
//  1. a sessão pede um código de uso único, que chega em uma notificação;
//  2. troca o código por um token de acesso (só na memória, nunca no log);
//  3. consulta o catálogo por HTTPS com esse token.

const (
	// CatalogMaxPage é o máximo de produtos por página.
	CatalogMaxPage = 50

	catalogEndpoint     = "https://graph.facebook.com/graphql"
	catalogQueryID      = "9957894520961099" // consulta do catálogo próprio no WhatsApp Web
	catalogImageSize    = "100"              // lado da miniatura
	catalogNonceTimeout = 15 * time.Second
	catalogMaxBody      = 8 << 20
)

var (
	// ErrCatalogUnavailable: o WhatsApp não liberou o acesso ao catálogo (conta
	// que não é Business, por exemplo).
	ErrCatalogUnavailable = errors.New("o WhatsApp não liberou o catálogo desta conta (precisa ser WhatsApp Business)")

	errCatalogAuth = errors.New("token do catálogo recusado")
)

// CatalogImage é uma foto do produto. Os endereços são temporários: quem
// importar deve baixar a foto na hora.
type CatalogImage struct {
	URL       string `json:"url"`                 // tamanho original
	Thumbnail string `json:"thumbnail,omitempty"` // miniatura
}

// CatalogProduct é um produto do catálogo.
type CatalogProduct struct {
	ID          string         `json:"id"`
	RetailerID  string         `json:"retailerId,omitempty"` // código interno que o lojista digitou
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Price       float64        `json:"price"` // na moeda (ex.: 89.9); 0 = sem preço
	Currency    string         `json:"currency,omitempty"`
	URL         string         `json:"url,omitempty"`
	Hidden      bool           `json:"hidden"`
	Status      string         `json:"status,omitempty"` // análise do WhatsApp (ex.: APPROVED)
	Images      []CatalogImage `json:"images"`
}

// CatalogPage é uma página do catálogo. Next vazio = acabou.
type CatalogPage struct {
	Products []CatalogProduct `json:"products"`
	Next     string           `json:"next,omitempty"`
}

// catalogAuth guarda o acesso ao catálogo de uma conexão.
type catalogAuth struct {
	fetch sync.Mutex // um pedido de token por vez

	mu    sync.Mutex
	owner string // conta dona do token: ao parear outra, ele não serve
	token string
	nonce chan string // aberto enquanto alguém espera o código
}

// onNode recebe cada pacote da conexão (ver libLogger) e pega o código avisado
// pelo WhatsApp. A whatsmeow ignora esse tipo de notificação.
func (a *catalogAuth) onNode(n *waBinary.Node) {
	if n.Tag != "notification" {
		return
	}
	nonce := nodeText(*n, "wa_ad_account_nonce")
	if nonce == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.nonce != nil {
		a.nonce <- nonce // tem espaço para 1; o canal sai de cena logo abaixo
		a.nonce = nil
	}
}

func (a *catalogAuth) get(owner string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.owner != owner {
		return ""
	}
	return a.token
}

// drop esquece o token recusado, se ninguém já o trocou.
func (a *catalogAuth) drop(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token == token {
		a.token = ""
	}
}

// accessToken devolve o token guardado ou pede um novo.
func (a *catalogAuth) accessToken(ctx context.Context, client *whatsmeow.Client, owner string) (string, error) {
	if t := a.get(owner); t != "" {
		return t, nil
	}
	a.fetch.Lock()
	defer a.fetch.Unlock()
	if t := a.get(owner); t != "" { // outro pedido acabou de buscar
		return t, nil
	}
	for attempt := 0; ; attempt++ {
		nonce, err := a.requestNonce(ctx, client)
		if err != nil {
			return "", err
		}
		resp, err := client.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
			Namespace: "fb:thrift_iq", Type: "get", To: types.ServerJID, SMaxID: "104",
			Content: []waBinary.Node{{Tag: "parameters", Content: []waBinary.Node{{Tag: "code", Content: []byte(nonce)}}}},
		})
		var iq *whatsmeow.IQError
		if attempt == 0 && errors.As(err, &iq) && iq.Code == 432 { // código vencido: pede outro
			continue
		}
		if err != nil {
			return "", catalogIQError(err)
		}
		token := nodeText(*resp, "access_token")
		if token == "" {
			return "", ErrCatalogUnavailable
		}
		a.mu.Lock()
		a.owner, a.token = owner, token
		a.mu.Unlock()
		return token, nil
	}
}

// requestNonce pede o código de uso único e espera a notificação que o traz.
func (a *catalogAuth) requestNonce(ctx context.Context, client *whatsmeow.Client) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, catalogNonceTimeout)
	defer cancel()
	ch := make(chan string, 1) // aberto antes do pedido: o aviso pode chegar antes da resposta
	a.mu.Lock()
	a.nonce = ch
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		if a.nonce == ch {
			a.nonce = nil
		}
		a.mu.Unlock()
	}()
	resp, err := client.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
		Namespace: "fb:thrift_iq", Type: "get", To: types.ServerJID, SMaxID: "118",
	})
	if err != nil {
		return "", catalogIQError(err)
	}
	result := resp.GetChildByTag("result")
	if status := result.AttrGetter().OptionalString("status"); status != "Success" {
		return "", fmt.Errorf("%w: resposta %q", ErrCatalogUnavailable, status)
	}
	select {
	case nonce := <-ch:
		return nonce, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// catalogIQError separa a recusa do WhatsApp (conta sem catálogo) da falha de rede.
func catalogIQError(err error) error {
	var iq *whatsmeow.IQError
	if errors.As(err, &iq) {
		return fmt.Errorf("%w: código %d", ErrCatalogUnavailable, iq.Code)
	}
	return err
}

// Catalog lê uma página do catálogo da própria conta.
func (m *Manager) Catalog(ctx context.Context, id string, limit int, after string) (CatalogPage, error) {
	client, err := m.Client(id)
	if err != nil {
		return CatalogPage{}, err
	}
	s := m.get(id)
	if s == nil || client.Store.ID == nil {
		return CatalogPage{}, ErrNotConnected
	}
	if limit <= 0 || limit > CatalogMaxPage {
		limit = CatalogMaxPage
	}
	proxy, err := m.repo.ProxyURL(ctx, id)
	if err != nil {
		return CatalogPage{}, err
	}
	web, err := catalogHTTP(proxy)
	if err != nil {
		return CatalogPage{}, err
	}
	defer web.CloseIdleConnections()

	owner := client.Store.ID.ToNonAD()
	if lid := client.Store.GetLID(); !lid.IsEmpty() { // o WhatsApp Web usa o LID quando conhece
		owner = lid.ToNonAD()
	}
	body := map[string]any{
		"doc_id": catalogQueryID,
		"locale": "en_US",
		"variables": map[string]any{"request": map[string]any{
			"platform": "WEB",
			"product_catalog": catalogParams{
				JID: owner.String(), Limit: strconv.Itoa(limit), After: after, Width: catalogImageSize, Height: catalogImageSize,
			},
		}},
	}
	for attempt := 0; ; attempt++ {
		token, err := s.catalog.accessToken(ctx, client, owner.String())
		if err != nil {
			return CatalogPage{}, err
		}
		body["access_token"] = token
		page, err := queryCatalog(ctx, web, catalogEndpoint, client.Store.ID.Device, body)
		if errors.Is(err, errCatalogAuth) {
			s.catalog.drop(token)
			if attempt == 0 { // token vencido: busca outro e tenta mais uma vez
				continue
			}
		}
		return page, err
	}
}

type catalogParams struct {
	JID             string `json:"jid"`
	AllowShopSource bool   `json:"allow_shop_source"`
	Limit           string `json:"limit"`
	Width           string `json:"width"`
	Height          string `json:"height"`
	After           string `json:"after,omitempty"`
}

// catalogHTTP usa o proxy da conexão, como o websocket e as mídias.
func catalogHTTP(proxy string) (*http.Client, error) {
	t := &http.Transport{TLSHandshakeTimeout: 10 * time.Second, ForceAttemptHTTP2: true}
	if proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil {
			return nil, errors.New("proxy inválido") // sem o endereço: pode ter senha
		}
		t.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Timeout: 20 * time.Second, Transport: t}, nil
}

func queryCatalog(ctx context.Context, web *http.Client, endpoint string, device uint16, body map[string]any) (CatalogPage, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return CatalogPage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return CatalogPage{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://web.whatsapp.com")
	req.Header.Set("Referer", "https://web.whatsapp.com/")
	if device > 0 {
		req.Header.Set("X-WA-Device-ID", strconv.Itoa(int(device)))
	}
	resp, err := web.Do(req)
	if err != nil {
		return CatalogPage{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, catalogMaxBody))
	if err != nil {
		return CatalogPage{}, err
	}
	return parseCatalog(resp.StatusCode, data)
}

type catalogError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func parseCatalog(status int, data []byte) (CatalogPage, error) {
	var r struct {
		Data *struct {
			Result *struct {
				Catalog *struct {
					Products []struct {
						ID          string   `json:"id"`
						RetailerID  string   `json:"retailer_id"`
						Name        string   `json:"name"`
						Description string   `json:"description"`
						URL         string   `json:"url"`
						Currency    string   `json:"currency"`
						Price       flexText `json:"price"`
						Hidden      flexText `json:"is_hidden"`
						StatusInfo  struct {
							Status string `json:"status"`
						} `json:"status_info"`
						Media struct {
							Images []struct {
								Original string `json:"original_image_url"`
								Request  string `json:"request_image_url"`
							} `json:"images"`
						} `json:"media"`
					} `json:"products"`
					Paging struct {
						After string `json:"after"`
					} `json:"paging"`
				} `json:"product_catalog"`
			} `json:"xfb_whatsapp_catalog"`
		} `json:"data"`
		Errors []catalogError `json:"errors"`
		Error  *catalogError  `json:"error"`
	}
	bad := json.Unmarshal(data, &r)
	if r.Error != nil {
		r.Errors = append(r.Errors, *r.Error)
	}
	auth := status == http.StatusUnauthorized || status == http.StatusForbidden
	for _, e := range r.Errors {
		auth = auth || e.Code == 190 || e.Code == 400
	}
	switch {
	case auth:
		return CatalogPage{}, errCatalogAuth
	case len(r.Errors) > 0:
		return CatalogPage{}, fmt.Errorf("consulta do catálogo recusada: %s (código %d)", r.Errors[0].Message, r.Errors[0].Code)
	case status != http.StatusOK || bad != nil || r.Data == nil:
		return CatalogPage{}, fmt.Errorf("resposta inesperada do catálogo (HTTP %d)", status)
	}
	page := CatalogPage{Products: []CatalogProduct{}}
	if r.Data.Result == nil || r.Data.Result.Catalog == nil { // conta sem catálogo
		return page, nil
	}
	for _, n := range r.Data.Result.Catalog.Products {
		p := CatalogProduct{
			ID: n.ID, RetailerID: n.RetailerID, Name: n.Name, Description: n.Description, URL: n.URL,
			Currency: n.Currency, Status: n.StatusInfo.Status, Images: []CatalogImage{},
			Hidden: strings.HasSuffix(strings.ToLower(string(n.Hidden)), "true"), // true, "true" ou "ISHIDDEN_TRUE"
		}
		// O preço vem em milésimos da moeda: 89900 = 89,90.
		if v, err := strconv.ParseInt(string(n.Price), 10, 64); err == nil {
			p.Price = float64(v) / 1000
		}
		for _, img := range n.Media.Images {
			i := CatalogImage{URL: img.Original, Thumbnail: img.Request}
			if i.URL == "" {
				i.URL = i.Thumbnail
			}
			if i.URL != "" {
				p.Images = append(p.Images, i)
			}
		}
		page.Products = append(page.Products, p)
	}
	page.Next = r.Data.Result.Catalog.Paging.After
	return page, nil
}

// flexText aceita texto, número ou booleano (o WhatsApp varia o tipo).
type flexText string

func (f *flexText) UnmarshalJSON(b []byte) error {
	if s := strings.Trim(string(b), `"`); s != "null" {
		*f = flexText(s)
	}
	return nil
}

// nodeText devolve o texto do nó no caminho informado ("" se não houver).
func nodeText(n waBinary.Node, path ...string) string {
	child, ok := n.GetOptionalChildByTag(path...)
	if !ok {
		return ""
	}
	switch c := child.Content.(type) {
	case []byte:
		return string(c)
	case string:
		return c
	}
	return ""
}
