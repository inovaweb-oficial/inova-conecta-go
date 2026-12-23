// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"inova-conecta-go/internal/instances"
)

// Session é uma conexão aberta de uma instância.
type Session struct {
	catalog catalogAuth // acesso ao catálogo do WhatsApp (catalog.go)
	m       *Manager
	id      string
	name    string
	log     *slog.Logger

	mu       sync.Mutex
	client   *whatsmeow.Client
	closed   bool
	pairing  bool
	qrCode   string
	qrCount  int
	qrReady  chan struct{} // fechado quando o socket de pareamento está pronto (1º QR)
	readyHit bool

	profile    atomic.Pointer[Profile] // nome, empresa, chave e configuração para publicar
	groups     groupCache
	history    historyState    // importação de conversas em andamento (history.go)
	idleTimer  *time.Timer     // volta a offline depois do "digitando" (presence.go)
	pulseTimer *time.Timer     // sinal de uso do aparelho a cada 20 h (presence.go)
	ephemeral  ephemeralCache  // tempo das mensagens temporárias por conversa (ephemeral.go)
	missing    missingMessages // mensagens que chegaram sem conteúdo (missing.go)

	appStateRepairs map[appstate.WAPatchName]time.Time // último conserto por coleção (appstate.go)
}

func newSession(m *Manager, inst instances.Instance, profile *Profile) *Session {
	s := &Session{
		m:       m,
		id:      inst.ID,
		name:    inst.Name,
		qrReady: make(chan struct{}),
	}
	s.profile.Store(profile)
	s.log = slog.New(&nameHandler{next: m.log.Handler(), name: s.currentName})
	return s
}

// currentName é o nome atual da conexão (muda com ela aberta, ao renomear).
func (s *Session) currentName() string {
	if p := s.profile.Load(); p != nil {
		return p.Name
	}
	return s.name
}

// start abre o cliente. allowPairing=false (subida) nunca gera QR: se não houver
// chaves salvas, devolve errNotPaired.
func (s *Session) start(inst instances.Instance, allowPairing bool) error {
	ctx := s.m.ctx
	// Filas principais prontas antes do primeiro evento (QR ou Connected).
	s.declareMainQueues()

	var device *store.Device
	if inst.JID != "" {
		jid, err := types.ParseJID(inst.JID)
		if err == nil {
			device, err = s.m.container.GetDevice(ctx, jid)
			if err != nil {
				return err
			}
		}
	}
	if device == nil {
		if !allowPairing {
			return errNotPaired
		}
		if inst.JID != "" {
			// As chaves sumiram (ex.: saiu pelo celular com o motor desligado).
			if err := s.m.repo.ClearSession(ctx, s.id, instances.StatusCreated, ""); err != nil {
				return err
			}
		}
		device = s.m.container.NewDevice()
	}

	client := whatsmeow.NewClient(device, s.m.libLog.forSession(s.currentName, s.catalog.onNode))
	// Proxy da conexão (opcional): vale para o websocket e para as mídias.
	if addr, err := s.m.repo.ProxyURL(ctx, s.id); err != nil {
		return err
	} else if addr != "" {
		if err := client.SetProxyAddress(addr); err != nil {
			return fmt.Errorf("proxy inválido: %w", err)
		}
		s.log.Info("conexão usando proxy")
	}
	// Reconexão da própria biblioteca: espera crescente e reconexão forçada após
	// 3 min de keepalive falhando (evita conexão "zumbi").
	client.EnableAutoReconnect = true
	client.InitialAutoReconnect = true
	// Mensagem que não deu para decifrar (comum na primeira de um contato novo):
	// se o remetente não reenviar em ~5 s, pede a cópia ao celular da conta.
	client.AutomaticMessageRerequestFromPhone = true
	client.AutoReconnectHook = func(err error) bool {
		if s.isClosed() {
			return false
		}
		s.log.Warn("reconexão falhou; tentando de novo", "erro", err)
		return true
	}
	// Ack síncrono: o servidor só recebe o "recebido" depois que o evento foi
	// publicado (ou guardado na fila de saída). Se o processo cair antes, o
	// servidor manda a mensagem de novo na reconexão: nada se perde.
	client.SynchronousAck = true
	// Pareamento com importação de conversas: pede ao celular o histórico do
	// período (só no pacote de pareamento desta conexão; ver history.go).
	client.GetClientPayload = s.pairingPayload(client)
	client.AddEventHandler(s.handleEvent)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errSessionClosed
	}
	s.client = client
	s.mu.Unlock()

	if device.ID == nil {
		return s.startPairingRound()
	}
	_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusConnecting, "")
	if err := client.Connect(); err != nil {
		return err
	}
	if s.isClosed() {
		// Fechada enquanto conectava (ex.: apagada): não deixa o socket aberto.
		client.Disconnect()
		return errSessionClosed
	}
	return nil
}

