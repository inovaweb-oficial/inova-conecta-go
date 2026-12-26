// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"encoding/json"
	"strings"
	"unicode"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/metrics"
	"inova-conecta-go/internal/outbound"
)

// Profile é o que a sessão precisa saber para publicar: nome, empresa, chave e
// configuração. Trocado inteiro quando a configuração muda (ApplyProfile).
type Profile struct {
	ID       string
	Name     string
	Tenant   string
	Token    string
	Settings instances.Settings
	// Importação de conversas pedida para o próximo pareamento (nil = nenhuma).
	HistoryImport *instances.HistoryImport
}

// envelope é o formato de todo evento (docs/pt-BR/eventos.md, seção 2).
type envelope struct {
	Event         string `json:"event"`
	InstanceID    string `json:"instanceId"`
	InstanceName  string `json:"instanceName"`
	Tenant        string `json:"tenant"`
	InstanceToken string `json:"instanceToken"`
	State         string `json:"state,omitempty"`
	Data          any    `json:"data"`
}

// DefaultEvents é a assinatura usada quando a conexão não escolheu nenhuma
// (a mesma que o braço do InovaWeb manda por padrão).
var DefaultEvents = []string{"MESSAGE", "CONNECTION", "QRCODE", "READ_RECEIPT", "PICTURE"}

// KnownEvents são os nomes de assinatura aceitos.
var KnownEvents = map[string]bool{
	"ALL": true, "MESSAGE": true, "SEND_MESSAGE": true, "READ_RECEIPT": true, "CONNECTION": true,
	"QRCODE": true, "PICTURE": true, "CONTACT": true, "PRESENCE": true,
	"CHAT_PRESENCE": true, "CALL": true, "GROUP": true, "LABEL": true,
	"NEWSLETTER": true, "BUTTON_CLICK": true, "STORY": true, "VIEW_ONCE": true,
}

// eventCategory liga cada evento ao nome de assinatura que o libera.
var eventCategory = map[string]string{
	"Message": "MESSAGE", "SendMessage": "SEND_MESSAGE", "Receipt": "READ_RECEIPT",
	"Connected": "CONNECTION", "PairSuccess": "CONNECTION", "TemporaryBan": "CONNECTION",
	"LoggedOut": "CONNECTION", "ConnectFailure": "CONNECTION", "Disconnected": "CONNECTION",
	"OfflineSyncCompleted": "CONNECTION", "KeepAliveTimeout": "CONNECTION", "KeepAliveRestored": "CONNECTION",
	"QRCode": "QRCODE", "QRTimeout": "QRCODE", "QRSuccess": "QRCODE",
	"Picture": "PICTURE", "Contact": "CONTACT", "PushName": "CONTACT",
	"Presence": "PRESENCE", "ChatPresence": "CHAT_PRESENCE", "Archive": "CHAT_PRESENCE",
	"CallOffer": "CALL", "CallAccept": "CALL", "CallTerminate": "CALL", "CallOfferNotice": "CALL", "CallRelayLatency": "CALL",
	"GroupInfo": "GROUP", "JoinedGroup": "GROUP",
	"LabelEdit": "LABEL", "LabelAssociationChat": "LABEL", "LabelAssociationMessage": "LABEL",
	"NewsletterJoin": "NEWSLETTER", "NewsletterLeave": "NEWSLETTER",
	"ButtonClick": "BUTTON_CLICK",
	"Story":       "STORY",
	"ViewOnce":    "VIEW_ONCE",
}

func subscribed(events []string, event string, chat types.JID) bool {
	if len(events) == 0 {
		events = DefaultEvents
	}
	set := make(map[string]bool, len(events))
	for _, e := range events {
		set[e] = true
	}
	if set["ALL"] {
		return true
	}
	if set[eventCategory[event]] {
		return true
	}
	switch event {
	case "ButtonClick":
		return set["MESSAGE"]
	case "Message", "SendMessage", "Receipt":
		// Sem a assinatura própria, GROUP/NEWSLETTER liberam os desses chats.
		return (chat.Server == types.GroupServer && set["GROUP"]) ||
			(chat.Server == types.NewsletterServer && set["NEWSLETTER"])
	}
	return false
}

