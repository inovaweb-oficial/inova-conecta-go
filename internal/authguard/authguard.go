// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package authguard limita as tentativas com chave errada: depois de N chaves
// inválidas em 1 minuto, o IP fica bloqueado por um tempo (resposta 429).
//
// As regras (quantas tentativas, quanto tempo e os IPs que nunca são
// bloqueados) ficam no banco (ic_settings) e mudam pelo painel sem reiniciar.
// Os bloqueios ficam em memória: reiniciar o serviço desbloqueia todos.
//
// Atrás de um proxy (HAProxy, Nginx...) o IP da conexão é o do proxy. Com
// TRUSTED_PROXIES, o IP real do cliente é lido dos cabeçalhos X-Forwarded-For /
// X-Real-IP, mas só quando a conexão vem de um proxy de confiança (senão
// qualquer um forjaria o cabeçalho).
package authguard

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Window é a janela em que as falhas são contadas.
const Window = time.Minute

// Limites aceitos na configuração.
const (
	MaxFailuresLimit = 1000
	MinBlockSeconds  = 60
	MaxBlockSeconds  = 7 * 24 * 3600
)

// Settings são as regras do bloqueio.
type Settings struct {
	// Chaves erradas em 1 minuto que bloqueiam o IP. 0 = bloqueio desligado.
	MaxFailures int `json:"maxFailures"`
	// Tempo de bloqueio, em segundos.
	BlockSeconds int `json:"blockSeconds"`
	// IPs ou redes (CIDR) que nunca são bloqueados (ex.: o sistema que usa a API).
	AllowIPs []string `json:"allowIPs"`
}

// Defaults: 10 chaves erradas em 1 minuto bloqueiam por 15 minutos.
func Defaults() Settings {
	return Settings{MaxFailures: 10, BlockSeconds: 15 * 60, AllowIPs: []string{}}
}

