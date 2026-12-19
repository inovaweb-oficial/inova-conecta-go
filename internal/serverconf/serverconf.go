// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package serverconf guarda configurações do servidor que podem ser trocadas
// pelo painel, sem reiniciar (ligar o MCP, o modo só leitura e o limite de
// mensagens por fila do RabbitMQ). O valor
// fica no banco; as variáveis de ambiente valem só até alguém mudar pelo painel.
package serverconf

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"inova-conecta-go/internal/netguard"
)

// Flags são as chaves de liga/desliga, lidas a cada requisição.
type Flags struct {
	db          *sql.DB
	mcpEnabled  atomic.Bool
	mcpReadOnly atomic.Bool
	queueMax    atomic.Int64 // mensagens por fila do RabbitMQ; 0 = sem limite
	mcpKey      atomic.Pointer[mcpKey]
}

// Load lê o que foi salvo; o que não foi usa o padrão (variáveis de ambiente).
func Load(ctx context.Context, db *sql.DB, mcpEnabled, mcpReadOnly bool, queueMax int) (*Flags, error) {
	f := &Flags{db: db}
	f.mcpEnabled.Store(mcpEnabled)
	f.mcpReadOnly.Store(mcpReadOnly)
	f.queueMax.Store(int64(max(queueMax, 0)))
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM ic_settings WHERE key IN ('mcp_enabled', 'mcp_readonly', 'queue_max_length')`)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return f, err
		}
		switch k {
		case "mcp_enabled":
			f.mcpEnabled.Store(v == "true")
		case "mcp_readonly":
			f.mcpReadOnly.Store(v == "true")
		case "queue_max_length":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				f.queueMax.Store(int64(n))
			}
		}
	}
	if err := rows.Err(); err != nil {
		return f, err
	}
	if err := f.loadMCPKey(ctx); err != nil {
		return f, err
	}
	return f, f.loadOutbound(ctx)
}

func (f *Flags) MCPEnabled() bool  { return f.mcpEnabled.Load() }
func (f *Flags) MCPReadOnly() bool { return f.mcpReadOnly.Load() }

// QueueMaxLength: limite de mensagens por fila do RabbitMQ (0 = sem limite).
func (f *Flags) QueueMaxLength() int { return int(f.queueMax.Load()) }

// SetQueueMaxLength grava o limite (quem chama aplica a política no RabbitMQ).
func (f *Flags) SetQueueMaxLength(ctx context.Context, n int) error {
	if _, err := f.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ('queue_max_length', $1, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, strconv.Itoa(n)); err != nil {
		return err
	}
	f.queueMax.Store(int64(n))
	return nil
}

// SetMCP grava e aplica na hora.
func (f *Flags) SetMCP(ctx context.Context, enabled, readOnly bool) error {
	for k, v := range map[string]bool{"mcp_enabled": enabled, "mcp_readonly": readOnly} {
		val := "false"
		if v {
			val = "true"
		}
		if _, err := f.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, k, val); err != nil {
			return err
		}
	}
	f.mcpEnabled.Store(enabled)
	f.mcpReadOnly.Store(readOnly)
	return nil
}

// ---------- chave do MCP ----------
//
// O /mcp usa uma chave própria, separada da GLOBAL_API_KEY: se vazar (ex.:
// colada numa conversa com uma IA), é revogada no painel sem mexer na API nem
// reiniciar. No banco fica só o hash (SHA-256): a chave aparece uma vez, ao gerar.

// MCPKeyInfo descreve a chave do MCP sem revelá-la.
type MCPKeyInfo struct {
	Configured bool       `json:"configured"`
	CreatedAt  *time.Time `json:"createdAt,omitempty"`
	// Hint são os 4 últimos caracteres, para reconhecer qual chave está valendo.
	Hint string `json:"hint,omitempty"`
}

type mcpKey struct {
	hash    [32]byte
	created time.Time
	hint    string
}

// MCPKeyPrefix começa toda chave do MCP (fácil de reconhecer num vazamento).
const MCPKeyPrefix = "icmcp_"

func (f *Flags) loadMCPKey(ctx context.Context) error {
	var hashHex, created, hint string
	err := f.db.QueryRowContext(ctx, `SELECT
		COALESCE(MAX(value) FILTER (WHERE key = 'mcp_key_hash'), ''),
		COALESCE(MAX(value) FILTER (WHERE key = 'mcp_key_created'), ''),
		COALESCE(MAX(value) FILTER (WHERE key = 'mcp_key_hint'), '')
		FROM ic_settings WHERE key IN ('mcp_key_hash', 'mcp_key_created', 'mcp_key_hint')`).Scan(&hashHex, &created, &hint)
	if err != nil {
		return err
	}
	raw, err := hex.DecodeString(hashHex)
	if hashHex == "" || err != nil || len(raw) != 32 {
		f.mcpKey.Store(nil)
		return nil
	}
	k := &mcpKey{hint: hint}
	copy(k.hash[:], raw)
	k.created, _ = time.Parse(time.RFC3339, created)
	f.mcpKey.Store(k)
	return nil
}

// MCPKey informa se há chave do MCP e desde quando.
func (f *Flags) MCPKey() MCPKeyInfo {
	k := f.mcpKey.Load()
	if k == nil {
		return MCPKeyInfo{}
	}
	info := MCPKeyInfo{Configured: true, Hint: k.hint}
	if !k.created.IsZero() {
		t := k.created
		info.CreatedAt = &t
	}
	return info
}

// CheckMCPKey confere a chave em tempo constante. Sem chave gerada: false.
func (f *Flags) CheckMCPKey(key string) bool {
	k := f.mcpKey.Load()
	if k == nil || !strings.HasPrefix(key, MCPKeyPrefix) {
		return false
	}
	sum := sha256.Sum256([]byte(key))
	return subtle.ConstantTimeCompare(sum[:], k.hash[:]) == 1
}

// NewMCPKey gera uma chave nova (a anterior deixa de valer na hora) e a devolve
// uma única vez.
func (f *Flags) NewMCPKey(ctx context.Context) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	key := MCPKeyPrefix + hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(key))
	now := time.Now().UTC().Truncate(time.Second)
	hint := key[len(key)-4:]
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck // depois do Commit não faz nada
	for k, v := range map[string]string{"mcp_key_hash": hex.EncodeToString(sum[:]), "mcp_key_created": now.Format(time.RFC3339), "mcp_key_hint": hint} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, k, v); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	f.mcpKey.Store(&mcpKey{hash: sum, created: now, hint: hint})
	return key, nil
}

// RevokeMCPKey apaga a chave do MCP: o /mcp passa a aceitar só chaves de conexão.
func (f *Flags) RevokeMCPKey(ctx context.Context) error {
	if _, err := f.db.ExecContext(ctx, `DELETE FROM ic_settings WHERE key IN ('mcp_key_hash', 'mcp_key_created', 'mcp_key_hint')`); err != nil {
		return err
	}
	f.mcpKey.Store(nil)
	return nil
}

// ---------- bloqueio de endereços internos (SSRF) ----------
//
// Ligado/desligado e redes liberadas, trocados pelo painel (aba Segurança) sem
// reiniciar. OUTBOUND_ALLOW_NETWORKS só dá o valor inicial: depois de salvo
// aqui, vale o do banco.

// Outbound é a configuração do bloqueio de endereços internos.
type Outbound struct {
	// Enabled: proteção ligada (padrão). Desligada, o serviço chama qualquer endereço.
	Enabled bool `json:"enabled"`
	// AllowNetworks: IPs ou redes (CIDR) internos liberados (ex.: quem recebe o webhook).
	AllowNetworks []string `json:"allowNetworks"`
}

const outboundKey = "outbound_guard"

func (f *Flags) loadOutbound(ctx context.Context) error {
	var raw string
	err := f.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, outboundKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // nada salvo: vale o OUTBOUND_ALLOW_NETWORKS
	}
	if err != nil {
		return err
	}
	var o Outbound
	if json.Unmarshal([]byte(raw), &o) != nil {
		return nil
	}
	return applyOutbound(o)
}

func applyOutbound(o Outbound) error {
	if err := netguard.Configure(strings.Join(o.AllowNetworks, ",")); err != nil {
		return err
	}
	netguard.SetEnabled(o.Enabled)
	return nil
}

// Outbound devolve a configuração em uso.
func (f *Flags) Outbound() Outbound {
	return Outbound{Enabled: netguard.Enabled(), AllowNetworks: netguard.Allowed()}
}

// SetOutbound grava e aplica na hora.
func (f *Flags) SetOutbound(ctx context.Context, o Outbound) error {
	clean := []string{}
	for _, n := range o.AllowNetworks {
		if n = strings.TrimSpace(n); n != "" {
			clean = append(clean, n)
		}
	}
	o.AllowNetworks = clean
	if err := netguard.Validate(clean); err != nil {
		return err
	}
	raw, _ := json.Marshal(o)
	if _, err := f.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, outboundKey, string(raw)); err != nil {
		return err
	}
	return applyOutbound(o)
}
