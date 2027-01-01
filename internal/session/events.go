// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// identity é o objeto "LID + número" de cada evento (docs/pt-BR/eventos.md, seção 3).
type identity struct {
	Chat   *party `json:"chat,omitempty"`
	Sender *party `json:"sender,omitempty"`
}

// messageData é o "data" do evento Message: o evento da whatsmeow + extras.
type messageData struct {
	*events.Message
	GroupData *types.GroupInfo `json:"groupData,omitempty"`
	Quoted    *quotedData      `json:"quoted,omitempty"`
	IsQuoted  bool             `json:"isQuoted,omitempty"`
	Identity  identity         `json:"identity"`
	// PollVote é o voto de enquete decifrado (só em pollUpdateMessage).
	PollVote *pollVoteData `json:"pollVote,omitempty"`
}

type quotedData struct {
	StanzaID      string         `json:"stanzaID"`
	QuotedMessage *waE2E.Message `json:"quotedMessage"`
}

type receiptData struct {
	*events.Receipt
	Identity identity `json:"identity"`
}

// viewOnceData é o "data" do evento ViewOnce: só quem mandou, onde e quando.
type viewOnceData struct {
	Info      types.MessageInfo
	GroupData *types.GroupInfo `json:"groupData,omitempty"`
	Identity  identity         `json:"identity"`
}

