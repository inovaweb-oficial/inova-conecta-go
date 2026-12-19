// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

// Importação de conversas (histórico) por período.
//
// O WhatsApp só manda o histórico no PAREAMENTO, em pacotes (HistorySync), e
// quem decide quanto manda é o celular; a conexão só pede um limite em dias. Com
// o pedido gravado na conexão (POST /instance/connect com "history"), este
// arquivo:
//  1. pede ao celular o histórico do período, só no pacote de pareamento desta
//     conexão (pairingPayload; o padrão global da biblioteca não muda);
//  2. a cada pacote, filtra as mensagens do período (e grupos, se pedido),
//     monta cada uma igual à mensagem ao vivo (buildMessageData) e manda em
//     lotes de 50, em ordem de data, SÓ PELO WEBHOOK (evento HistoryMessages;
//     nunca pelo RabbitMQ);
//  3. avisa o início e o fim (evento HistoryImport) e apaga o pedido quando
//     termina. Fim = HISTORY_FULL a 100% ou 5 min sem pacote novo.
//  4. no fim, manda os nomes da agenda do celular das conversas importadas
//     (HistoryContacts): os nomes chegam depois das mensagens; de novo 2 min
//     depois, para os que demorarem mais;
//  5. cancelar (DELETE /instance/history): apaga o pedido e, se a importação
//     estiver rodando, para de mandar pacotes e avisa HistoryImport "cancelled".

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWa6"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/metrics"
	"inova-conecta-go/internal/outbound"
)

const (
	historyBatchSize = 50
	historyIdle      = 5 * time.Minute
)

type historyState struct {
	mu       sync.Mutex
	started  bool
	finished bool
	sent     int                // mensagens mandadas
	chunks   int                // pacotes recebidos
	chats    map[types.JID]bool // conversas individuais importadas (participantes de grupo não viram contato)
	timer    *time.Timer
}

// pairingPayload devolve o montador do pacote de conexão desta sessão. No
// pareamento com importação pedida, troca só as propriedades do aparelho deste
// pacote: histórico completo, limitado aos dias do período.
func (s *Session) pairingPayload(client *whatsmeow.Client) func() *waWa6.ClientPayload {
	return func() *waWa6.ClientPayload {
		payload := client.Store.GetClientPayload()
		p := s.profile.Load()
		if p == nil || p.HistoryImport == nil || payload.GetDevicePairingData() == nil {
			return payload
		}
		props := proto.Clone(store.DeviceProps).(*waCompanionReg.DeviceProps)
		props.RequireFullSync = proto.Bool(true)
		if props.HistorySyncConfig == nil {
			props.HistorySyncConfig = &waCompanionReg.DeviceProps_HistorySyncConfig{}
		}
		days := p.HistoryImport.DaysBack(time.Now())
		props.HistorySyncConfig.FullSyncDaysLimit = proto.Uint32(days)
		if raw, err := proto.Marshal(props); err == nil {
			payload.DevicePairingData.DeviceProps = raw
			s.log.Info("pareamento pedindo histórico para importar", "dias", days)
		}
		return payload
	}
}

// historyBegin avisa o início da importação (no pareamento) e liga o relógio:
// se o celular não mandar nada do período, o fim sai mesmo assim.
func (s *Session) historyBegin() {
	p := s.profile.Load()
	if p == nil || p.HistoryImport == nil {
		return
	}
	h := &s.history
	h.mu.Lock()
	if h.finished {
		*h = historyState{} // novo pedido depois de uma importação já terminada
	}
	if h.started {
		h.mu.Unlock()
		return
	}
	h.started = true
	h.resetTimerLocked(s)
	h.mu.Unlock()

	imp := p.HistoryImport
	s.log.Info("importação de conversas começou", "de", imp.From, "ate", imp.To, "grupos", imp.Groups)
	s.publishWebhookOnly("HistoryImport", map[string]any{
		"status": "started", "from": imp.From, "to": imp.To, "groups": imp.Groups,
	})
}

func (h *historyState) resetTimerLocked(s *Session) {
	if h.timer != nil {
		h.timer.Stop()
	}
	h.timer = time.AfterFunc(historyIdle, func() {
		defer s.recoverPanic("importação de conversas")
		s.finishHistory("sem pacotes novos")
	})
}

