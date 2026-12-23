// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package alerts

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"inova-conecta-go/internal/netguard"
)

const sendTimeout = 25 * time.Second

// flush entrega a fila, um canal por vez e na ordem. Canal com falha tenta de
// novo depois, com espera crescente (até 15 minutos), por 24 horas.
func (s *Service) flush(ctx context.Context) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ic_alert_queue WHERE created_at < $1`, time.Now().Add(-keepFor)); err != nil {
		return
	}
	if s.Pending(ctx) == 0 {
		return
	}
	c, err := s.Settings(ctx)
	if err != nil {
		return
	}
	sec, err := s.secrets(ctx)
	if err != nil {
		return
	}
	for _, ch := range []string{Telegram, Webhook, Email} {
		if !c.on(ch) {
			_, _ = s.db.ExecContext(ctx, `DELETE FROM ic_alert_queue WHERE channel = $1`, ch)
			continue
		}
		for ctx.Err() == nil {
			var id int64
			var attempts int
			var raw string
			var ready bool
			if err := s.db.QueryRowContext(ctx, `SELECT id, attempts, payload, next_attempt_at <= now() FROM ic_alert_queue
				WHERE channel = $1 ORDER BY id LIMIT 1`, ch).Scan(&id, &attempts, &raw, &ready); err != nil || !ready {
				break
			}
			var m Message
			if json.Unmarshal([]byte(raw), &m) != nil {
				_, _ = s.db.ExecContext(ctx, `DELETE FROM ic_alert_queue WHERE id = $1`, id)
				continue
			}
			err := s.send(ctx, ch, c, sec, m)
			s.setLast(ctx, ch, err)
			if err != nil {
				wait := min(30*time.Second<<min(attempts, 6), 15*time.Minute)
				s.log.Warn("alerta não enviado; tento de novo", "canal", ch, "erro", err, "em", wait.String())
				_, _ = s.db.ExecContext(ctx, `UPDATE ic_alert_queue SET attempts = attempts + 1, next_attempt_at = $2 WHERE id = $1`, id, time.Now().Add(wait))
				break
			}
			s.log.Info("alerta enviado", "canal", ch, "assunto", m.Subject)
			_, _ = s.db.ExecContext(ctx, `DELETE FROM ic_alert_queue WHERE id = $1`, id)
		}
	}
}

func (s *Service) setLast(ctx context.Context, ch string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.Last(ctx)
	l := Last{At: time.Now(), OK: err == nil}
	if err != nil {
		l.Error = err.Error()
	}
	all[ch] = l
	_ = save(ctx, s.db, lastKey, all)
}

// Test manda um aviso de teste com o que está na tela, sem salvar.
func (s *Service) Test(ctx context.Context, ch string, c Settings, in Secrets) error {
	c.normalize()
	if c.ServerName == "" {
		c.ServerName = defaultName()
	}
	sec, err := s.merge(ctx, in)
	if err != nil {
		return err
	}
	if c.WaitMinutes == 0 {
		c.WaitMinutes = 5
	}
	if err := c.check(sec, ch); err != nil {
		return err
	}
	m := compose(c, "test", nil, time.Now())
	m.Items = []Item{}
	if err := s.send(ctx, ch, c, sec, m); err != nil {
		return InvalidError(err.Error())
	}
	return nil
}

func (s *Service) send(ctx context.Context, ch string, c Settings, sec Secrets, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	switch ch {
	case Telegram:
		_, err := s.telegram(ctx, sec.TelegramToken, "sendMessage", map[string]any{
			"chat_id": c.Telegram.ChatID, "text": m.Text, "link_preview_options": map[string]bool{"is_disabled": true}})
		return err
	case Webhook:
		_, err := s.post(ctx, c.Webhook.URL, m)
		return err
	case Email:
		return sendMail(ctx, c.Email, sec.EmailPassword, m)
	}
	return InvalidError("canal inválido")
}

// cleanErr tira o endereço da mensagem: ele leva o token do bot ou a chave do webhook.
func cleanErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("sem resposta a tempo")
	}
	return err
}

func (s *Service) post(ctx context.Context, to string, body any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("endereço inválido")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, cleanErr(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return out, fmt.Errorf("resposta HTTP %d", resp.StatusCode)
	}
	return out, nil
}

// ---------- Telegram ----------

func (s *Service) telegram(ctx context.Context, token, method string, body any) (json.RawMessage, error) {
	raw, err := s.post(ctx, s.api+"/bot"+token+"/"+method, body)
	var r struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	_ = json.Unmarshal(raw, &r)
	switch {
	case r.Description == "Unauthorized" || r.Description == "Not Found":
		return nil, errors.New("o Telegram não reconheceu o token do bot")
	case strings.Contains(r.Description, "chat not found"):
		return nil, errors.New("o Telegram não achou o chat: confira o ID e mande uma mensagem ao bot primeiro")
	case r.Description != "":
		return nil, errors.New("o Telegram recusou: " + clip(r.Description, 200))
	case err != nil:
		return nil, fmt.Errorf("telegram: %w", err)
	case !r.OK:
		return nil, errors.New("resposta inesperada do Telegram")
	}
	return r.Result, nil
}

// Chat é uma conversa em que o bot recebeu mensagem.
type Chat struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// Chats lista quem falou com o bot nas últimas 24 horas, para escolher o
// destino sem procurar o ID.
func (s *Service) Chats(ctx context.Context, token string) ([]Chat, error) {
	sec, err := s.merge(ctx, Secrets{TelegramToken: token})
	if err != nil {
		return nil, err
	}
	if !tokenRe.MatchString(sec.TelegramToken) {
		return nil, InvalidError("informe o token do bot do Telegram (o que o @BotFather entrega)")
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	raw, err := s.telegram(ctx, sec.TelegramToken, "getUpdates", map[string]any{"limit": 100})
	if err != nil {
		return nil, InvalidError(err.Error())
	}
	type from struct {
		Chat struct {
			ID    int64  `json:"id"`
			Type  string `json:"type"`
			Title string `json:"title"`
			First string `json:"first_name"`
			Last  string `json:"last_name"`
		} `json:"chat"`
	}
	var updates []struct {
		Message *from `json:"message"`
		Channel *from `json:"channel_post"`
		Member  *from `json:"my_chat_member"`
	}
	if err := json.Unmarshal(raw, &updates); err != nil {
		return nil, InvalidError("resposta inesperada do Telegram")
	}
	out, seen := []Chat{}, map[int64]bool{}
	for _, u := range updates {
		for _, f := range []*from{u.Message, u.Channel, u.Member} {
			if f == nil || f.Chat.ID == 0 || seen[f.Chat.ID] {
				continue
			}
			seen[f.Chat.ID] = true
			title := f.Chat.Title
			if title == "" {
				title = strings.TrimSpace(f.Chat.First + " " + f.Chat.Last)
			}
			out = append(out, Chat{ID: strconv.FormatInt(f.Chat.ID, 10), Title: title, Type: f.Chat.Type})
		}
	}
	return out, nil
}

// ---------- e-mail ----------

func mailBody(e EmailSettings, m Message) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%d.alerta@%s>\r\n",
		e.From, strings.Join(e.To, ", "), mime.QEncoding.Encode("utf-8", clean(m.Subject)), m.At.Format(time.RFC1123Z),
		time.Now().UnixNano(), e.From[strings.LastIndex(e.From, "@")+1:])
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(m.Text))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return b.Bytes()
}

// clean tira quebras de linha (cabeçalho de e-mail).
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func sendMail(ctx context.Context, e EmailSettings, password string, m Message) error {
	conn, err := netguard.Dialer().DialContext(ctx, "tcp", net.JoinHostPort(e.Host, strconv.Itoa(e.Port)))
	if err != nil {
		return fmt.Errorf("servidor de e-mail: %w", cleanErr(err))
	}
	defer conn.Close()
	if d, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(d)
	}
	conf := &tls.Config{ServerName: e.Host, MinVersion: tls.VersionTLS12}
	if e.Security == "tls" {
		tc := tls.Client(conn, conf)
		if err := tc.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("servidor de e-mail (TLS): %w", err)
		}
		conn = tc
	}
	c, err := smtp.NewClient(conn, e.Host)
	if err != nil {
		return fmt.Errorf("servidor de e-mail: %w", err)
	}
	defer c.Close()
	if e.Security == "starttls" {
		if err := c.StartTLS(conf); err != nil {
			return fmt.Errorf("servidor de e-mail (STARTTLS): %w", err)
		}
	}
	if e.User != "" {
		var auth smtp.Auth = smtp.PlainAuth("", e.User, password, e.Host)
		if _, methods := c.Extension("AUTH"); !strings.Contains(" "+methods+" ", " PLAIN ") && strings.Contains(" "+methods+" ", " LOGIN ") {
			auth = loginAuth{e.User, password}
		}
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("o servidor de e-mail recusou o usuário ou a senha: %w", err)
		}
	}
	if err := c.Mail(e.From); err != nil {
		return fmt.Errorf("o servidor de e-mail recusou o remetente: %w", err)
	}
	for _, to := range e.To {
		if err := c.Rcpt(to); err != nil {
			return fmt.Errorf("o servidor de e-mail recusou o destino: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("servidor de e-mail: %w", err)
	}
	if _, err := w.Write(mailBody(e, m)); err != nil {
		return fmt.Errorf("servidor de e-mail: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("servidor de e-mail: %w", err)
	}
	_ = c.Quit() // já aceito: erro na despedida não pode repetir o e-mail
	return nil
}

// loginAuth é o AUTH LOGIN, que alguns servidores exigem (só com TLS: ver check).
type loginAuth struct{ user, password string }

func (a loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a loginAuth) Next(ask []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(ask)), "user") {
		return []byte(a.user), nil
	}
	return []byte(a.password), nil
}