// forward publica os eventos da whatsmeow que fazem parte do contrato.
// O ciclo de vida da conexão (status no banco) é tratado em handleEvent.
func (s *Session) forward(raw any) {
	ctx := s.m.ctx
	switch evt := raw.(type) {
	case *events.Message:
		s.handleMessage(ctx, evt)

	case *events.Receipt:
		var state string
		switch evt.Type {
		case types.ReceiptTypeDelivered:
			state = "Delivered"
		case types.ReceiptTypeRead:
			state = "Read"
		case types.ReceiptTypeReadSelf:
			state = "ReadSelf"
		default:
			return // outros tipos não são publicados (igual à Evolution Go)
		}
		chat := s.resolve(ctx, evt.Chat, evt.RecipientAlt)
		sender := s.resolve(ctx, evt.Sender, evt.SenderAlt)
		s.publish("Receipt", state, evt.Chat, receiptData{Receipt: evt, Identity: identity{Chat: &chat, Sender: &sender}})
		if state == "Delivered" || state == "Read" {
			ids := append([]string(nil), evt.MessageIDs...)
			s.goSafe("status das mensagens", func() {
				missing, err := s.m.repo.UpdateStatus(s.m.ctx, s.id, ids, state, evt.Timestamp)
				// O recibo pode chegar antes de o envio terminar de gravar: tenta mais uma vez.
				if len(missing) > 0 && err == nil && !evt.IsGroup {
					select {
					case <-s.m.ctx.Done():
						return
					case <-time.After(3 * time.Second):
					}
					_, err = s.m.repo.UpdateStatus(s.m.ctx, s.id, missing, state, evt.Timestamp)
				}
				if err != nil {
					s.log.Warn("não foi possível atualizar o status das mensagens", "erro", err)
				}
			})
		}

	case *events.UndecryptableMessage:
		// Visualização única: o WhatsApp não entrega o conteúdo aos aparelhos
		// conectados, só avisa que chegou. Sai o aviso, sem o conteúdo.
		if !isViewOnceNotice(evt) {
			return
		}
		info := evt.Info
		data := viewOnceData{Identity: s.identityOf(ctx, info)}
		if info.IsGroup {
			data.GroupData = s.groupInfo(ctx, info.Chat)
		}
		swapLID(&info)
		data.Info = info
		s.publish("ViewOnce", "", evt.Info.Chat, data)

	case *events.ChatPresence:
		chat := s.resolve(ctx, evt.Chat, types.JID{})
		sender := s.resolve(ctx, evt.Sender, evt.SenderAlt)
		s.publish("ChatPresence", "", evt.Chat, withIdentity(evt, identity{Chat: &chat, Sender: &sender}))

	case *events.Presence:
		s.publish("Presence", "", types.JID{}, withIdentity(evt, map[string]party{"from": s.resolve(ctx, evt.From, types.JID{})}))

	case *events.PushName:
		s.publish("PushName", "", types.JID{}, withIdentity(evt, map[string]party{"jid": s.resolve(ctx, evt.JID, evt.JIDAlt)}))

	case *events.Picture:
		if !evt.JID.IsEmpty() && evt.JID.Server == types.GroupServer {
			s.invalidateGroup(evt.JID)
		}
		s.publish("Picture", "", types.JID{}, withIdentity(evt, map[string]party{
			"jid": s.resolve(ctx, evt.JID, types.JID{}), "author": s.resolve(ctx, evt.Author, types.JID{}),
		}))

	case *events.Contact:
		s.publish("Contact", "", types.JID{}, withIdentity(evt, map[string]party{"jid": s.resolve(ctx, evt.JID, types.JID{})}))

	case *events.Archive:
		s.publish("Archive", "", evt.JID, withIdentity(evt, map[string]party{"jid": s.resolve(ctx, evt.JID, types.JID{})}))

	case *events.GroupInfo:
		s.invalidateGroup(evt.JID)
		s.publish("GroupInfo", "", evt.JID, withIdentity(evt, map[string]any{
			"sender":  s.resolvePtr(ctx, evt.Sender, evt.SenderPN),
			"join":    s.resolveList(ctx, evt.Join),
			"leave":   s.resolveList(ctx, evt.Leave),
			"promote": s.resolveList(ctx, evt.Promote),
			"demote":  s.resolveList(ctx, evt.Demote),
		}))

	case *events.JoinedGroup:
		s.invalidateGroup(evt.JID)
		s.publish("JoinedGroup", "", evt.JID, withIdentity(evt, map[string]party{"sender": s.resolvePtr(ctx, evt.Sender, evt.SenderPN)}))

	case *events.HistorySync:
		if p := s.profile.Load(); p != nil && p.HistoryImport != nil {
			// Importação de conversas: só as mensagens do período, pelo webhook (history.go).
			s.importHistory(ctx, evt)
		}
		// Sem importação pedida, o pacote bruto não sai: ninguém usa e o volume é
		// grande (o antigo evento HISTORY_SYNC foi retirado).

	case *events.CallOffer:
		s.publishCall(ctx, "CallOffer", evt, evt.BasicCallMeta)
		if p := s.profile.Load(); p != nil && p.Settings.RejectCall {
			msg := p.Settings.MsgRejectCall
			s.goSafe("recusar chamada", func() {
				s.rejectCall(evt.From, evt.CallID)
				if msg != "" {
					s.sendRejectMessage(evt.From, msg)
				}
			})
		}
	case *events.CallAccept:
		s.publishCall(ctx, "CallAccept", evt, evt.BasicCallMeta)
	case *events.CallTerminate:
		s.publishCall(ctx, "CallTerminate", evt, evt.BasicCallMeta)
	case *events.CallOfferNotice:
		s.publishCall(ctx, "CallOfferNotice", evt, evt.BasicCallMeta)
	case *events.CallRelayLatency:
		s.publishCall(ctx, "CallRelayLatency", evt, evt.BasicCallMeta)

	case *events.OfflineSyncCompleted:
		s.publish("OfflineSyncCompleted", "", types.JID{}, evt)
	case *events.KeepAliveTimeout:
		s.publish("KeepAliveTimeout", "", types.JID{}, evt)
	case *events.KeepAliveRestored:
		s.publish("KeepAliveRestored", "", types.JID{}, evt)
	case *events.ConnectFailure:
		s.publish("ConnectFailure", "", types.JID{}, evt)
	case *events.TemporaryBan:
		s.publish("TemporaryBan", "", types.JID{}, evt)
	case *events.LoggedOut:
		s.publish("LoggedOut", "", types.JID{}, evt)
	case *events.Disconnected:
		if !s.isPairing() {
			s.publish("Disconnected", "", types.JID{}, map[string]any{})
		}

	case *events.PairSuccess:
		me := party{Phone: evt.ID.ToNonAD().String()}
		if !evt.LID.IsEmpty() {
			me.LID = evt.LID.ToNonAD().String()
		}
		s.publish("PairSuccess", "", types.JID{}, withIdentity(evt, map[string]party{"me": me}))
		// Importação de conversas pedida: avisa o início e espera o histórico.
		s.historyBegin()

	case *events.Connected:
		client := s.getClient()
		data := map[string]any{"status": "open", "identity": map[string]party{"me": s.me()}}
		if client != nil && client.Store.ID != nil {
			data["jid"] = client.Store.ID.String()
			data["pushName"] = client.Store.PushName
		}
		s.publish("Connected", "", types.JID{}, data)

	case *events.LabelEdit:
		s.publish("LabelEdit", "", types.JID{}, evt)
	case *events.LabelAssociationChat:
		s.publish("LabelAssociationChat", "", evt.JID, evt)
	case *events.LabelAssociationMessage:
		s.publish("LabelAssociationMessage", "", evt.JID, evt)
	case *events.NewsletterJoin:
		s.publish("NewsletterJoin", "", types.JID{}, evt)
	case *events.NewsletterLeave:
		s.publish("NewsletterLeave", "", types.JID{}, evt)
	}
}