// ownStoryView diz se o evento é a visualização de um story postado por esta
// conta: sai mesmo com "ignorar status" ligado, que vale para os stories dos
// contatos. Recibo de leitura de outra pessoa só existe para story nosso; o
// nosso (story de um contato visto em outro aparelho) continua de fora.
func ownStoryView(state string, data any) bool {
	r, ok := data.(receiptData)
	return ok && state == "Read" && r.Receipt != nil && !r.IsFromMe
}

// isOwnStory diz se a mensagem é um story postado (ou apagado) por esta conta
// em outro aparelho, como o celular. Nossa reação a um story não conta.
func isOwnStory(info types.MessageInfo, msg *waE2E.Message) bool {
	return info.IsFromMe && info.Chat == types.StatusBroadcastJID &&
		msg.GetReactionMessage() == nil && msg.GetEncReactionMessage() == nil
}

// publish monta o envelope e entrega no RabbitMQ e/ou no webhook da conexão.
// chat é a conversa do evento (vazio quando não se aplica), usado nos filtros.
func (s *Session) publish(event, state string, chat types.JID, data any) {
	p := s.profile.Load()
	if p == nil {
		return
	}
	set := p.Settings
	if !set.RabbitMQ && set.WebhookURL == "" {
		return
	}
	if !subscribed(set.Events, event, chat) {
		return
	}
	if set.IgnoreGroups && chat.Server == types.GroupServer {
		return
	}
	if set.IgnoreStatus && chat.Server == types.BroadcastServer && event != "Story" && !ownStoryView(state, data) {
		return
	}

	body, err := json.Marshal(envelope{
		Event:         event,
		InstanceID:    p.ID,
		InstanceName:  p.Name,
		Tenant:        p.Tenant,
		InstanceToken: p.Token,
		State:         state,
		Data:          data,
	})
	if err != nil {
		s.log.Error("não foi possível montar o evento", "evento", event, "erro", err)
		return
	}
	metrics.Inc("inova_conecta_events_total", "event", event)
	if set.RabbitMQ {
		s.m.dispatcher.Deliver(outbound.Delivery{
			InstanceID: p.ID, Target: outbound.TargetRabbit, Destination: s.m.queueName(p, event), Body: body,
		})
	}
	if set.WebhookURL != "" {
		s.m.dispatcher.Deliver(outbound.Delivery{
			InstanceID: p.ID, Target: outbound.TargetWebhook, Destination: set.WebhookURL, Body: body,
		})
	}
}

// queueName: "classic" = <id>.<evento> (igual à Evolution Go);
// "descriptive" = <empresa>.<conexão>.<id>.<evento>.
func (m *Manager) queueName(p *Profile, event string) string {
	ev := strings.ToLower(event)
	if m.opts.QueueNaming != "descriptive" {
		return strings.ToLower(p.ID) + "." + ev
	}
	tenant := slug(p.Tenant)
	if tenant == "" {
		tenant = "sem-empresa"
	}
	name := slug(p.Name)
	if name == "" {
		name = "conexao"
	}
	return tenant + "." + name + "." + strings.ToLower(p.ID) + "." + ev
}

// stripAccents cria um conversor novo a cada uso: ele guarda estado e não pode
// ser dividido entre conexões que publicam ao mesmo tempo.
func stripAccents() transform.Transformer {
	return transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
}