// importHistory trata um pacote do histórico.
func (s *Session) importHistory(ctx context.Context, evt *events.HistorySync) {
	p := s.profile.Load()
	client := s.getClient()
	if p == nil || p.HistoryImport == nil || client == nil || evt.Data == nil {
		return
	}
	s.historyBegin()
	h := &s.history
	h.mu.Lock()
	if h.finished {
		h.mu.Unlock()
		return
	}
	h.chunks++
	h.resetTimerLocked(s)
	h.mu.Unlock()

	if p.Settings.WebhookURL == "" {
		s.log.Warn("importação de conversas precisa da URL de webhook na conexão; pacote ignorado")
		return
	}

	items, chats := s.historyMessages(ctx, client, p.HistoryImport, evt.Data)
	h.mu.Lock()
	if h.chats == nil {
		h.chats = map[types.JID]bool{}
	}
	for c := range chats {
		h.chats[c] = true
	}
	h.mu.Unlock()
	for start := 0; start < len(items); start += historyBatchSize {
		if s.historyEnded() {
			return // cancelada no meio do pacote
		}
		end := min(start+historyBatchSize, len(items))
		s.publishWebhookOnly("HistoryMessages", map[string]any{
			"items":      items[start:end],
			"syncType":   evt.Data.GetSyncType().String(),
			"chunkOrder": evt.Data.GetChunkOrder(),
			"progress":   evt.Data.GetProgress(),
		})
	}

	h.mu.Lock()
	h.sent += len(items)
	sent := h.sent
	h.mu.Unlock()
	if len(items) > 0 {
		metrics.Add("inova_conecta_history_messages_total", uint64(len(items)))
	}
	s.log.Info("pacote do histórico", "tipo", evt.Data.GetSyncType().String(), "ordem", evt.Data.GetChunkOrder(),
		"progresso", evt.Data.GetProgress(), "mensagens_no_periodo", len(items), "total_mandado", sent)

	if evt.Data.GetSyncType() == waHistorySync.HistorySync_FULL && evt.Data.GetProgress() >= 100 {
		s.finishHistory("histórico completo recebido")
	}
}

