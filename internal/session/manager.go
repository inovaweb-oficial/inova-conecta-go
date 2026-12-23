// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package session gerencia as conexões abertas com a whatsmeow: uma sessão por
// instância, pareamento por QR ou código, reconexão e encerramento.
package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/outbound"
)

var (
	ErrNotConnected  = errors.New("a conexão não está conectada")
	ErrNotPairing    = errors.New("a conexão não está esperando pareamento")
	ErrInvalidPhone  = errors.New("número inválido")
	errNotPaired     = errors.New("sessão sem pareamento salvo")
	errSessionClosed = errors.New("a sessão foi encerrada")
)

type Options struct {
	QRMaxCodes   int
	RestoreDelay time.Duration
	LibLogLevel  string
	DeviceName   string
	QueueNaming  string // "classic" ou "descriptive"
}

type Manager struct {
	repo      *instances.Repository
	container *sqlstore.Container
	log       *slog.Logger
	libLog    *libLogger
	opts      Options

	dispatcher *outbound.Dispatcher

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	sessions map[string]*Session
	// Tentativas de reabrir cada conexão (recovery.go) e última busca da versão do WhatsApp Web.
	retries          map[string]int
	versionCheckedAt time.Time
	paused           atomic.Bool // mudança de servidor (pause.go)
	activity         Activity    // saúde do número (health.go); nil = desligada
}

// PrepareStore cria ou atualiza as tabelas da whatsmeow (antes de restaurar um backup).
func PrepareStore(ctx context.Context, db *sql.DB, log *slog.Logger) error {
	return sqlstore.NewWithDB(db, "postgres", newLibLogger(log.With("origem", "whatsmeow"), "warn")).Upgrade(ctx)
}

func NewManager(ctx context.Context, db *sql.DB, repo *instances.Repository, dispatcher *outbound.Dispatcher, log *slog.Logger, opts Options) (*Manager, error) {
	configureDevice(opts.DeviceName)

	libLog := newLibLogger(log.With("origem", "whatsmeow"), opts.LibLogLevel)
	container := sqlstore.NewWithDB(db, "postgres", libLog.Sub("Banco"))
	if err := container.Upgrade(ctx); err != nil {
		return nil, fmt.Errorf("preparar tabelas da whatsmeow: %w", err)
	}

	mctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		repo:       repo,
		container:  container,
		log:        log,
		libLog:     libLog,
		opts:       opts,
		dispatcher: dispatcher,
		ctx:        mctx,
		cancel:     cancel,
		sessions:   map[string]*Session{},
		retries:    map[string]int{},
	}
	m.loadPaused(ctx)
	return m, nil
}

// RestoreAll reconecta, sem clique, todas as conexões pareadas que estavam ativas.
// Conexões nunca pareadas não são abertas aqui: QR só aparece quando alguém pede.
func (m *Manager) RestoreAll(ctx context.Context) {
	if err := m.repo.ResetLive(ctx); err != nil {
		m.log.Warn("não foi possível limpar o status da execução anterior", "erro", err)
	}
	if m.Paused() {
		m.log.Warn("conexões pausadas (mudança de servidor): nenhuma será aberta até retomar na aba Backup")
		return
	}
	list, err := m.repo.ListAutoConnect(ctx)
	if err != nil {
		m.log.Error("não foi possível listar as conexões salvas", "erro", err)
		return
	}
	m.log.Info("reconectando conexões salvas", "total", len(list))

	ok := 0
	for _, inst := range list {
		if ctx.Err() != nil || m.Paused() {
			return
		}
		s, created := m.getOrCreate(inst)
		if !created {
			continue
		}
		if err := s.start(inst, false); err != nil {
			m.remove(s)
			if errors.Is(err, errNotPaired) {
				s.log.Warn("chaves da sessão não encontradas; precisa parear de novo")
				_ = m.repo.ClearSession(m.ctx, inst.ID, instances.StatusLoggedOut, "chaves da sessão não encontradas")
			} else {
				s.log.Error("falha ao reconectar na subida", "erro", err)
				_ = m.repo.SetStatus(m.ctx, inst.ID, instances.StatusReconnecting, "falha ao reconectar: "+err.Error())
				m.restartLater(inst.ID, "falha ao reconectar na subida")
			}
		} else {
			ok++
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(m.opts.RestoreDelay):
		}
	}
	m.log.Info("reconexão da subida terminada", "abertas", ok, "total", len(list))
}