// slug deixa o texto seguro para nome de fila: minúsculas, sem acento, só
// a-z 0-9 _ -, espaço vira hífen, até 40 caracteres.
func slug(s string) string {
	s, _, _ = transform.String(stripAccents(), strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// party são os dois endereços de uma pessoa (regra LID + número).
type party struct {
	LID   string `json:"lid"`
	Phone string `json:"phone"`
}

// resolve preenche LID e número de uma pessoa: primeiro com o endereço
// alternativo que veio no evento, depois com a tabela de ligações do aparelho.
// Não achou: o campo fica "". Grupo, canal e status não são pessoa: os dois "".
func (s *Session) resolve(ctx context.Context, jid, alt types.JID) party {
	j, a := jid.ToNonAD(), alt.ToNonAD()
	var p party
	switch j.Server {
	case types.HiddenUserServer:
		p.LID = j.String()
		if a.Server == types.DefaultUserServer {
			p.Phone = a.String()
		} else if client := s.getClient(); client != nil {
			if pn, err := client.Store.LIDs.GetPNForLID(ctx, j); err == nil && !pn.IsEmpty() {
				p.Phone = pn.ToNonAD().String()
			}
		}
	case types.DefaultUserServer:
		p.Phone = j.String()
		if a.Server == types.HiddenUserServer {
			p.LID = a.String()
		} else if client := s.getClient(); client != nil {
			if lid, err := client.Store.LIDs.GetLIDForPN(ctx, j); err == nil && !lid.IsEmpty() {
				p.LID = lid.ToNonAD().String()
			}
		}
	}
	return p
}

func (s *Session) resolvePtr(ctx context.Context, jid, alt *types.JID) party {
	var j, a types.JID
	if jid != nil {
		j = *jid
	}
	if alt != nil {
		a = *alt
	}
	return s.resolve(ctx, j, a)
}

func (s *Session) resolveList(ctx context.Context, list []types.JID) []party {
	out := make([]party, 0, len(list))
	for _, j := range list {
		out = append(out, s.resolve(ctx, j, types.JID{}))
	}
	return out
}

// me são os endereços da própria conta conectada.
func (s *Session) me() party {
	client := s.getClient()
	if client == nil || client.Store.ID == nil {
		return party{}
	}
	p := party{Phone: client.Store.ID.ToNonAD().String()}
	if !client.Store.LID.IsEmpty() {
		p.LID = client.Store.LID.ToNonAD().String()
	}
	return p
}

// withIdentity junta o evento da whatsmeow com o objeto identity (eventos de
// pouco volume; os de muito volume usam structs próprias, sem esse custo).
func withIdentity(evt any, identity any) any {
	raw, err := json.Marshal(evt)
	if err != nil {
		return evt
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return evt
	}
	m["identity"] = identity
	return m
}

// mainEvents são os eventos cujas filas já nascem com a conexão (quando o
// RabbitMQ está ligado nela). Quem consome descobre as filas da conexão uma vez,
// no primeiro evento: se a fila de mensagens só fosse criada na primeira
// mensagem, o consumidor só a acharia na próxima varredura. Os outros eventos
// (raros) continuam com a fila criada no primeiro uso.
var mainEvents = []string{
	"Message", "SendMessage", "Receipt",
	"Connected", "Disconnected", "LoggedOut", "PairSuccess",
	"QRCode", "QRTimeout", "Picture",
}

// mainQueues devolve as filas principais da conexão, respeitando os eventos
// assinados. Vazio se o RabbitMQ não estiver ligado nela.
func (m *Manager) mainQueues(p *Profile) []string {
	if p == nil || !p.Settings.RabbitMQ {
		return nil
	}
	var out []string
	for _, e := range mainEvents {
		if subscribed(p.Settings.Events, e, types.EmptyJID) {
			out = append(out, m.queueName(p, e))
		}
	}
	return out
}

// declareMainQueues cria as filas principais antes do primeiro evento. Com o
// RabbitMQ fora do ar não espera: as filas nascem no primeiro uso.
func (s *Session) declareMainQueues() {
	if s.m.dispatcher == nil {
		return
	}
	p := s.profile.Load()
	queues := s.m.mainQueues(p)
	if len(queues) == 0 {
		return
	}
	if err := s.m.dispatcher.DeclareQueues(s.m.ctx, p.ID, queues); err != nil {
		s.log.Warn("não foi possível criar as filas principais agora; serão criadas no primeiro evento", "erro", err)
	}
}