// isViewOnceNotice diz se é o aviso de uma mensagem de visualização única que
// ficou só no celular. Status (stories) não entra.
func isViewOnceNotice(evt *events.UndecryptableMessage) bool {
	return evt.IsUnavailable && evt.UnavailableType == events.UnavailableTypeViewOnce &&
		evt.Info.Chat.Server != types.BroadcastServer
}

// identityOf calcula a identidade LID + número da conversa e de quem mandou, com
// os endereços originais (antes do swapLID).
func (s *Session) identityOf(ctx context.Context, info types.MessageInfo) identity {
	var id identity
	if info.IsFromMe {
		chat := s.resolve(ctx, info.Chat, info.RecipientAlt)
		me := s.me()
		id = identity{Chat: &chat, Sender: &me}
	} else {
		sender := s.resolve(ctx, info.Sender, info.SenderAlt)
		chat := s.resolve(ctx, info.Chat, types.JID{})
		if info.Chat.User == info.Sender.User && info.Chat.Server == info.Sender.Server {
			chat = sender
		}
		id = identity{Chat: &chat, Sender: &sender}
	}
	if info.IsGroup {
		id.Chat = &party{}
	}
	return id
}

func (s *Session) publishCall(ctx context.Context, name string, evt any, meta types.BasicCallMeta) {
	s.publish(name, "", types.JID{}, withIdentity(evt, map[string]party{
		"from":    s.resolve(ctx, meta.From, types.JID{}),
		"creator": s.resolve(ctx, meta.CallCreator, meta.CallCreatorAlt),
	}))
}

