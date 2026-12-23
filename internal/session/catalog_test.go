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
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	waBinary "go.mau.fi/whatsmeow/binary"
)

func TestParseCatalog(t *testing.T) {
	page, err := parseCatalog(200, []byte(`{"data":{"xfb_whatsapp_catalog":{"product_catalog":{
		"products":[
			{"id":"1","retailer_id":"A-1","name":"Tela","price":"89900","currency":"BRL","is_hidden":"ISHIDDEN_TRUE",
			 "status_info":{"status":"APPROVED"},"media":{"images":[{"original_image_url":"o","request_image_url":"m"},{"request_image_url":"só-mini"},{}]}},
			{"id":"2","name":"Sem preço","price":null,"is_hidden":false,"media":null}],
		"paging":{"after":"abc"}}}}}`))
	if err != nil || len(page.Products) != 2 || page.Next != "abc" {
		t.Fatalf("página: %+v, erro %v", page, err)
	}
	p := page.Products[0]
	if p.Price != 89.9 || !p.Hidden || p.RetailerID != "A-1" || p.Status != "APPROVED" || len(p.Images) != 2 || p.Images[1].URL != "só-mini" {
		t.Errorf("produto: %+v", p)
	}
	if p := page.Products[1]; p.Price != 0 || p.Hidden || p.Images == nil {
		t.Errorf("produto sem preço: %+v", p)
	}

	empty, err := parseCatalog(200, []byte(`{"data":{"xfb_whatsapp_catalog":null}}`))
	if out, _ := json.Marshal(empty); err != nil || string(out) != `{"products":[]}` {
		t.Errorf("sem catálogo: %s, erro %v", out, err)
	}
	for _, c := range []struct {
		status int
		body   string
		auth   bool
	}{
		{401, ``, true},
		{400, `{"error":{"code":190,"message":"expirou"}}`, true},
		{200, `{"errors":[{"code":100,"message":"ruim"}]}`, false},
		{500, `<html>`, false},
		{200, `{}`, false},
	} {
		if _, err := parseCatalog(c.status, []byte(c.body)); err == nil || errors.Is(err, errCatalogAuth) != c.auth {
			t.Errorf("%d %s: erro %v", c.status, c.body, err)
		}
	}
}

func TestQueryCatalogRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		if r.Method != http.MethodPost || r.Header.Get("X-WA-Device-ID") != "55" || b["access_token"] != "t" {
			t.Errorf("pedido errado: %s %v", r.Method, r.Header)
		}
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer srv.Close()
	if _, err := queryCatalog(context.Background(), srv.Client(), srv.URL, 55, map[string]any{"access_token": "t"}); err != nil {
		t.Fatal(err)
	}
}

// O código chega pelo log "Recv" da biblioteca, vai para quem espera e não
// aparece em log nenhum, nem em debug.
func TestCatalogNonceFromLibLog(t *testing.T) {
	var buf bytes.Buffer
	var a catalogAuth
	base := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	node := &waBinary.Node{Tag: "notification", Attrs: waBinary.Attrs{"type": "business"},
		Content: []waBinary.Node{{Tag: "wa_ad_account_nonce", Content: []byte("codigo-secreto")}}}
	for _, level := range []string{"warn", "debug"} {
		recv := newLibLogger(base, level).forSession(func() string { return "loja" }, a.onNode).Sub("Recv")
		recv.Debugf("%s", node) // ninguém esperando: ignora
		ch := make(chan string, 1)
		a.nonce = ch
		recv.Debugf("%s", node)
		recv.Debugf("%s", node) // repetido: não trava
		if got := <-ch; got != "codigo-secreto" {
			t.Errorf("código %q", got)
		}
	}
	if strings.Contains(buf.String(), "secreto") {
		t.Errorf("código no log: %s", buf.String())
	}
}

func TestCatalogTokenPerAccount(t *testing.T) {
	a := catalogAuth{owner: "a@lid", token: "t1"}
	if a.get("a@lid") != "t1" || a.get("b@lid") != "" {
		t.Error("token de uma conta não pode servir para outra")
	}
	a.drop("antigo")
	if a.get("a@lid") != "t1" {
		t.Error("só o token recusado é esquecido")
	}
	if a.drop("t1"); a.get("a@lid") != "" {
		t.Error("token recusado devia ser esquecido")
	}
}
