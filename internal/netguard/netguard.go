// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package netguard impede (quando ligado) que o servidor busque endereços da rede interna
// (SSRF) a partir de URLs mandadas por quem usa a API: mídia por URL, prévia
// de link, foto de perfil e webhook.
//
// A conferência é feita na hora de abrir cada conexão, com o IP já resolvido
// pelo DNS (net.Dialer.Control). Assim vale também para cada redirecionamento
// (cada um abre uma conexão nova) e para DNS que troca de IP entre a consulta
// e a conexão. Redes de confiança (ex.: o sistema que recebe o webhook na
// mesma rede) são liberadas no painel (ou em OUTBOUND_ALLOW_NETWORKS).
//
// Vem DESLIGADO por padrão, para a instalação nova funcionar de primeira; liga-se
// na aba Segurança do painel (recomendado em produção) ou com OUTBOUND_PROTECTION.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// ErrBlocked é devolvido (embrulhado) quando o destino é um endereço interno.
var ErrBlocked = errors.New("endereço interno bloqueado")

// blockedNets são as faixas que não são internet pública, além das que o Go
// já reconhece (loopback, privadas, link-local, multicast, não especificado).
var blockedNets = mustNets(
	"0.0.0.0/8",          // "esta rede"
	"100.64.0.0/10",      // CGNAT (rede da operadora)
	"192.0.0.0/24",       // reservado IETF
	"192.0.2.0/24",       // documentação
	"198.18.0.0/15",      // testes de desempenho
	"198.51.100.0/24",    // documentação
	"203.0.113.0/24",     // documentação
	"240.0.0.0/4",        // reservado
	"255.255.255.255/32", // broadcast
	"64:ff9b::/96",       // NAT64 (pode apontar para IPv4 interno)
	"64:ff9b:1::/48",     // NAT64 local
	"2001:db8::/32",      // documentação
)

var (
	allowed    atomic.Pointer[[]*net.IPNet]
	allowedRaw atomic.Pointer[[]string]
	// enabled: proteção ligada. Vem DESLIGADA por padrão (a instalação nova
	// funciona de primeira, inclusive com webhook na rede interna); liga-se na
	// aba Segurança do painel (recomendado em produção) ou com OUTBOUND_PROTECTION.
	enabled atomic.Bool
)

// SetEnabled liga ou desliga a proteção (vale na hora).
func SetEnabled(on bool) {
	enabled.Store(on)
	flushIdle()
}

// Clientes criados por Client: ao mudar a configuração, as conexões ociosas
// deles são fechadas, para a próxima chamada abrir conexão nova (e passar pela
// conferência). Sem isso, uma conexão aberta enquanto o destino estava liberado
// seria reaproveitada depois de ele sair da lista.
var (
	transportsMu sync.Mutex
	transports   []*http.Transport
)

func flushIdle() {
	transportsMu.Lock()
	defer transportsMu.Unlock()
	for _, t := range transports {
		t.CloseIdleConnections()
	}
}

// Enabled diz se a proteção está ligada.
func Enabled() bool { return enabled.Load() }

// Allowed devolve a lista de redes liberadas como foi configurada.
func Allowed() []string {
	if p := allowedRaw.Load(); p != nil {
		return append([]string{}, *p...)
	}
	return []string{}
}

// Configure define as redes liberadas (lista separada por vírgula de CIDRs ou
// IPs, ex.: "10.0.0.0/8,172.18.0.5"). Vazio: nada interno é liberado.
func Configure(list string) error {
	var nets []*net.IPNet
	raw := []string{}
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		raw = append(raw, item)
		if !strings.Contains(item, "/") {
			ip := net.ParseIP(item)
			if ip == nil {
				return fmt.Errorf("OUTBOUND_ALLOW_NETWORKS: %q não é IP nem rede (CIDR)", item)
			}
			if ip.To4() != nil {
				item += "/32"
			} else {
				item += "/128"
			}
		}
		_, n, err := net.ParseCIDR(item)
		if err != nil {
			return fmt.Errorf("OUTBOUND_ALLOW_NETWORKS: %q não é uma rede válida (ex.: 10.0.0.0/8)", item)
		}
		nets = append(nets, n)
	}
	allowed.Store(&nets)
	allowedRaw.Store(&raw)
	flushIdle()
	return nil
}

// Validate confere a lista sem aplicar (mesma regra do Configure).
func Validate(list []string) error {
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !strings.Contains(item, "/") {
			if net.ParseIP(item) == nil {
				return fmt.Errorf("%q não é IP nem rede (CIDR)", item)
			}
			continue
		}
		if _, _, err := net.ParseCIDR(item); err != nil {
			return fmt.Errorf("%q não é uma rede válida (ex.: 10.0.0.0/8)", item)
		}
	}
	return nil
}

// Blocked diz se o IP é interno e não está liberado.
func Blocked(ip net.IP) bool {
	if !enabled.Load() {
		return false
	}
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if list := allowed.Load(); list != nil {
		for _, n := range *list {
			if n.Contains(ip) {
				return false
			}
		}
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	for _, n := range blockedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// control roda depois da resolução do DNS, antes de cada conexão.
func control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	ip := net.ParseIP(host)
	if Blocked(ip) {
		return fmt.Errorf("%w (%s): libere a rede em OUTBOUND_ALLOW_NETWORKS se for de confiança", ErrBlocked, host)
	}
	return nil
}

// maxRedirects é quantos redirecionamentos um download segue.
const maxRedirects = 5

// Dialer abre conexões com a mesma conferência do Client (ex.: servidor de e-mail).
func Dialer() *net.Dialer {
	return &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second, Control: control}
}

// Client devolve um cliente HTTP que só fala com a internet pública (e com as
// redes liberadas). followRedirects=false devolve a resposta do redirecionamento
// sem segui-lo (webhook). Variáveis HTTP_PROXY do ambiente são ignoradas, para
// a conferência valer sempre sobre o destino real.
func Client(timeout time.Duration, followRedirects bool) *http.Client {
	dialer := Dialer()
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	transportsMu.Lock()
	transports = append(transports, transport)
	transportsMu.Unlock()
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !followRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) >= maxRedirects {
				return fmt.Errorf("mais de %d redirecionamentos", maxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirecionamento para %q não permitido", req.URL.Scheme)
			}
			return nil
		},
	}
}

func mustNets(cidrs ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}