// ConnectResult é a resposta de Connect.
type ConnectResult struct {
	Instance instances.Instance `json:"instance"`
	// Código de pareamento (8 caracteres), quando pedido com número.
	PairingCode string `json:"pairingCode,omitempty"`
}

// Connect abre a conexão. Se a instância já foi pareada, só conecta; se não,
// inicia o pareamento por QR e, se phone vier preenchido, também gera o código.
func (m *Manager) Connect(ctx context.Context, id, phone string) (ConnectResult, error) {
	if m.Paused() {
		return ConnectResult{}, ErrPaused
	}
	inst, err := m.repo.Get(ctx, id)
	if err != nil {
		return ConnectResult{}, err
	}
	s, created := m.getOrCreate(inst)
	if !created && s.stalled() {
		// Sessão aberta mas sem conexão (caiu e ainda não voltou): o pedido
		// explícito fecha o cliente velho e abre outro do zero, em vez de não
		// fazer nada.
		s.log.Info("pedido de conexão com a sessão sem conexão; reabrindo do zero")
		m.stop(s)
		s, created = m.getOrCreate(inst)
	}
	if created {
		// Pedido explícito: volta a reconectar sozinha nas próximas subidas.
		if inst.JID != "" {
			if err := m.repo.SetPaired(ctx, id, inst.JID); err != nil {
				m.remove(s)
				return ConnectResult{}, err
			}
		}
		if err := s.start(inst, true); err != nil {
			m.remove(s)
			return ConnectResult{}, err
		}
		m.connectedOK(id) // pedido explícito: a contagem de retomadas recomeça
	}

	res := ConnectResult{}
	if phone != "" {
		code, err := s.pairPhone(ctx, phone)
		if err != nil {
			return ConnectResult{}, err
		}
		res.PairingCode = code
	}
	res.Instance, err = m.repo.Get(ctx, id)
	return res, err
}

// Disconnect para a conexão sem apagar a sessão. Ela não volta sozinha na subida.
func (m *Manager) Disconnect(ctx context.Context, id string) error {
	if _, err := m.repo.Get(ctx, id); err != nil {
		return err
	}
	if s := m.get(id); s != nil {
		// A whatsmeow não avisa desconexão pedida por nós: avisa aqui, senão quem
		// recebe os eventos (o braço) segue achando que está conectada e ignora
		// os QRs da próxima conexão.
		s.publish("Disconnected", "", types.JID{}, map[string]any{"reason": "api"})
		m.stop(s)
	}
	return m.repo.SetStopped(ctx, id, instances.StatusDisconnected, "parada pela API")
}

// Logout sai do aparelho e apaga as chaves da sessão.
func (m *Manager) Logout(ctx context.Context, id string) error {
	inst, err := m.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if s := m.get(id); s != nil {
		client := s.getClient()
		if client != nil && client.IsLoggedIn() {
			if err := client.Logout(ctx); err != nil {
				s.log.Warn("saída no servidor falhou; apagando as chaves locais", "erro", err)
			}
		}
		// Saída pedida pela API: a whatsmeow não gera LoggedOut; avisa aqui (ver Disconnect).
		s.publish("LoggedOut", "", types.JID{}, map[string]any{"Reason": "api", "OnConnect": false})
		m.stop(s)
	}
	// Garante que as chaves não fiquem para trás (ex.: conexão estava parada).
	if inst.JID != "" {
		if jid, err := types.ParseJID(inst.JID); err == nil {
			if device, err := m.container.GetDevice(ctx, jid); err == nil && device != nil {
				if err := device.Delete(ctx); err != nil {
					m.log.Warn("não foi possível apagar as chaves da sessão", "instancia", inst.Name, "erro", err)
				}
			}
		}
	}
	return m.repo.ClearSession(ctx, id, instances.StatusLoggedOut, instances.ReasonAPILogout)
}

// Delete sai do aparelho e apaga a conexão.
// Depois, descarta os eventos dela parados na fila de saída e apaga as filas
// dela no RabbitMQ (se o RabbitMQ estiver fora, a limpeza tenta de novo depois).
func (m *Manager) Delete(ctx context.Context, id string) error {
	name := id
	if inst, err := m.repo.Get(ctx, id); err == nil {
		name = inst.Name
	}
	if err := m.Logout(ctx, id); err != nil {
		return err
	}
	if err := m.repo.Delete(ctx, id); err != nil {
		return err
	}
	queues := 0
	if m.dispatcher != nil {
		queues = m.dispatcher.ForgetInstance(ctx, id)
	}
	m.log.Info("conexão apagada", "instancia", name, "id", id, "filas_apagadas", queues)
	return nil
}

