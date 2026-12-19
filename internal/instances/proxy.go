// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Proxy é o proxy de saída de uma conexão. A senha nunca é devolvida pela API:
// só HasPassword diz se existe uma guardada.
type Proxy struct {
	Protocol    string `json:"protocol"` // http, https ou socks5
	Host        string `json:"host"`
	Port        string `json:"port"`
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"` // só na entrada
	HasPassword bool   `json:"hasPassword"`
}

// Normalize confere e padroniza o proxy. Devolve a mensagem de erro para o usuário.
func (p *Proxy) Normalize() string {
	p.Protocol = strings.ToLower(strings.TrimSpace(p.Protocol))
	if p.Protocol == "" {
		p.Protocol = "http"
	}
	if p.Protocol != "http" && p.Protocol != "https" && p.Protocol != "socks5" {
		return "proxy: protocolo deve ser http, https ou socks5"
	}
	p.Host = strings.TrimSpace(p.Host)
	if p.Host == "" || strings.ContainsAny(p.Host, " /@:") && net.ParseIP(p.Host) == nil {
		return "proxy: host inválido"
	}
	p.Port = strings.TrimSpace(p.Port)
	if n, err := strconv.Atoi(p.Port); err != nil || n < 1 || n > 65535 {
		return "proxy: porta deve ser um número de 1 a 65535"
	}
	p.Username = strings.TrimSpace(p.Username)
	return ""
}

// SetProxy grava (ou apaga, com nil) o proxy da conexão. Senha vazia com o
// mesmo usuário mantém a senha guardada.
func (r *Repository) SetProxy(ctx context.Context, id string, p *Proxy) error {
	if p == nil {
		return r.exec(ctx, `UPDATE ic_instances SET proxy_protocol = '', proxy_host = '', proxy_port = '', proxy_user = '',
			proxy_pass_enc = '', updated_at = now() WHERE id = $1`, id)
	}
	if p.Password == "" {
		return r.exec(ctx, `UPDATE ic_instances SET proxy_protocol = $2, proxy_host = $3, proxy_port = $4,
			proxy_pass_enc = CASE WHEN proxy_user = $5 THEN proxy_pass_enc ELSE '' END, proxy_user = $5, updated_at = now()
			WHERE id = $1`, id, p.Protocol, p.Host, p.Port, p.Username)
	}
	sealed, err := r.box.Seal(p.Password)
	if err != nil {
		return err
	}
	return r.exec(ctx, `UPDATE ic_instances SET proxy_protocol = $2, proxy_host = $3, proxy_port = $4, proxy_user = $5,
		proxy_pass_enc = $6, updated_at = now() WHERE id = $1`, id, p.Protocol, p.Host, p.Port, p.Username, sealed)
}

// ProxyURL monta o endereço do proxy com a senha aberta (para a conexão usar).
// Vazio quando a conexão não tem proxy.
func (r *Repository) ProxyURL(ctx context.Context, id string) (string, error) {
	var protocol, host, port, user, sealed string
	err := r.db.QueryRowContext(ctx, `SELECT proxy_protocol, proxy_host, proxy_port, proxy_user, proxy_pass_enc
		FROM ic_instances WHERE id = $1`, id).Scan(&protocol, &host, &port, &user, &sealed)
	if err != nil || host == "" {
		return "", err
	}
	u := &url.URL{Scheme: protocol, Host: net.JoinHostPort(host, port)}
	if user != "" {
		pass := ""
		if sealed != "" {
			if pass, err = r.box.Open(sealed); err != nil {
				return "", errors.New("não foi possível abrir a senha do proxy")
			}
		}
		u.User = url.UserPassword(user, pass)
	}
	return u.String(), nil
}
