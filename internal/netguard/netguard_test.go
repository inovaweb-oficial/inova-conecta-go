// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package netguard

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBlocked(t *testing.T) {
	if err := Configure(""); err != nil {
		t.Fatal(err)
	}
	blocked := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.0.10", "169.254.169.254",
		"100.64.0.1", "0.0.0.0", "224.0.0.1", "::1", "fe80::1", "fd00::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"64:ff9b::a00:1",
	}
	for _, s := range blocked {
		if !Blocked(net.ParseIP(s)) {
			t.Errorf("%s deveria estar bloqueado", s)
		}
	}
	public := []string{"8.8.8.8", "1.1.1.1", "142.250.0.1", "172.32.0.1", "2606:4700:4700::1111"}
	for _, s := range public {
		if Blocked(net.ParseIP(s)) {
			t.Errorf("%s é público e não deveria estar bloqueado", s)
		}
	}
}

func TestConfigureAllow(t *testing.T) {
	defer Configure("")
	if err := Configure("10.0.0.0/8, 172.18.0.5"); err != nil {
		t.Fatal(err)
	}
	if Blocked(net.ParseIP("10.9.9.9")) || Blocked(net.ParseIP("172.18.0.5")) {
		t.Fatal("redes liberadas deveriam passar")
	}
	if !Blocked(net.ParseIP("172.18.0.6")) || !Blocked(net.ParseIP("127.0.0.1")) {
		t.Fatal("o que não foi liberado continua bloqueado")
	}
	for _, bad := range []string{"rede", "10.0.0.0/99", "300.1.1.1"} {
		if err := Configure(bad); err == nil {
			t.Errorf("Configure(%q) deveria falhar", bad)
		}
	}
}

// O servidor de teste roda em 127.0.0.1: sem liberar, a conexão é recusada.
func TestClientBlocksLoopback(t *testing.T) {
	defer Configure("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("segredo")) }))
	defer srv.Close()

	_ = Configure("")
	_, err := Client(5*time.Second, true).Get(srv.URL)
	if err == nil || !errors.Is(err, ErrBlocked) {
		t.Fatalf("esperava bloqueio, veio %v", err)
	}
	if !strings.Contains(err.Error(), "OUTBOUND_ALLOW_NETWORKS") {
		t.Fatalf("a mensagem deve dizer como liberar: %v", err)
	}

	_ = Configure("127.0.0.1")
	resp, err := Client(5*time.Second, true).Get(srv.URL)
	if err != nil {
		t.Fatalf("liberado, deveria buscar: %v", err)
	}
	resp.Body.Close()
}

// Redirecionamento de um endereço liberado para um interno também é barrado:
// a conferência roda a cada conexão nova.
func TestClientChecksRedirects(t *testing.T) {
	defer Configure("")
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("interno")) }))
	defer internal.Close()
	// "Público" simulado: liberado só ele (pelo IP 127.0.0.1 não dá para separar
	// dois servidores locais), então o redirecionamento vai para ::1, não liberado.
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://[::1]:"+portOf(internal.URL)+"/", http.StatusFound)
	}))
	defer front.Close()

	_ = Configure("127.0.0.1")
	_, err := Client(5*time.Second, true).Get(front.URL)
	if err == nil || !errors.Is(err, ErrBlocked) {
		t.Fatalf("o redirecionamento para endereço interno deveria ser bloqueado, veio %v", err)
	}

	// Webhook (sem seguir redirecionamento): devolve o 302 sem ir ao destino.
	resp, err := Client(5*time.Second, false).Get(front.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("webhook não segue redirecionamento: %d", resp.StatusCode)
	}
}

func portOf(u string) string {
	return u[strings.LastIndex(u, ":")+1:]
}

func TestSetEnabled(t *testing.T) {
	defer SetEnabled(true)
	_ = Configure("")
	SetEnabled(false)
	if Blocked(net.ParseIP("127.0.0.1")) || Enabled() {
		t.Fatal("desligada, nada é bloqueado")
	}
	SetEnabled(true)
	if !Blocked(net.ParseIP("127.0.0.1")) || !Enabled() {
		t.Fatal("ligada de novo, bloqueia")
	}
	if err := Configure("10.0.0.0/8, 172.18.0.5"); err != nil {
		t.Fatal(err)
	}
	if got := Allowed(); len(got) != 2 || got[0] != "10.0.0.0/8" || got[1] != "172.18.0.5" {
		t.Fatalf("Allowed: %v", got)
	}
	if Validate([]string{"10.0.0.1", "10.0.0.0/8"}) != nil || Validate([]string{"rede"}) == nil {
		t.Fatal("Validate")
	}
	_ = Configure("")
}

// Conexão aberta enquanto o destino estava liberado não pode ser reaproveitada
// depois que ele sai da lista (as ociosas são fechadas ao mudar a configuração).
func TestReusedConnectionRechecked(t *testing.T) {
	defer Configure("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer srv.Close()
	c := Client(5*time.Second, true)
	_ = Configure("127.0.0.1")
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close() // conexão volta para o pool
	_ = Configure("")
	if _, err := c.Get(srv.URL); err == nil || !errors.Is(err, ErrBlocked) {
		t.Fatalf("depois de tirar da lista, deve bloquear mesmo com conexão guardada: %v", err)
	}
	_ = Configure("127.0.0.1")
	resp, err = c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	SetEnabled(true) // religar (mesmo já ligada) também fecha as ociosas
	_ = Configure("")
	if _, err := c.Get(srv.URL); err == nil {
		t.Fatal("deve bloquear")
	}
}

// TestMain confere o padrão (proteção DESLIGADA numa instalação nova) e liga
// a proteção para os testes de bloqueio deste pacote.
func TestMain(m *testing.M) {
	if Enabled() || Blocked(net.ParseIP("127.0.0.1")) {
		fmt.Println("a proteção de endereços internos deve vir DESLIGADA por padrão")
		os.Exit(1)
	}
	SetEnabled(true)
	os.Exit(m.Run())
}

// Desligada (o padrão), nada é bloqueado e o cliente alcança a rede interna.
func TestDisabledAllowsInternal(t *testing.T) {
	defer SetEnabled(true)
	SetEnabled(false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer srv.Close()
	resp, err := Client(5*time.Second, true).Get(srv.URL)
	if err != nil {
		t.Fatalf("desligada, deve alcançar 127.0.0.1: %v", err)
	}
	resp.Body.Close()
}
