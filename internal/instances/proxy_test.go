// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import "testing"

func TestProxyNormalize(t *testing.T) {
	ok := []Proxy{
		{Host: "proxy.exemplo.com", Port: "8080"},
		{Protocol: "SOCKS5", Host: "10.0.0.1", Port: "1080", Username: " ana "},
		{Protocol: "https", Host: "::1", Port: "443"},
	}
	for _, p := range ok {
		if msg := p.Normalize(); msg != "" {
			t.Errorf("%+v deveria passar: %s", p, msg)
		}
	}
	if p := (Proxy{Host: "h", Port: "1"}); p.Normalize() == "" && p.Protocol != "" {
		t.Log("ok")
	}
	p := Proxy{Protocol: "SOCKS5", Host: " h ", Port: "1", Username: " ana "}
	p.Normalize()
	if p.Protocol != "socks5" || p.Host != "h" || p.Username != "ana" {
		t.Fatalf("normalização: %+v", p)
	}
	bad := []Proxy{
		{Protocol: "ftp", Host: "h", Port: "1"},
		{Host: "", Port: "1"},
		{Host: "user@h", Port: "1"},
		{Host: "h", Port: "0"},
		{Host: "h", Port: "70000"},
		{Host: "h", Port: "abc"},
	}
	for _, p := range bad {
		if msg := p.Normalize(); msg == "" {
			t.Errorf("%+v deveria falhar", p)
		}
	}
}