// stalled diz se a sessão está aberta mas sem conexão (fora do pareamento).
func (s *Session) stalled() bool {
	s.mu.Lock()
	closed, pairing, client := s.closed, s.pairing, s.client
	s.mu.Unlock()
	return !closed && !pairing && client != nil && !client.IsConnected()
}

// startPairingRound abre uma rodada de QR codes (a whatsmeow manda ~6 e depois
// encerra o socket). O total é contado entre rodadas: passou do limite, acabou.
func (s *Session) startPairingRound() error {
	client := s.getClient()
	if client == nil {
		return ErrNotConnected
	}
	s.mu.Lock()
	if s.closed {
		// Encerrada no meio (apagada, parada, limite de QR): não abre socket novo,
		// senão sobra um cliente "zumbi" gerando QR por conta própria.
		s.mu.Unlock()
		return errSessionClosed
	}
	s.pairing = true
	s.mu.Unlock()

	ch, err := client.GetQRChannel(s.m.ctx)
	if err != nil {
		return err
	}
	if err := client.Connect(); err != nil {
		return err
	}
	if s.isClosed() {
		// Fechada enquanto o socket abria: fecha este também.
		client.Disconnect()
		return errSessionClosed
	}
	_ = s.m.repo.SetStatus(s.m.ctx, s.id, instances.StatusConnecting, "")
	s.goSafe("QR", func() { s.consumeQR(ch) })
	return nil
}

func (s *Session) consumeQR(ch <-chan whatsmeow.QRChannelItem) {
	max := s.m.opts.QRMaxCodes
	for item := range ch {
		if s.isClosed() {
			return
		}
		switch item.Event {
		case whatsmeow.QRChannelEventCode:
			n := s.registerQR(item.Code)
			if n > max {
				s.expireQR()
				return
			}
			_ = s.m.repo.SetQR(s.m.ctx, s.id, n)
			s.log.Info("QR code gerado", "numero", n, "limite", max)
			s.publishQR(item.Code, n)

		case whatsmeow.QRChannelSuccess.Event:
			s.log.Info("QR lido; finalizando o pareamento")
			return

		case whatsmeow.QRChannelTimeout.Event:
			if _, n := s.currentQR(); n >= max {
				s.expireQR()
				return
			}
			s.log.Info("rodada de QR terminou sem leitura; abrindo outra")
			if err := s.startPairingRound(); errors.Is(err, errSessionClosed) {
				return
			} else if err != nil {
				s.log.Error("não foi possível abrir nova rodada de QR", "erro", err)
				s.m.stop(s)
				_ = s.m.repo.SetStopped(s.m.ctx, s.id, instances.StatusDisconnected, "falha no pareamento: "+err.Error())
			}
			return

		case whatsmeow.QRChannelEventPasskeyRequest, whatsmeow.QRChannelEventPasskeyResponse:
			s.log.Warn("pareamento por passkey ainda não é suportado", "evento", item.Event)

		default:
			reason := item.Event
			if item.Error != nil {
				reason += ": " + item.Error.Error()
			}
			s.log.Warn("pareamento interrompido", "motivo", reason)
			s.m.stop(s)
			_ = s.m.repo.SetStopped(s.m.ctx, s.id, instances.StatusDisconnected, "pareamento interrompido: "+reason)
			return
		}
	}
}