func (s *Session) handleMessage(ctx context.Context, evt *events.Message) {
	msg := evt.Message
	if msg == nil {
		return
	}
	s.noteActivity(ctx, evt.Info, msg)
	// Story postado ou apagado pelo celular: evento próprio, com assinatura
	// própria (STORY), para não virar conversa em quem só espera mensagens.
	if isOwnStory(evt.Info, msg) {
		if data, ok := s.buildMessageData(ctx, evt, msg); ok {
			s.publish("Story", "", evt.Info.Chat, data)
		}
	}
	// Status com "ignorar status" ligado: não monta nada (só a
	// whatsmeow confirma o recebimento, sem atraso).
	if p := s.profile.Load(); p != nil && p.Settings.IgnoreStatus && evt.Info.Chat.Server == types.BroadcastServer {
		return
	}
	client := s.getClient()
	fixDeviceSentChat(client, &evt.Info)

	// Edição chega criptografada: decifra e publica no formato que o braço lê
	// (protocolMessage tipo MESSAGE_EDIT com editedMessage).
	if sem := msg.GetSecretEncryptedMessage(); sem != nil && sem.GetSecretEncType() == waE2E.SecretEncryptedMessage_MESSAGE_EDIT && client != nil {
		dec, err := client.DecryptSecretEncryptedMessage(ctx, evt)
		if err != nil {
			s.log.Warn("não foi possível decifrar a edição", "id", evt.Info.ID, "erro", err)
		} else {
			msg = editAsProtocol(dec, sem.GetTargetMessageKey(), msg.GetMessageContextInfo(), evt.Info.Timestamp.UnixMilli())
		}
	}
	data, ok := s.buildMessageData(ctx, evt, msg)
	if !ok {
		return
	}
	// Enquete criada (pelo celular, pela API em outro aparelho ou por outra
	// pessoa): guarda as opções; voto: decifra e traduz (campo pollVote).
	s.rememberPoll(evt.Info.ID, msg)
	data.PollVote = s.decodePollVote(ctx, client, evt)
	// Tempo das mensagens temporárias da conversa (endereço original e o número).
	s.learnEphemeral(msg, evt.Info.Chat, data.Message.Info.Chat)
	s.publish("Message", "", evt.Info.Chat, data)

	info := data.Message.Info
	if click := buttonClickOf(&info, msg); click != nil {
		click["identity"] = data.Identity
		s.publish("ButtonClick", "", evt.Info.Chat, click)
	}

	if p := s.profile.Load(); p != nil && p.Settings.ReadMessages && !evt.Info.IsFromMe {
		read := evt.Info
		s.goSafe("marcar como lida", func() { s.markRead(read) })
	}
}

// buildMessageData monta o "data" do evento Message (identidade LID + número,
// troca LID → número, sem miniaturas, grupo e citação). Usada pela mensagem ao
// vivo e pela importação de conversas, para as duas saírem iguais.
func (s *Session) buildMessageData(ctx context.Context, evt *events.Message, msg *waE2E.Message) (messageData, bool) {
	if !publishable(msg) {
		return messageData{}, false
	}

	// Identidade calculada com os endereços originais (antes da troca abaixo).
	info := evt.Info
	id := s.identityOf(ctx, info)

	swapLID(&info)
	out := *evt
	out.Info = info
	out.Message = withLegacyResponse(stripThumbnails(msg))
	out.RawMessage = nil
	out.SourceWebMsg = nil

	data := messageData{Message: &out, Identity: id}
	if info.IsGroup {
		data.GroupData = s.groupInfo(ctx, evt.Info.Chat)
	}
	if q := quotedOf(msg); q != nil {
		data.Quoted, data.IsQuoted = q, true
	}
	return data, true
}

// onlyHousekeeping diz se a mensagem só tem "manutenção" e nenhum conteúdo:
// distribuição de chave do grupo (chega como mensagem separada, com o mesmo ID
// da mensagem de verdade), sincronização de figurinha ou resposta criptografada
// de evento. A Evolution Go descarta esses casos; publicar criaria mensagem
// vazia no ticket.
func onlyHousekeeping(msg *waE2E.Message) bool {
	if msg.GetSenderKeyDistributionMessage() == nil && msg.GetStickerSyncRmrMessage() == nil && msg.GetEncEventResponseMessage() == nil {
		return false
	}
	rest := proto.Clone(msg).(*waE2E.Message)
	rest.SenderKeyDistributionMessage = nil
	rest.StickerSyncRmrMessage = nil
	rest.EncEventResponseMessage = nil
	rest.MessageContextInfo = nil
	return proto.Size(rest) == 0
}