// QR devolve o QR atual (vazio se não houver) e quantos já foram gerados.
func (m *Manager) QR(ctx context.Context, id string) (string, int, error) {
	inst, err := m.repo.Get(ctx, id)
	if err != nil {
		return "", 0, err
	}
	s := m.get(id)
	if s == nil {
		return "", inst.QRCount, nil
	}
	code, count := s.currentQR()
	return code, count, nil
}

// Live diz se a conexão está aberta e autenticada neste momento.
func (m *Manager) Live(id string) (connected, loggedIn bool) {
	s := m.get(id)
	if s == nil {
		return false, false
	}
	client := s.getClient()
	if client == nil {
		return false, false
	}
	return client.IsConnected(), client.IsLoggedIn()
}

// SendText envia uma mensagem de texto. "to" é o número (só dígitos) ou um JID completo.
func (m *Manager) SendText(ctx context.Context, id, to, text string) (string, time.Time, error) {
	s := m.get(id)
	if s == nil {
		return "", time.Time{}, ErrNotConnected
	}
	client := s.getClient()
	if client == nil || !client.IsLoggedIn() {
		return "", time.Time{}, ErrNotConnected
	}
	jid, err := parseRecipient(to)
	if err != nil {
		return "", time.Time{}, err
	}
	resp, err := m.SendMessage(ctx, id, jid, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		return "", time.Time{}, err
	}
	return resp.ID, resp.Timestamp, nil
}

// Shutdown desliga todas as conexões sem mexer em auto_connect: na próxima subida
// elas voltam sozinhas.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	list := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		list = append(list, s)
	}
	m.sessions = map[string]*Session{}
	m.mu.Unlock()

	for _, s := range list {
		s.close()
	}
	m.cancel()
	m.log.Info("conexões desligadas", "total", len(list))
}

func (m *Manager) get(id string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// profileFor monta o perfil de publicação (com a chave decifrada).
func (m *Manager) profileFor(ctx context.Context, inst instances.Instance) *Profile {
	token, err := m.repo.Token(ctx, inst.ID)
	if err != nil {
		m.log.Warn("não foi possível ler a chave da conexão; eventos sairão sem instanceToken", "instancia", inst.Name, "erro", err)
	}
	return &Profile{ID: inst.ID, Name: inst.Name, Tenant: inst.Tenant, Token: token, Settings: inst.Settings, HistoryImport: inst.HistoryImport}
}

// ApplyProfile recarrega nome, empresa, chave e configuração na sessão aberta
// (depois de mudar a configuração ou a chave pela API).
func (m *Manager) ApplyProfile(ctx context.Context, id string) error {
	inst, err := m.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if s := m.get(id); s != nil {
		before := s.profile.Load()
		s.profile.Store(m.profileFor(ctx, inst))
		// "Sempre online" trocado: avisa o novo estado na hora.
		if before == nil || before.Settings.AlwaysOnline != inst.Settings.AlwaysOnline {
			s.goSafe("presença", s.applyPresence)
		}
		// RabbitMQ ligado agora, eventos novos, nome ou empresa trocados: as filas
		// principais com o nome atual já ficam prontas.
		s.declareMainQueues()
	}
	return nil
}

func (m *Manager) getOrCreate(inst instances.Instance) (*Session, bool) {
	profile := m.profileFor(m.ctx, inst)
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[inst.ID]; ok {
		return s, false
	}
	s := newSession(m, inst, profile)
	m.sessions[inst.ID] = s
	return s, true
}

func (m *Manager) remove(s *Session) {
	m.mu.Lock()
	if m.sessions[s.id] == s {
		delete(m.sessions, s.id)
	}
	m.mu.Unlock()
}

// stop tira a sessão da lista e fecha o socket.
func (m *Manager) stop(s *Session) {
	m.remove(s)
	s.close()
}

func parseRecipient(to string) (types.JID, error) {
	to = strings.TrimSpace(to)
	if strings.Contains(to, "@") {
		jid, err := types.ParseJID(to)
		if err != nil {
			return types.JID{}, ErrInvalidPhone
		}
		return jid, nil
	}
	digits := onlyDigits(to)
	if len(digits) < 8 || len(digits) > 15 {
		return types.JID{}, ErrInvalidPhone
	}
	return types.NewJID(digits, types.DefaultUserServer), nil
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
