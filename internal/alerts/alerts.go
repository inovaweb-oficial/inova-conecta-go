// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package alerts avisa por Telegram, webhook ou e-mail quando uma conexão cai e
// não volta, quando sai do aparelho, é bloqueada ou aberta em outro lugar, e
// quando um backup falha. O aviso fica numa fila no banco: se a internet do
// próprio servidor caiu, ele sai quando ela voltar.
package alerts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"inova-conecta-go/internal/backup"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/secret"
)

const (
	settingsKey = "alerts"
	lastKey     = "alerts_last"
	// Segredos levam o prefixo do backup: ao restaurar em outro servidor, são
	// criptografados de novo com a chave dele.
	tokenKey    = backup.SecretPrefix + "alerts_telegram"
	passwordKey = backup.SecretPrefix + "alerts_email"

	tickEvery = 15 * time.Second
	keepFor   = 24 * time.Hour // aviso que não saiu em um dia perde o sentido
)

// Canais.
const (
	Telegram = "telegram"
	Webhook  = "webhook"
	Email    = "email"
)

type TelegramSettings struct {
	Enabled  bool   `json:"enabled"`
	ChatID   string `json:"chatId"`
	HasToken bool   `json:"hasToken"`
}

type WebhookSettings struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

type EmailSettings struct {
	Enabled     bool     `json:"enabled"`
	Host        string   `json:"host"`
	Port        int      `json:"port"`
	Security    string   `json:"security"` // tls (465), starttls (587) ou none
	User        string   `json:"user"`
	From        string   `json:"from"`
	To          []string `json:"to"`
	HasPassword bool     `json:"hasPassword"`
}

type Settings struct {
	ServerName  string           `json:"serverName"`
	WaitMinutes int              `json:"waitMinutes"` // quanto tempo fora do ar até avisar
	Recovered   bool             `json:"recovered"`   // avisar também quando voltar
	Backups     bool             `json:"backups"`     // avisar quando o backup falhar
	Health      bool             `json:"health"`      // avisar quando a saúde do número mudar
	Lang        string           `json:"lang"`        // pt-BR ou en: idioma das mensagens
	Muted       []string         `json:"muted"`       // IDs das conexões que não avisam
	Telegram    TelegramSettings `json:"telegram"`
	Webhook     WebhookSettings  `json:"webhook"`
	Email       EmailSettings    `json:"email"`
}

// Secrets são os segredos digitados agora; vazio mantém o que está salvo.
type Secrets struct {
	TelegramToken string `json:"telegramToken"`
	EmailPassword string `json:"emailPassword"`
}

func (c Settings) on(channel string) bool {
	switch channel {
	case Telegram:
		return c.Telegram.Enabled
	case Webhook:
		return c.Webhook.Enabled
	case Email:
		return c.Email.Enabled
	}
	return false
}

func (c Settings) channels() (out []string) {
	for _, ch := range []string{Telegram, Webhook, Email} {
		if c.on(ch) {
			out = append(out, ch)
		}
	}
	return
}

// InvalidError é um erro de preenchimento (vira 400).
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

var (
	tokenRe = regexp.MustCompile(`^\d+:[A-Za-z0-9_-]{20,}$`)
	chatRe  = regexp.MustCompile(`^(-?\d+|@[A-Za-z0-9_]{4,})$`)
)

func (c *Settings) normalize() {
	c.ServerName = clip(strings.Join(strings.Fields(c.ServerName), " "), 60)
	c.Telegram.ChatID = strings.TrimSpace(c.Telegram.ChatID)
	c.Webhook.URL = strings.TrimSpace(c.Webhook.URL)
	e := &c.Email
	e.Host, e.User, e.From = strings.TrimSpace(e.Host), strings.TrimSpace(e.User), strings.TrimSpace(e.From)
	to := []string{}
	for _, a := range e.To {
		if a = strings.TrimSpace(a); a != "" && !slices.Contains(to, a) {
			to = append(to, a)
		}
	}
	e.To = to
	if c.Muted == nil {
		c.Muted = []string{}
	}
	if c.Lang != "en" {
		c.Lang = "pt-BR"
	}
}

// check confere os canais pedidos com os segredos que valem.
func (c Settings) check(sec Secrets, channels ...string) error {
	if c.WaitMinutes < 1 || c.WaitMinutes > 1440 {
		return InvalidError("a espera deve ser de 1 a 1440 minutos")
	}
	for _, ch := range channels {
		switch ch {
		case Telegram:
			if !tokenRe.MatchString(sec.TelegramToken) {
				return InvalidError("informe o token do bot do Telegram (o que o @BotFather entrega)")
			}
			if !chatRe.MatchString(c.Telegram.ChatID) {
				return InvalidError("informe o ID do chat do Telegram")
			}
		case Webhook:
			u, err := url.Parse(c.Webhook.URL)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				return InvalidError("endereço do webhook inválido")
			}
		case Email:
			e := c.Email
			if e.Host == "" || strings.ContainsAny(e.Host, "/: \r\n") || e.Port < 1 || e.Port > 65535 {
				return InvalidError("informe o servidor e a porta do e-mail (SMTP)")
			}
			if !slices.Contains([]string{"tls", "starttls", "none"}, e.Security) {
				return InvalidError("segurança do e-mail inválida (tls, starttls ou none)")
			}
			if e.User != "" && e.Security == "none" {
				return InvalidError("com usuário e senha, use TLS ou STARTTLS: sem isso a senha viaja aberta")
			}
			if a, err := mail.ParseAddress(e.From); err != nil || a.Address != e.From {
				return InvalidError("e-mail do remetente inválido")
			}
			if len(e.To) == 0 || len(e.To) > 20 {
				return InvalidError("informe de 1 a 20 e-mails para receber")
			}
			for _, to := range e.To {
				if a, err := mail.ParseAddress(to); err != nil || a.Address != to {
					return InvalidError("e-mail de destino inválido")
				}
			}
		default:
			return InvalidError("canal inválido")
		}
	}
	return nil
}