// publishable segue o que a Evolution Go publica: protocolMessage só de
// apagar (com alvo), editar e mensagens temporárias.
func publishable(msg *waE2E.Message) bool {
	if onlyHousekeeping(msg) {
		return false
	}
	pm := msg.GetProtocolMessage()
	if pm == nil {
		return true
	}
	switch pm.GetType() {
	case waE2E.ProtocolMessage_REVOKE:
		return pm.GetKey() != nil
	case waE2E.ProtocolMessage_MESSAGE_EDIT, waE2E.ProtocolMessage_EPHEMERAL_SETTING:
		return true
	}
	return false
}

// swapLID mantém o formato da Evolution Go: se o remetente veio como LID e o
// alternativo é o número, Sender vira o número e SenderAlt o LID (e Chat, se
// era o LID, vira o número). Diferença proposital: em mensagem enviada pela
// própria conta (IsFromMe) o Chat não é trocado, porque ali o Sender é a
// própria conta e o Chat ficaria com o número errado.
func swapLID(info *types.MessageInfo) {
	if info.Sender.Server == types.HiddenUserServer && info.SenderAlt.Server == types.DefaultUserServer {
		pn, lid := info.SenderAlt.ToNonAD(), info.Sender.ToNonAD()
		info.Sender, info.SenderAlt = pn, lid
		if !info.IsFromMe && info.Chat.Server == types.HiddenUserServer {
			info.Chat = pn
		}
		return
	}
	info.Sender = info.Sender.ToNonAD()
	info.SenderAlt = info.SenderAlt.ToNonAD()
}

// stripThumbnails tira as miniaturas de imagem, vídeo e documento (peso); o
// braço baixa a mídia inteira pelo mediaKey + directPath.
func stripThumbnails(msg *waE2E.Message) *waE2E.Message {
	if msg.GetImageMessage().GetJPEGThumbnail() == nil &&
		msg.GetVideoMessage().GetJPEGThumbnail() == nil &&
		msg.GetPtvMessage().GetJPEGThumbnail() == nil &&
		msg.GetDocumentMessage().GetJPEGThumbnail() == nil {
		return msg
	}
	c := proto.Clone(msg).(*waE2E.Message)
	if c.ImageMessage != nil {
		c.ImageMessage.JPEGThumbnail = nil
	}
	if c.VideoMessage != nil {
		c.VideoMessage.JPEGThumbnail = nil
	}
	if c.PtvMessage != nil {
		c.PtvMessage.JPEGThumbnail = nil
	}
	if c.DocumentMessage != nil {
		c.DocumentMessage.JPEGThumbnail = nil
	}
	return c
}

func quotedOf(msg *waE2E.Message) *quotedData {
	var ci *waE2E.ContextInfo
	switch {
	case msg.GetExtendedTextMessage() != nil:
		ci = msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		ci = msg.GetImageMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		ci = msg.GetAudioMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		ci = msg.GetDocumentMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		ci = msg.GetVideoMessage().GetContextInfo()
	case msg.GetPtvMessage() != nil:
		ci = msg.GetPtvMessage().GetContextInfo()
	}
	if ci.GetStanzaID() == "" || ci.GetQuotedMessage() == nil {
		return nil
	}
	return &quotedData{StanzaID: ci.GetStanzaID(), QuotedMessage: ci.GetQuotedMessage()}
}

