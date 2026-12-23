// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package heartbeat guarda o e-mail de contato opcional da instalação e manda
// um sinal de vida anônimo para o servidor do projeto.
//
// O que vai no sinal: um código aleatório da instalação (gerado uma vez e
// guardado no banco), a versão e, uma vez só, o e-mail que alguém informou no
// painel. Nada de IP, nome de conexão, número ou mensagem.
//
// É sempre enviado: não há configuração para desligar (documentado no README e
// em docs/api.md). O envio roda em segundo plano: o primeiro
// 30 segundos depois que o serviço sobe, depois de hora em hora. Falha vai só
// para o log e nunca trava o sistema.
package heartbeat

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
)

// Situação do e-mail de contato.
const (
	StatePending = "pending" // ninguém respondeu ainda: o painel mostra a tela de boas-vindas
	StateSkipped = "skipped" // pulou: a tela não volta; o rodapé ainda oferece o campo
	StateSaved   = "saved"   // e-mail salvo: nada mais pede e-mail nesta instalação
)

const (
	keyInstallID = "install_id"
	keyContact   = "contact_email"
)

var (
	// ErrInvalidEmail: e-mail fora do formato.
	ErrInvalidEmail = errors.New("e-mail inválido")
	// ErrAlreadyAnswered: a tela de boas-vindas já foi respondida.
	ErrAlreadyAnswered = errors.New("a tela de boas-vindas já foi respondida")
	// ErrAlreadySaved: esta instalação já tem e-mail salvo.
	ErrAlreadySaved = errors.New("esta instalação já tem um e-mail salvo")
)

type contact struct {
	State   string    `json:"state"`
	Email   string    `json:"email,omitempty"`
	Sent    bool      `json:"sent,omitempty"` // o servidor confirmou o recebimento
	SavedAt time.Time `json:"savedAt,omitempty"`
	SentAt  time.Time `json:"sentAt,omitempty"`
}

// Status é o que o painel (com a chave global) vê.
type Status struct {
	State     string     `json:"state"`
	Email     string     `json:"email,omitempty"`
	Sent      bool       `json:"sent"`
	SentAt    *time.Time `json:"sentAt,omitempty"`
	InstallID string     `json:"installId"`
	Enabled   bool       `json:"heartbeatEnabled"` // há endereço de envio (sempre, fora dos testes)
	LastOK    *time.Time `json:"lastHeartbeat,omitempty"`
	LastError string     `json:"lastError,omitempty"`
}

// Service guarda o e-mail e manda o sinal de vida.
type Service struct {
	db      *sql.DB
	url     string
	version string
	log     *slog.Logger
	client  *http.Client

	// Tempos do envio (trocados nos testes).
	FirstDelay time.Duration
	Interval   time.Duration

	mu        sync.Mutex
	installID string
	contact   contact
	lastOK    time.Time
	lastErr   string
}

// New lê (ou cria) o código da instalação e a situação do e-mail.
func New(ctx context.Context, db *sql.DB, url, version string, client *http.Client, log *slog.Logger) (*Service, error) {
	s := &Service{
		db: db, url: strings.TrimSpace(url), version: version, log: log, client: client,
		FirstDelay: 30 * time.Second, Interval: time.Hour,
	}
	if s.client == nil {
		s.client = &http.Client{Timeout: 15 * time.Second}
	}
	id, err := s.loadOrCreateID(ctx)
	if err != nil {
		return nil, err
	}
	s.installID = id
	c, err := s.loadContact(ctx)
	if err != nil {
		return nil, err
	}
	s.contact = c
	return s, nil
}

func (s *Service) loadOrCreateID(ctx context.Context) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, keyInstallID).Scan(&id)
	if err == nil && len(id) == 36 {
		return id, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id, err = newUUID()
	if err != nil {
		return "", err
	}
	// ON CONFLICT DO NOTHING + releitura: duas réplicas subindo juntas ficam com o mesmo código.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (key) DO NOTHING`, keyInstallID, id); err != nil {
		return "", err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, keyInstallID).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) loadContact(ctx context.Context) (contact, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, keyContact).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return contact{State: StatePending}, nil
	}
	if err != nil {
		return contact{}, err
	}
	var c contact
	if json.Unmarshal([]byte(raw), &c) != nil || (c.State != StateSkipped && c.State != StateSaved) {
		return contact{State: StatePending}, nil
	}
	return c, nil
}

func (s *Service) saveContact(ctx context.Context, c contact) error {
	raw, _ := json.Marshal(c)
	_, err := s.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, keyContact, string(raw))
	return err
}