// Last é o resultado do último envio de um canal.
type Last struct {
	At    time.Time `json:"at"`
	OK    bool      `json:"ok"`
	Error string    `json:"error,omitempty"`
}

type Service struct {
	db   *sql.DB
	box  *secret.Box
	repo *instances.Repository
	log  *slog.Logger
	http *http.Client
	api  string // endereço do Telegram (trocado nos testes)

	mu     sync.Mutex // configuração e estado
	states map[string]state
	loaded bool
	wake   chan struct{}
}

func New(db *sql.DB, box *secret.Box, repo *instances.Repository, web *http.Client, log *slog.Logger) *Service {
	return &Service{db: db, box: box, repo: repo, http: web, log: log, api: "https://api.telegram.org",
		states: map[string]state{}, wake: make(chan struct{}, 1)}
}

// ---------- configuração ----------

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	c := Settings{WaitMinutes: 5, Recovered: true, Backups: true, Health: true, Email: EmailSettings{Port: 465, Security: "tls"}}
	if _, err := s.load(ctx, settingsKey, &c); err != nil {
		return c, err
	}
	c.normalize()
	if c.ServerName == "" {
		c.ServerName = defaultName()
	}
	sec, err := s.secrets(ctx)
	c.Telegram.HasToken, c.Email.HasPassword = sec.TelegramToken != "", sec.EmailPassword != ""
	return c, err
}

// defaultName é o nome da máquina; no Docker ele é só um código, que não diz nada.
func defaultName() string {
	h, _ := os.Hostname()
	if h == "" || regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(h) {
		return "Inova Conecta Go"
	}
	return clip(h, 60)
}

func (s *Service) Save(ctx context.Context, c Settings, in Secrets) error {
	c.normalize()
	sec, err := s.merge(ctx, in)
	if err != nil {
		return err
	}
	if err := c.check(sec, c.channels()...); err != nil {
		return err
	}
	c.Telegram.HasToken, c.Email.HasPassword = false, false
	for key, value := range map[string]string{tokenKey: strings.TrimSpace(in.TelegramToken), passwordKey: in.EmailPassword} {
		if value == "" {
			continue
		}
		sealed, err := s.box.Seal(value)
		if err != nil {
			return err
		}
		if err := saveRaw(ctx, s.db, key, sealed); err != nil {
			return err
		}
	}
	if err := save(ctx, s.db, settingsKey, c); err != nil {
		return err
	}
	s.kick()
	return nil
}

// merge completa os segredos não digitados com os salvos.
func (s *Service) merge(ctx context.Context, in Secrets) (Secrets, error) {
	sec, err := s.secrets(ctx)
	if t := strings.TrimSpace(in.TelegramToken); t != "" {
		sec.TelegramToken = t
	}
	if in.EmailPassword != "" {
		sec.EmailPassword = in.EmailPassword
	}
	return sec, err
}

func (s *Service) secrets(ctx context.Context) (sec Secrets, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM ic_settings WHERE key IN ($1, $2)`, tokenKey, passwordKey)
	if err != nil {
		return sec, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return sec, err
		}
		plain, err := s.box.Open(v)
		if err != nil {
			continue // TOKEN_ENCRYPTION_KEY trocada: precisa digitar de novo
		}
		if k == tokenKey {
			sec.TelegramToken = plain
		} else {
			sec.EmailPassword = plain
		}
	}
	return sec, rows.Err()
}

func (s *Service) Last(ctx context.Context) map[string]Last {
	out := map[string]Last{}
	_, _ = s.load(ctx, lastKey, &out)
	return out
}

// Pending diz quantos avisos esperam para sair.
func (s *Service) Pending(ctx context.Context) (n int) {
	_ = s.db.QueryRowContext(ctx, `SELECT count(*) FROM ic_alert_queue`).Scan(&n)
	return
}

func (s *Service) load(ctx context.Context, key string, v any) (bool, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func saveRaw(ctx context.Context, db execer, key, value string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, value)
	return err
}

func save(ctx context.Context, db execer, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return saveRaw(ctx, db, key, string(b))
}

func (s *Service) kick() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func clip(t string, n int) string {
	r := []rune(t)
	if len(r) <= n {
		return t
	}
	return string(r[:n-1]) + "…"
}