// withLegacyResponse: o toque num botão/lista de fluxo nativo chega como
// interactiveResponseMessage, que o braço não lê. Junta à mensagem o equivalente
// antigo (buttonsResponseMessage ou listResponseMessage), que ele já lê, sem
// tirar o original. No botão, o texto escolhido vai também em conversation.
func withLegacyResponse(msg *waE2E.Message) *waE2E.Message {
	// O iPhone responde o botão quick_reply no formato antigo; o texto escolhido
	// fica no "oneof" (JSON aninhado) e o braço não acha: copia para conversation.
	if b := msg.GetButtonsResponseMessage(); b != nil && msg.Conversation == nil {
		if text := b.GetSelectedDisplayText(); text != "" {
			out := proto.Clone(msg).(*waE2E.Message)
			out.Conversation = proto.String(text)
			return out
		}
		return msg
	}
	r := msg.GetInteractiveResponseMessage()
	nf := r.GetNativeFlowResponseMessage()
	if nf == nil || msg.ButtonsResponseMessage != nil || msg.ListResponseMessage != nil {
		return msg
	}
	var params map[string]any
	_ = json.Unmarshal([]byte(nf.GetParamsJSON()), &params)
	str := func(k string) string { v, _ := params[k].(string); return v }
	id, text := str("id"), r.GetBody().GetText()
	if id == "" && text == "" {
		return msg
	}
	out := proto.Clone(msg).(*waE2E.Message)
	ci := r.GetContextInfo()
	if nf.GetName() == "single_select" || str("title") != "" {
		title := firstText(str("title"), text)
		out.ListResponseMessage = &waE2E.ListResponseMessage{
			Title: proto.String(title), ListType: waE2E.ListResponseMessage_SINGLE_SELECT.Enum(),
			SingleSelectReply: &waE2E.ListResponseMessage_SingleSelectReply{SelectedRowID: proto.String(id)},
			ContextInfo:       ci,
		}
		if d := str("description"); d != "" {
			out.ListResponseMessage.Description = proto.String(d)
		}
		return out
	}
	// O texto do botão fica num campo "oneof" que, em JSON, sai aninhado
	// (Response.SelectedDisplayText) e o braço não acha; em conversation ele lê.
	if out.Conversation == nil && text != "" {
		out.Conversation = proto.String(text)
	}
	out.ButtonsResponseMessage = &waE2E.ButtonsResponseMessage{
		SelectedButtonID: proto.String(id),
		Response:         &waE2E.ButtonsResponseMessage_SelectedDisplayText{SelectedDisplayText: text},
		Type:             waE2E.ButtonsResponseMessage_DISPLAY_TEXT.Enum(),
		ContextInfo:      ci,
	}
	return out
}