// State é a situação do e-mail (pending, skipped ou saved). Pública: sem o e-mail.
func (s *Service) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.contact.State
}

// Status devolve tudo para quem tem a chave global.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{State: s.contact.State, Email: s.contact.Email, Sent: s.contact.Sent,
		InstallID: s.installID, Enabled: s.url != "", LastError: s.lastErr}
	if !s.contact.SentAt.IsZero() {
		t := s.contact.SentAt
		st.SentAt = &t
	}
	if !s.lastOK.IsZero() {
		t := s.lastOK
		st.LastOK = &t
	}
	return st
}

// NormalizeEmail confere o formato e devolve o e-mail limpo.
func NormalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 254 {
		return "", ErrInvalidEmail
	}
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", ErrInvalidEmail
	}
	return strings.ToLower(email), nil
}

// Welcome responde a tela de boas-vindas (rota aberta, sem chave): só vale
// enquanto ninguém respondeu. email vazio = pular.
func (s *Service) Welcome(ctx context.Context, email string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.contact.State != StatePending {
		return ErrAlreadyAnswered
	}
	c := contact{State: StateSkipped}
	if strings.TrimSpace(email) != "" {
		e, err := NormalizeEmail(email)
		if err != nil {
			return err
		}
		c = contact{State: StateSaved, Email: e, SavedAt: time.Now().UTC()}
	}
	if err := s.saveContact(ctx, c); err != nil {
		return err
	}
	s.contact = c
	return nil
}

// SetEmail salva o e-mail pelo rodapé do painel (com a chave global): vale
// enquanto não há e-mail salvo e substitui o "pulou".
func (s *Service) SetEmail(ctx context.Context, email string) error {
	e, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.contact.State == StateSaved {
		return ErrAlreadySaved
	}
	c := contact{State: StateSaved, Email: e, SavedAt: time.Now().UTC()}
	if err := s.saveContact(ctx, c); err != nil {
		return err
	}
	s.contact = c
	return nil
}

// Payload é o corpo do POST enviado para o servidor do projeto.
type Payload struct {
	InstallID string `json:"installId"`
	Version   string `json:"version"`
	Email     string `json:"email,omitempty"` // só até o servidor confirmar o recebimento
	SentAt    string `json:"sentAt"`
}

// Reply é a resposta esperada do servidor (HTTP 200).
type Reply struct {
	OK            bool `json:"ok"`
	EmailReceived bool `json:"emailReceived"`
}

// Run manda o sinal de vida até ctx acabar. Sem endereço (testes), não faz nada.
func (s *Service) Run(ctx context.Context) {
	if s.url == "" {
		return
	}
	s.log.Info("sinal de vida ligado", "primeiro_envio_em", s.FirstDelay.String(), "intervalo", s.Interval.String())
	wait := s.FirstDelay
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = s.Interval
		if err := s.Beat(ctx); err != nil {
			s.log.Warn("falha no sinal de vida (tento de novo no próximo)", "erro", err)
		}
	}
}

// Beat manda um sinal de vida agora.
func (s *Service) Beat(ctx context.Context) error {
	if s.url == "" {
		return nil
	}
	s.mu.Lock()
	p := Payload{InstallID: s.installID, Version: s.version, SentAt: time.Now().UTC().Format(time.RFC3339)}
	if s.contact.State == StateSaved && !s.contact.Sent {
		p.Email = s.contact.Email
	}
	s.mu.Unlock()

	err := s.send(ctx, p)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.lastErr = err.Error()
		return err
	}
	s.lastOK, s.lastErr = time.Now().UTC(), ""
	return nil
}

func (s *Service) send(ctx context.Context, p Payload) error {
	body, _ := json.Marshal(p)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "inova-conecta-go/"+s.version)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("servidor respondeu HTTP %d", resp.StatusCode)
	}
	var r Reply
	if err := json.Unmarshal(raw, &r); err != nil || !r.OK {
		return errors.New("resposta do servidor fora do formato esperado")
	}
	if p.Email == "" || !r.EmailReceived {
		if p.Email != "" {
			s.log.Warn("o servidor não confirmou o e-mail; vai de novo no próximo sinal")
		}
		return nil
	}
	// Confirmado: grava como enviado (se o e-mail ainda for o mesmo).
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.contact.State != StateSaved || s.contact.Email != p.Email {
		return nil
	}
	c := s.contact
	c.Sent, c.SentAt = true, time.Now().UTC()
	if err := s.saveContact(context.WithoutCancel(ctx), c); err != nil {
		return fmt.Errorf("e-mail confirmado, mas não consegui gravar: %w", err)
	}
	s.contact = c
	return nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
