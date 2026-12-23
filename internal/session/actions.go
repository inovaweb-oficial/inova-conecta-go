// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/metrics"
)

// Client devolve o cliente da conexão, só se estiver conectado e autenticado.
func (m *Manager) Client(id string) (*whatsmeow.Client, error) {
	s := m.get(id)
	if s == nil {
		return nil, ErrNotConnected
	}
	client := s.getClient()
	if client == nil || !client.IsLoggedIn() {
		return nil, ErrNotConnected
	}
	return client, nil
}

// SendMessage envia pela conexão, publica o eco SendMessage e grava o status
// (rota /message/status).
func (m *Manager) SendMessage(ctx context.Context, id string, to types.JID, msg *waE2E.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	s := m.get(id)
	if s == nil {
		return whatsmeow.SendResponse{}, ErrNotConnected
	}
	client := s.getClient()
	if client == nil || !client.IsLoggedIn() {
		return whatsmeow.SendResponse{}, ErrNotConnected
	}
	resp, err := client.SendMessage(ctx, to, msg, extra...)
	if err != nil {
		metrics.Inc("inova_conecta_messages_sent_total", "result", "error")
		return resp, err
	}
	metrics.Inc("inova_conecta_messages_sent_total", "result", "ok")
	s.publishSent(to, resp, msg)
	counted := s.noteSent(m.ctx, to, msg)
	if err := m.repo.SaveSent(m.ctx, id, resp.ID, to.String(), "api", counted); err != nil {
		s.log.Warn("não foi possível gravar o status da mensagem enviada", "erro", err)
	}
	return resp, nil
}

// Reconnect fecha a conexão aberta (se houver) e abre de novo.
func (m *Manager) Reconnect(ctx context.Context, id string) (ConnectResult, error) {
	if s := m.get(id); s != nil {
		m.stop(s)
	}
	return m.Connect(ctx, id, "")
}

// ForceReconnect reconecta; se a conexão não tem número salvo, procura entre
// as sessões guardadas a do número informado (com ou sem o 9º dígito).
func (m *Manager) ForceReconnect(ctx context.Context, id, number string) error {
	inst, err := m.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if inst.JID == "" && number != "" {
		devices, err := m.container.GetAllDevices(ctx)
		if err != nil {
			return err
		}
		want := onlyDigits(number)
		for _, d := range devices {
			if d.ID == nil || !SameNumber(d.ID.User, want) {
				continue
			}
			if used, err := m.repo.JIDInUse(ctx, d.ID.String(), id); err != nil || used {
				continue
			}
			if err := m.repo.SetPaired(ctx, id, d.ID.String()); err != nil {
				return err
			}
			m.log.Info("sessão salva encontrada pelo número", "instancia", inst.Name)
			break
		}
	}
	_, err = m.Reconnect(ctx, id)
	return err
}

// WaitQR espera o QR aparecer (até timeout). Devolve "" se não vier.
func (m *Manager) WaitQR(ctx context.Context, id string, timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	for {
		if s := m.get(id); s != nil {
			if code, _ := s.currentQR(); code != "" {
				return code
			}
		}
		if time.Now().After(deadline) {
			return ""
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// PushName é o nome do perfil da conta conectada.
func (m *Manager) PushName(id string) string {
	if s := m.get(id); s != nil {
		if client := s.getClient(); client != nil {
			return client.Store.PushName
		}
	}
	return ""
}

// SameNumber compara números com e sem o 9º dígito brasileiro.
func SameNumber(a, b string) bool {
	a, b = onlyDigits(a), onlyDigits(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if len(a) < 12 || len(b) < 12 || !(len(a)-len(b) == 1 || len(b)-len(a) == 1) {
		return false
	}
	return a[:4] == b[:4] && a[len(a)-8:] == b[len(b)-8:]
}

// sendRejectMessage manda o texto configurado para quem ligou e teve a chamada recusada.
func (s *Session) sendRejectMessage(to types.JID, text string) {
	ctx, cancel := context.WithTimeout(s.m.ctx, 20*time.Second)
	defer cancel()
	msg := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(text)}}
	if _, err := s.m.SendMessage(ctx, s.id, to.ToNonAD(), msg); err != nil {
		s.log.Warn("não foi possível mandar a mensagem de chamada recusada", "erro", err)
	}
}

// QRMaxCodes é o limite de QR codes sem leitura por pareamento.
func (m *Manager) QRMaxCodes() int { return m.opts.QRMaxCodes }