func firstText(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// buttonClickOf monta o evento ButtonClick para respostas de botão e de lista.
func buttonClickOf(info *types.MessageInfo, msg *waE2E.Message) map[string]any {
	var id, text, kind, params string
	if r := msg.GetButtonsResponseMessage(); r != nil {
		id, text, kind = r.GetSelectedButtonID(), r.GetSelectedDisplayText(), "buttons_response"
	} else if r := msg.GetListResponseMessage(); r != nil {
		id, text, kind = r.GetSingleSelectReply().GetSelectedRowID(), r.GetTitle(), "list_response"
	} else if r := msg.GetTemplateButtonReplyMessage(); r != nil {
		id, text, kind = r.GetSelectedID(), r.GetSelectedDisplayText(), "template_button_reply"
	} else if r := msg.GetInteractiveResponseMessage(); r != nil && r.GetNativeFlowResponseMessage() != nil {
		nf := r.GetNativeFlowResponseMessage()
		params, text, kind = nf.GetParamsJSON(), r.GetBody().GetText(), "native_flow_response"
		var parsed map[string]any
		if json.Unmarshal([]byte(params), &parsed) == nil {
			if v, ok := parsed["id"].(string); ok {
				id = v
			}
		}
	} else {
		return nil
	}
	click := map[string]any{
		"buttonId": id, "buttonText": text, "type": kind,
		"phone": info.Sender.String(), "jid": info.Sender.String(), "pushName": info.PushName,
		"messageId": info.ID, "chat": info.Chat.String(), "fromMe": info.IsFromMe,
	}
	if params != "" {
		click["paramsJSON"] = params
	}
	return click
}

func (s *Session) markRead(info types.MessageInfo) {
	client := s.getClient()
	if client == nil {
		return
	}
	time.Sleep(time.Second)
	ctx, cancel := context.WithTimeout(s.m.ctx, 10*time.Second)
	defer cancel()
	if err := client.MarkRead(ctx, []types.MessageID{info.ID}, info.Timestamp, info.Chat, info.Sender); err != nil {
		s.log.Warn("não foi possível marcar como lida", "id", info.ID, "erro", err)
	}
}

func (s *Session) rejectCall(from types.JID, callID string) {
	client := s.getClient()
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(s.m.ctx, 10*time.Second)
	defer cancel()
	if err := client.RejectCall(ctx, from, callID); err != nil {
		s.log.Warn("não foi possível recusar a chamada", "erro", err)
	}
}

// groupCache guarda os dados dos grupos por 5 minutos, para não perguntar ao
// servidor a cada mensagem de grupo.
type groupCache struct {
	mu    sync.Mutex
	items map[types.JID]groupEntry
}

// groupEntry: dados do grupo, ou info nil quando a consulta estourou o tempo.
type groupEntry struct {
	info *types.GroupInfo
	at   time.Time
}

const (
	groupInfoTTL     = 5 * time.Minute
	groupInfoTimeout = 30 * time.Second // ver groupInfo
	// groupInfoRetry: depois de uma consulta sem resposta, quanto esperar para
	// tentar de novo. O tratamento é um por vez: sem isso, cada mensagem do
	// mesmo grupo pararia a conexão inteira pelo tempo limite.
	groupInfoRetry = time.Minute
)

// valid diz se a entrada ainda serve, sem consultar o WhatsApp de novo.
func (e groupEntry) valid(now time.Time) bool {
	if e.info == nil {
		return now.Sub(e.at) < groupInfoRetry
	}
	return now.Sub(e.at) < groupInfoTTL
}

// groupInfo devolve os dados do grupo (nil quando não há). A whatsmeow marca
// story (status@broadcast) e lista de transmissão como IsGroup, mas eles não
// têm dados de grupo: o WhatsApp nem responde à consulta, e cada story parava a
// conexão até o tempo limite.
func (s *Session) groupInfo(ctx context.Context, jid types.JID) *types.GroupInfo {
	client := s.getClient()
	if client == nil {
		return s.groupInfoFrom(ctx, jid, nil)
	}
	return s.groupInfoFrom(ctx, jid, client.GetGroupInfo)
}

func (s *Session) groupInfoFrom(ctx context.Context, jid types.JID, fetch func(context.Context, types.JID) (*types.GroupInfo, error)) *types.GroupInfo {
	if jid.Server != types.GroupServer {
		return nil
	}
	s.groups.mu.Lock()
	if e, ok := s.groups.items[jid]; ok && e.valid(time.Now()) {
		s.groups.mu.Unlock()
		return e.info
	}
	s.groups.mu.Unlock()
	if fetch == nil {
		return nil
	}

	// 30 s, não menos: junto com os dados, a whatsmeow grava a ligação
	// número/LID de cada membro numa transação só. Em grupo grande isso passa de
	// 5 s; com o tempo estourando a gravação era desfeita e repetida a cada
	// mensagem, travando a conexão. Gravada uma vez, as próximas são rápidas.
	gctx, cancel := context.WithTimeout(ctx, groupInfoTimeout)
	defer cancel()
	info, err := fetch(gctx, jid)
	if err != nil {
		s.log.Debug("não foi possível ler os dados do grupo", "grupo", jid.String(), "erro", err)
		// Só a falta de resposta no nosso prazo é lembrada: as outras falhas
		// voltam na hora e podem ser passageiras (ex.: reconexão).
		if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
			return nil
		}
		info = nil
	}
	s.groups.mu.Lock()
	if s.groups.items == nil {
		s.groups.items = map[types.JID]groupEntry{}
	}
	s.groups.items[jid] = groupEntry{info: info, at: time.Now()}
	s.groups.mu.Unlock()
	return info
}