// expireQR encerra de vez: fecha o socket, esquece a sessão não pareada e não
// tenta de novo. Só volta com um novo pedido de conexão.
func (s *Session) expireQR() {
	s.log.Warn("limite de QR sem leitura atingido; sessão encerrada", "limite", s.m.opts.QRMaxCodes)
	_, n := s.currentQR()
	s.publish("QRTimeout", "", types.JID{}, map[string]any{"count": n, "maxCount": s.m.opts.QRMaxCodes, "reason": "limite de QR sem leitura"})
	s.m.stop(s)
	_ = s.m.repo.ClearSession(s.m.ctx, s.id, instances.StatusQRExpired, "limite de QR sem leitura")
}

// pairPhone gera o código de 8 caracteres para parear digitando no celular.
func (s *Session) pairPhone(ctx context.Context, phone string) (string, error) {
	s.mu.Lock()
	pairing, ready := s.pairing, s.qrReady
	s.mu.Unlock()
	if !pairing {
		return "", ErrNotPairing
	}
	digits := onlyDigits(phone)
	if len(digits) < 8 || len(digits) > 15 {
		return "", ErrInvalidPhone
	}
	// A biblioteca pede que o socket esteja pronto: esperamos o 1º QR.
	select {
	case <-ready:
	case <-time.After(20 * time.Second):
		return "", errors.New("o servidor não respondeu a tempo para gerar o código")
	case <-ctx.Done():
		return "", ctx.Err()
	}
	client := s.getClient()
	if client == nil {
		return "", ErrNotConnected
	}
	return client.PairPhone(ctx, digits, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
}

// publishQR publica o QR no formato que o braço lê: imagem PNG em data URI + texto.
func (s *Session) publishQR(code string, count int) {
	data := map[string]any{"code": code, "count": count, "maxCount": s.m.opts.QRMaxCodes}
	if png, err := qrcode.Encode(code, qrcode.Medium, 256); err == nil {
		data["qrcode"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	s.publish("QRCode", "", types.JID{}, data)
}

func (s *Session) handleEvent(raw any) {
	if s.isClosed() {
		return
	}
	if evt, ok := raw.(*events.Message); ok {
		s.onRecovered(evt)
	}
	// Primeiro publica (antes de qualquer encerramento abaixo).
	s.forward(raw)

	ctx := s.m.ctx
	switch evt := raw.(type) {
	case *events.PairSuccess:
		s.mu.Lock()
		s.pairing, s.qrCode = false, ""
		s.mu.Unlock()
		s.log.Info("pareada", "numero", evt.ID.User, "plataforma", evt.Platform)
		if err := s.m.repo.SetPaired(ctx, s.id, evt.ID.String()); err != nil {
			s.log.Error("não foi possível gravar o pareamento", "erro", err)
		}

	case *events.Connected:
		s.log.Info("conectada")
		_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusConnected, "")
		s.m.connectedOK(s.id)
		// "Sempre online" ligado: online. Desligado: avisa offline, senão o
		// servidor mantém o último estado e o celular fica sem notificações.
		s.goSafe("presença", s.applyPresence)
		s.schedulePulse()

	case *events.Disconnected:
		if s.isPairing() {
			return // o canal de QR cuida disso
		}
		s.log.Warn("conexão caiu; a biblioteca vai reconectar")
		_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusReconnecting, "")

	case *events.KeepAliveTimeout:
		s.log.Warn("servidor sem responder ao keepalive", "falhas", evt.ErrorCount, "ultimo_ok", evt.LastSuccess)

	case *events.UndecryptableMessage:
		s.onUndecryptable(evt)

	case *events.AppStateSyncError:
		s.onAppStateError(evt)

	case *events.AppStateSyncComplete:
		if evt.Recovery {
			s.log.Info("ajustes das conversas refeitos com a cópia do celular", "colecao", string(evt.Name))
		}

	case *events.KeepAliveRestored:
		s.log.Info("keepalive voltou ao normal")

	case *events.LoggedOut:
		// A whatsmeow já apagou as chaves.
		s.log.Warn("sessão encerrada pelo celular", "motivo", evt.Reason.String())
		s.goSafe("saída", func() {
			s.m.stop(s)
			_ = s.m.repo.ClearSession(ctx, s.id, instances.StatusLoggedOut, "saiu pelo celular: "+evt.Reason.String())
		})

	case *events.StreamReplaced:
		// Outra conexão abriu com as mesmas chaves. Não briga com ela.
		s.log.Warn("outra conexão abriu com a mesma sessão; esta foi parada")
		s.goSafe("substituída", func() {
			s.m.stop(s)
			_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusReplaced, "outra conexão abriu com a mesma sessão")
		})

	case *events.TemporaryBan:
		s.log.Warn("conta com bloqueio temporário", "detalhe", evt.String())
		s.goSafe("bloqueio", func() {
			s.m.stop(s)
			_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusBanned, evt.String())
		})

	case *events.ClientOutdated:
		// O WhatsApp aposentou a versão do cliente (405). Busca a versão atual do
		// WhatsApp Web, passa a usá-la e reabre a conexão (sem novo QR).
		s.log.Error("o servidor recusou a versão do cliente; buscando a versão atual")
		s.goSafe("versão", func() {
			s.m.stop(s)
			_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusReconnecting, "versão do cliente desatualizada; atualizando")
			s.m.refreshWAVersion()
			s.m.restartLater(s.id, "versão do cliente desatualizada")
		})

	case *events.ConnectFailure:
		// Recusa que a biblioteca não reconecta sozinha: fecha o cliente inteiro
		// e reabre do zero depois de uma espera (recovery.go).
		s.log.Warn("servidor recusou a conexão", "motivo", evt.Reason.String(), "mensagem", evt.Message)
		pairing := s.isPairing()
		s.goSafe("recusa", func() {
			s.m.stop(s)
			if pairing {
				_ = s.m.repo.SetStopped(ctx, s.id, instances.StatusDisconnected, "recusada no pareamento: "+evt.Reason.String())
				return
			}
			_ = s.m.repo.SetStatus(ctx, s.id, instances.StatusReconnecting, "recusada: "+evt.Reason.String())
			s.m.restartLater(s.id, "recusada: "+evt.Reason.String())
		})

	case *events.Message:
		// Fase 2: publicar no RabbitMQ/webhook. Por enquanto só registra (sem conteúdo).
		s.log.Debug("mensagem recebida", "id", evt.Info.ID, "conversa", evt.Info.Chat.String(), "de_mim", evt.Info.IsFromMe)
	}
}

func (s *Session) registerQR(code string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.qrCount++
	s.qrCode = code
	if !s.readyHit {
		s.readyHit = true
		close(s.qrReady)
	}
	return s.qrCount
}

func (s *Session) currentQR() (string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.qrCode, s.qrCount
}

func (s *Session) getClient() *whatsmeow.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client
}

func (s *Session) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *Session) isPairing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pairing
}

// close marca a sessão como encerrada e fecha o socket. Pode ser chamada mais de uma vez.
func (s *Session) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.pairing = false
	s.qrCode = ""
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	if s.pulseTimer != nil {
		s.pulseTimer.Stop()
	}
	client := s.client
	s.mu.Unlock()

	if client != nil {
		client.RemoveEventHandlers()
		client.Disconnect()
	}
}