// historyMessages filtra o pacote: só o período pedido, sem status, sem canais e
// sem grupos (a não ser que pedidos). Devolve em ordem de data (mais antiga primeiro).
func (s *Session) historyMessages(ctx context.Context, client *whatsmeow.Client, imp *instances.HistoryImport, data *waHistorySync.HistorySync) ([]messageData, map[types.JID]bool) {
	var out []messageData
	chats := map[types.JID]bool{}
	for _, conv := range data.GetConversations() {
		chat, err := types.ParseJID(conv.GetID())
		if err != nil {
			continue
		}
		if skipHistoryChat(chat) {
			continue
		}
		switch chat.Server {
		case types.BroadcastServer, types.NewsletterServer:
			continue
		case types.GroupServer:
			if !imp.Groups {
				continue
			}
		}
		for _, hm := range conv.GetMessages() {
			web := hm.GetMessage()
			if web == nil || !imp.Contains(time.Unix(int64(web.GetMessageTimestamp()), 0)) {
				continue
			}
			evt, err := client.ParseWebMessage(chat, web)
			if err != nil || evt.Message == nil {
				continue
			}
			item, ok := s.buildMessageData(ctx, evt, evt.Message)
			if !ok {
				continue
			}
			out = append(out, item)
			if chat.Server != types.GroupServer {
				chats[chat] = true
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Message.Info.Timestamp.Before(out[j].Message.Info.Timestamp)
	})
	return out, chats
}

// finishHistory avisa o fim (uma vez) e apaga o pedido: a importação vale para
// um pareamento só.
func (s *Session) finishHistory(reason string) {
	if s.endHistory("done", reason) {
		s.goSafe("nomes da importação", s.publishHistoryContacts)
		time.AfterFunc(historyNamesRetry, func() {
			defer s.recoverPanic("nomes da importação")
			if !s.isClosed() {
				s.publishHistoryContacts()
			}
		})
	}
}

// historyNamesRetry: segunda leva de nomes (a agenda pode chegar depois do fim).
const historyNamesRetry = 2 * time.Minute

// skipHistoryChat: conversas que não viram atendimento (avisos do próprio
// WhatsApp, robôs como a Meta AI).
func skipHistoryChat(chat types.JID) bool {
	switch {
	case chat.Server == types.BotServer:
		return true
	case chat.User == "0" && (chat.Server == types.DefaultUserServer || chat.Server == types.LegacyUserServer):
		return true
	}
	return false
}

// publishHistoryContacts manda (só pelo webhook) número, LID e nome de cada
// conversa individual importada, com o
// nome que o celular tem: agenda, depois o nome do perfil, depois o comercial.
// O par número/LID também vai sem nome: quem chegou só com o LID ganha o número
// (o mapa costuma chegar depois das mensagens).
func (s *Session) publishHistoryContacts() {
	client := s.getClient()
	if client == nil || client.Store == nil {
		return
	}
	s.history.mu.Lock()
	chats := make([]types.JID, 0, len(s.history.chats))
	for c := range s.history.chats {
		chats = append(chats, c)
	}
	s.history.mu.Unlock()
	if len(chats) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(s.m.ctx, time.Minute)
	defer cancel()
	type entry struct {
		Phone string `json:"phone"`
		LID   string `json:"lid"`
		Name  string `json:"name"`
	}
	var items []entry
	for _, chat := range chats {
		pn, lid := types.JID{}, types.JID{}
		if chat.Server == types.HiddenUserServer {
			lid = chat
			pn, _ = client.Store.LIDs.GetPNForLID(ctx, chat)
		} else {
			pn = chat
			lid, _ = client.Store.LIDs.GetLIDForPN(ctx, chat)
		}
		name := ""
		for _, j := range []types.JID{pn, lid} {
			if j.IsEmpty() || name != "" {
				continue
			}
			if c, err := client.Store.Contacts.GetContact(ctx, j); err == nil && c.Found {
				name = firstNonEmpty(c.FullName, c.FirstName, c.PushName, c.BusinessName)
			}
		}
		if name == "" && (pn.IsEmpty() || lid.IsEmpty()) {
			continue // sem nome e sem o par número/LID: nada a completar
		}
		items = append(items, entry{Phone: pn.User, LID: lid.User, Name: name})
	}
	for start := 0; start < len(items); start += 500 {
		end := min(start+500, len(items))
		s.publishWebhookOnly("HistoryContacts", map[string]any{"items": items[start:end]})
	}
	s.log.Info("nomes das conversas importadas mandados", "conversas", len(chats), "com_nome", len(items))
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// cancelHistory interrompe a importação (pedido do usuário). Devolve true se ela
// estava rodando; o pedido é apagado de qualquer jeito.
func (s *Session) cancelHistory() bool {
	if s.endHistory("cancelled", "cancelada") {
		return true
	}
	s.clearHistoryRequest()
	return false
}

// endHistory fecha a importação com o status do aviso ("done" ou "cancelled").
// Os lotes já mandados ficam; o que chegar depois é ignorado (finished).
func (s *Session) endHistory(status, reason string) bool {
	h := &s.history
	h.mu.Lock()
	if !h.started || h.finished {
		h.mu.Unlock()
		return false
	}
	h.finished = true
	if h.timer != nil {
		h.timer.Stop()
	}
	sent, chunks := h.sent, h.chunks
	h.mu.Unlock()

	s.log.Info("importação de conversas terminou", "motivo", reason, "mensagens", sent, "pacotes", chunks)
	s.publishWebhookOnly("HistoryImport", map[string]any{"status": status, "messages": sent, "chunks": chunks})
	s.clearHistoryRequest()
	return true
}

func (s *Session) historyEnded() bool {
	s.history.mu.Lock()
	defer s.history.mu.Unlock()
	return s.history.finished
}

// CancelHistory cancela a importação de conversas da conexão: apaga o pedido e,
// se estiver rodando, para de mandar. Devolve se ela estava rodando.
func (m *Manager) CancelHistory(ctx context.Context, id string) (bool, error) {
	if s := m.get(id); s != nil {
		return s.cancelHistory(), nil
	}
	return false, m.repo.SetHistoryImport(ctx, id, nil)
}

// clearHistoryRequest apaga o pedido no banco e na memória da sessão.
func (s *Session) clearHistoryRequest() {
	if err := s.m.repo.SetHistoryImport(s.m.ctx, s.id, nil); err != nil {
		s.log.Warn("não foi possível apagar o pedido de importação", "erro", err)
	}
	if p := s.profile.Load(); p != nil {
		next := *p
		next.HistoryImport = nil
		s.profile.Store(&next)
	}
}

// publishWebhookOnly manda o evento só para o webhook da conexão, sem olhar a
// assinatura de eventos e nunca pelo RabbitMQ (histórico é volume grande e
// pontual).
func (s *Session) publishWebhookOnly(event string, data any) {
	p := s.profile.Load()
	if p == nil || p.Settings.WebhookURL == "" || s.m.dispatcher == nil {
		return
	}
	body, err := json.Marshal(envelope{
		Event:         event,
		InstanceID:    p.ID,
		InstanceName:  p.Name,
		Tenant:        p.Tenant,
		InstanceToken: p.Token,
		Data:          data,
	})
	if err != nil {
		s.log.Error("não foi possível montar o evento", "evento", event, "erro", err)
		return
	}
	metrics.Inc("inova_conecta_events_total", "event", event)
	s.m.dispatcher.Deliver(outbound.Delivery{
		InstanceID: p.ID, Target: outbound.TargetWebhook, Destination: p.Settings.WebhookURL, Body: body,
	})
}