// Block é um IP bloqueado agora.
type Block struct {
	IP       string    `json:"ip"`
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`
	Failures int       `json:"failures"`
	// Última rota em que a chave errada foi usada (sem a chave).
	LastPath string `json:"lastPath"`
}

// Guard conta falhas e guarda os bloqueios.
type Guard struct {
	db      *sql.DB
	log     *slog.Logger
	trusted []*net.IPNet
	now     func() time.Time

	mu       sync.Mutex
	settings Settings
	allow    []*net.IPNet
	fails    map[string][]time.Time
	blocks   map[string]*Block
}

const settingsKey = "auth_guard"

// New lê as regras gravadas (ou usa o padrão) e a lista de proxies de confiança.
func New(ctx context.Context, db *sql.DB, trustedProxies string, log *slog.Logger) (*Guard, error) {
	trusted, err := ParseNets(trustedProxies)
	if err != nil {
		return nil, fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	g := &Guard{db: db, log: log, trusted: trusted, now: time.Now, fails: map[string][]time.Time{}, blocks: map[string]*Block{}}
	s := Defaults()
	if db != nil {
		var raw string
		err := db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, settingsKey).Scan(&raw)
		switch {
		case err == nil:
			if json.Unmarshal([]byte(raw), &s) != nil {
				s = Defaults()
			}
		case !errors.Is(err, sql.ErrNoRows):
			return nil, err
		}
	}
	if err := g.apply(s); err != nil {
		_ = g.apply(Defaults())
	}
	return g, nil
}

// Validate confere as regras; devolve a mensagem para o usuário.
func Validate(s Settings) string {
	if s.MaxFailures < 0 || s.MaxFailures > MaxFailuresLimit {
		return "maxFailures precisa ser de 0 (desligado) a 1000"
	}
	if s.BlockSeconds < MinBlockSeconds || s.BlockSeconds > MaxBlockSeconds {
		return "blockSeconds precisa ser de 60 (1 minuto) a 604800 (7 dias)"
	}
	if _, err := ParseNets(strings.Join(s.AllowIPs, ",")); err != nil {
		return "allowIPs inválido: " + err.Error()
	}
	return ""
}

func (g *Guard) apply(s Settings) error {
	nets, err := ParseNets(strings.Join(s.AllowIPs, ","))
	if err != nil {
		return err
	}
	if s.AllowIPs == nil {
		s.AllowIPs = []string{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.settings, g.allow = s, nets
	// IP que passou a ser liberado sai do bloqueio na hora.
	for ip := range g.blocks {
		if inNets(net.ParseIP(ip), nets) {
			delete(g.blocks, ip)
		}
	}
	return nil
}

// Settings devolve as regras atuais.
func (g *Guard) Settings() Settings {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.settings
	s.AllowIPs = append([]string{}, s.AllowIPs...)
	return s
}

// SetSettings grava e aplica na hora.
func (g *Guard) SetSettings(ctx context.Context, s Settings) error {
	if msg := Validate(s); msg != "" {
		return errors.New(msg)
	}
	clean := make([]string, 0, len(s.AllowIPs))
	for _, ip := range s.AllowIPs {
		if ip = strings.TrimSpace(ip); ip != "" {
			clean = append(clean, ip)
		}
	}
	s.AllowIPs = clean
	raw, _ := json.Marshal(s)
	if g.db != nil {
		if _, err := g.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, settingsKey, string(raw)); err != nil {
			return err
		}
	}
	return g.apply(s)
}

// ClientIP é o IP de quem fez o pedido. Com a conexão vindo de um proxy de
// confiança, usa o X-Forwarded-For (o primeiro IP, da direita para a esquerda,
// que não é proxy de confiança) ou o X-Real-IP.
func (g *Guard) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	remote := net.ParseIP(host)
	if remote == nil || !inNets(remote, g.trusted) {
		return normalize(host)
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(parts[i]))
			if ip == nil {
				break
			}
			if !inNets(ip, g.trusted) {
				return normalize(ip.String())
			}
		}
	}
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
		return normalize(ip.String())
	}
	return normalize(host)
}

// Blocked diz se o IP está bloqueado agora e até quando.
func (g *Guard) Blocked(ip string) (bool, time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	b, ok := g.blocks[ip]
	if !ok {
		return false, time.Time{}
	}
	if !g.now().Before(b.Until) {
		delete(g.blocks, ip)
		return false, time.Time{}
	}
	return true, b.Until
}

// Fail conta uma chave errada. Passou do limite na janela: bloqueia.
func (g *Guard) Fail(ip, path string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.settings.MaxFailures <= 0 || inNets(net.ParseIP(ip), g.allow) {
		return
	}
	now := g.now()
	list := g.fails[ip][:0:0]
	for _, t := range g.fails[ip] {
		if now.Sub(t) < Window {
			list = append(list, t)
		}
	}
	list = append(list, now)
	if len(list) < g.settings.MaxFailures {
		g.fails[ip] = list
		g.gcLocked(now)
		return
	}
	delete(g.fails, ip)
	until := now.Add(time.Duration(g.settings.BlockSeconds) * time.Second)
	g.blocks[ip] = &Block{IP: ip, Since: now, Until: until, Failures: len(list), LastPath: path}
	if g.log != nil {
		g.log.Warn("IP bloqueado por tentativas com chave inválida", "ip", ip, "falhas", len(list), "ate", until.Format(time.RFC3339), "rota", path)
	}
}

// gcLocked limpa contagens velhas para a memória não crescer.
func (g *Guard) gcLocked(now time.Time) {
	if len(g.fails) < 10000 {
		return
	}
	for ip, list := range g.fails {
		if len(list) == 0 || now.Sub(list[len(list)-1]) >= Window {
			delete(g.fails, ip)
		}
	}
}

// Blocks lista os IPs bloqueados agora, os mais recentes primeiro.
func (g *Guard) Blocks() []Block {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	out := []Block{}
	for ip, b := range g.blocks {
		if !now.Before(b.Until) {
			delete(g.blocks, ip)
			continue
		}
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.After(out[j].Since) })
	return out
}

// Unblock tira o bloqueio (e as falhas contadas) do IP.
func (g *Guard) Unblock(ip string) bool {
	ip = normalize(ip)
	g.mu.Lock()
	defer g.mu.Unlock()
	_, had := g.blocks[ip]
	delete(g.blocks, ip)
	delete(g.fails, ip)
	if had && g.log != nil {
		g.log.Info("IP desbloqueado pelo painel/API", "ip", ip)
	}
	return had
}

// ParseNets lê uma lista separada por vírgula de IPs ou redes (CIDR).
func ParseNets(list string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if !strings.Contains(item, "/") {
			ip := net.ParseIP(item)
			if ip == nil {
				return nil, fmt.Errorf("%q não é IP nem rede (CIDR)", item)
			}
			if ip.To4() != nil {
				item += "/32"
			} else {
				item += "/128"
			}
		}
		_, n, err := net.ParseCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("%q não é uma rede válida (ex.: 10.0.0.0/8)", item)
		}
		out = append(out, n)
	}
	return out, nil
}

func inNets(ip net.IP, nets []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// normalize escreve o IP sempre do mesmo jeito (IPv4 mapeado em IPv6 vira IPv4).
func normalize(s string) string {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return strings.TrimSpace(s)
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.String()
}