func (s *Session) invalidateGroup(jid types.JID) {
	s.groups.mu.Lock()
	delete(s.groups.items, jid)
	s.groups.mu.Unlock()
}

// publishSent publica o eco SendMessage de um envio feito pela API.
func (s *Session) publishSent(to types.JID, resp whatsmeow.SendResponse, msg *waE2E.Message) {
	info := types.MessageInfo{
		MessageSource: types.MessageSource{Chat: to, IsFromMe: true, IsGroup: to.Server == types.GroupServer},
		ID:            resp.ID,
		Timestamp:     resp.Timestamp,
		ServerID:      resp.ServerID,
	}
	if client := s.getClient(); client != nil && client.Store.ID != nil {
		info.Sender = client.Store.ID.ToNonAD()
	}
	// Enquete enviada pela API: guarda as opções para traduzir os votos.
	s.rememberPoll(resp.ID, msg)
	chat := s.resolve(s.m.ctx, to, types.JID{})
	me := s.me()
	// Igual às recebidas: desembrulhada (documento com legenda vira
	// documentMessage, que é o que o braço procura) e sem miniaturas.
	s.publish("SendMessage", "", to, map[string]any{
		"Info": info, "Message": stripThumbnails(events.UnwrapMessage(msg)), "identity": identity{Chat: &chat, Sender: &me},
	})
}

// editAsProtocol devolve a edição decifrada no formato que o braço lê:
// protocolMessage tipo MESSAGE_EDIT com o conteúdo novo em editedMessage.
// O celular costuma mandar o conteúdo decifrado JÁ nesse formato; só quando
// vem o conteúdo puro (ex.: só o texto) é que ele é embrulhado aqui.
func editAsProtocol(dec *waE2E.Message, target *waCommon.MessageKey, ctxInfo *waE2E.MessageContextInfo, tsMS int64) *waE2E.Message {
	if pm := dec.GetProtocolMessage(); pm != nil && pm.GetType() == waE2E.ProtocolMessage_MESSAGE_EDIT && pm.GetEditedMessage() != nil {
		out := proto.Clone(dec).(*waE2E.Message)
		if out.ProtocolMessage.Key == nil {
			out.ProtocolMessage.Key = target
		}
		if out.MessageContextInfo == nil {
			out.MessageContextInfo = ctxInfo
		}
		return out
	}
	return &waE2E.Message{
		ProtocolMessage: &waE2E.ProtocolMessage{
			Type:          waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(),
			Key:           target,
			EditedMessage: dec,
			TimestampMS:   proto.Int64(tsMS),
		},
		MessageContextInfo: ctxInfo,
	}
}

// fixDeviceSentChat corrige a conversa de uma mensagem enviada por outro
// aparelho da própria conta (o celular, o WhatsApp Web). Quando o servidor não
// manda o destinatário, a conversa vem como o próprio número da conta; o
// destino certo está em DeviceSentMeta.
func fixDeviceSentChat(client *whatsmeow.Client, info *types.MessageInfo) {
	if client == nil || client.Store == nil || !info.IsFromMe || info.IsGroup || info.DeviceSentMeta == nil || info.DeviceSentMeta.DestinationJID == "" {
		return
	}
	own := client.Store.ID
	isOwn := (own != nil && info.Chat.User == own.User) || (!client.Store.LID.IsEmpty() && info.Chat.User == client.Store.LID.User)
	if !isOwn {
		return
	}
	dest, err := types.ParseJID(info.DeviceSentMeta.DestinationJID)
	if err != nil || dest.IsEmpty() {
		return
	}
	info.Chat = dest.ToNonAD()
}
