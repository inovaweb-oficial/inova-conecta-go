// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"encoding/json"
	"testing"
)

func TestValidateButtons(t *testing.T) {
	b := func(types ...string) []buttonBody {
		out := []buttonBody{}
		for _, t := range types {
			out = append(out, buttonBody{Type: t, DisplayText: "x", URL: "https://a", PhoneNumber: "1", CopyCode: "c", Key: "k"})
		}
		return out
	}
	cases := []struct {
		in   []buttonBody
		kind string
		ok   bool
	}{
		{b("reply", "reply", ""), "reply", true}, // tipo vazio = reply
		{b("reply", "reply", "reply", "reply"), "", false},
		{b("reply", "url"), "", false},
		{b("url", "copy", "call"), "cta", true},
		{b("pix"), "pix", true},
		{b("pix", "url"), "", false},
		{b("banana"), "", false},
		{nil, "", false},
	}
	for i, c := range cases {
		kind, err := validateButtons(c.in)
		if (err == nil) != c.ok || kind != c.kind {
			t.Errorf("caso %d: kind=%q err=%v", i, kind, err)
		}
	}
}

func TestInteractiveNodes(t *testing.T) {
	n := interactiveNodes("mixed")
	if len(n) != 1 || n[0].Tag != "biz" {
		t.Fatalf("só a marca biz, veio %v", n)
	}
	biz := n[0]
	inter := biz.GetChildByTag("interactive")
	flow := inter.GetChildByTag("native_flow")
	if flow.AttrGetter().String("v") != "9" || flow.AttrGetter().String("name") != "mixed" {
		t.Fatalf("native_flow precisa de v=9 e name=mixed: %v", flow.Attrs)
	}
	pay := interactiveNodes("payment_info")[0]
	payInter := pay.GetChildByTag("interactive")
	if p := payInter.GetChildByTag("native_flow"); p.Attrs["v"] != nil {
		t.Fatal("payment_info vai sem v")
	}
}

func TestCarouselButtonEscapes(t *testing.T) {
	btn, err := carouselNativeButton(carouselButton{DisplayText: `Diga "sim"`}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var params map[string]string
	if err := json.Unmarshal([]byte(btn.GetButtonParamsJSON()), &params); err != nil || params["display_text"] != `Diga "sim"` || params["id"] != "card1_1" {
		t.Fatalf("JSON do botão: %s (%v)", btn.GetButtonParamsJSON(), err)
	}
	if _, err := carouselNativeButton(carouselButton{Type: "PIX"}, 0, 0); err == nil {
		t.Fatal("pix no carrossel deve falhar")
	}
	if b, _ := carouselNativeButton(carouselButton{Type: "url", DisplayText: "Site", ID: "https://go.dev"}, 0, 0); b.GetName() != "cta_url" {
		t.Fatal("URL no carrossel usa o id como endereço")
	}
}

func TestTitled(t *testing.T) {
	if titled("Oferta", "Veja") != "*Oferta*\n\nVeja" || titled("", "Veja") != "Veja" || titled("Oferta", "") != "*Oferta*" {
		t.Fatal("título em negrito antes do texto")
	}
}
