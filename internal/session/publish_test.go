// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"sync"
	"testing"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	waEvents "go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestSubscribed(t *testing.T) {
	group := types.NewJID("123", types.GroupServer)
	user := types.NewJID("5545", types.DefaultUserServer)
	cases := []struct {
		events []string
		event  string
		chat   types.JID
		want   bool
	}{
		{nil, "Message", user, true},                              // padrão inclui MESSAGE
		{nil, "Presence", user, false},                            // padrão não inclui PRESENCE
		{[]string{"ALL"}, "Presence", user, true},                 // ALL libera tudo
		{[]string{"CONNECTION"}, "Message", user, false},          //
		{[]string{"GROUP"}, "Message", group, true},               // GROUP libera mensagem de grupo
		{[]string{"GROUP"}, "Message", user, false},               // mas não de pessoa
		{[]string{"MESSAGE"}, "ButtonClick", user, true},          // MESSAGE libera ButtonClick
		{[]string{"QRCODE"}, "QRTimeout", types.JID{}, true},      //
		{[]string{"CHAT_PRESENCE"}, "Archive", types.JID{}, true}, //
		{[]string{"READ_RECEIPT"}, "SendMessage", user, false},    //
		{[]string{"CONNECTION"}, "KeepAliveTimeout", user, true},  //
		{[]string{"MESSAGE"}, "EventoInexistente", user, false},   //
	}
	for _, c := range cases {
		if got := subscribed(c.events, c.event, c.chat); got != c.want {
			t.Errorf("subscribed(%v, %s, %s) = %v, queria %v", c.events, c.event, c.chat, got, c.want)
		}
	}
}

func TestOwnStoryView(t *testing.T) {
	receipt := func(fromMe bool) receiptData {
		return receiptData{Receipt: &waEvents.Receipt{MessageSource: types.MessageSource{Chat: types.StatusBroadcastJID, IsFromMe: fromMe}}}
	}
	cases := []struct {
		state string
		data  any
		want  bool
	}{
		{"Read", receipt(false), true},       // contato viu o nosso story
		{"Read", receipt(true), false},       // nós vimos o de um contato
		{"ReadSelf", receipt(false), false},  // visto em outro aparelho nosso
		{"Delivered", receipt(false), false}, // só entregue
		{"", messageData{}, false},           // story de um contato
	}
	for _, c := range cases {
		if got := ownStoryView(c.state, c.data); got != c.want {
			t.Errorf("ownStoryView(%q, %T) = %v, queria %v", c.state, c.data, got, c.want)
		}
	}
}

func TestIsOwnStory(t *testing.T) {
	info := func(chat types.JID, fromMe bool) types.MessageInfo {
		return types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, IsFromMe: fromMe}}
	}
	text := &waE2E.Message{Conversation: proto.String("oi")}
	revoke := &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum()}}
	cases := []struct {
		name string
		info types.MessageInfo
		msg  *waE2E.Message
		want bool
	}{
		{"nosso", info(types.StatusBroadcastJID, true), text, true},
		{"nosso apagado", info(types.StatusBroadcastJID, true), revoke, true},
		{"de um contato", info(types.StatusBroadcastJID, false), text, false},
		{"mensagem comum", info(types.NewJID("5545", types.DefaultUserServer), true), text, false},
		{"lista de transmissão", info(types.NewJID("123", types.BroadcastServer), true), text, false},
		{"nossa curtida", info(types.StatusBroadcastJID, true), &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{}}, false},
		{"nossa curtida cifrada", info(types.StatusBroadcastJID, true), &waE2E.Message{EncReactionMessage: &waE2E.EncReactionMessage{}}, false},
	}
	for _, c := range cases {
		if got := isOwnStory(c.info, c.msg); got != c.want {
			t.Errorf("%s: isOwnStory = %v, queria %v", c.name, got, c.want)
		}
	}
	if subscribed(nil, "Story", types.StatusBroadcastJID) || subscribed([]string{"MESSAGE"}, "Story", types.StatusBroadcastJID) {
		t.Error("Story só pode sair para quem assinou STORY")
	}
	if !subscribed([]string{"STORY"}, "Story", types.StatusBroadcastJID) {
		t.Error("a assinatura STORY deveria liberar Story")
	}
}

func TestIsViewOnceNotice(t *testing.T) {
	evt := func(chat types.JID, unavailable bool, kind waEvents.UnavailableType) *waEvents.UndecryptableMessage {
		return &waEvents.UndecryptableMessage{IsUnavailable: unavailable, UnavailableType: kind,
			Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: chat}}}
	}
	person, group := types.NewJID("7272", types.HiddenUserServer), types.NewJID("123", types.GroupServer)
	cases := []struct {
		name string
		evt  *waEvents.UndecryptableMessage
		want bool
	}{
		{"pessoa", evt(person, true, waEvents.UnavailableTypeViewOnce), true},
		{"grupo", evt(group, true, waEvents.UnavailableTypeViewOnce), true},
		{"status", evt(types.StatusBroadcastJID, true, waEvents.UnavailableTypeViewOnce), false},
		{"outra indisponível", evt(person, true, waEvents.UnavailableTypeUnknown), false},
		{"falha ao decifrar", evt(person, false, waEvents.UnavailableTypeUnknown), false},
	}
	for _, c := range cases {
		if got := isViewOnceNotice(c.evt); got != c.want {
			t.Errorf("%s: isViewOnceNotice = %v, queria %v", c.name, got, c.want)
		}
	}
	if subscribed(nil, "ViewOnce", person) || !subscribed([]string{"VIEW_ONCE"}, "ViewOnce", person) {
		t.Error("ViewOnce só pode sair para quem assinou VIEW_ONCE")
	}
}

func TestQueueName(t *testing.T) {
	p := &Profile{ID: "9CE35207-E415", Name: "Comercial Paraná", Tenant: "Empresa 3"}
	classic := &Manager{opts: Options{QueueNaming: "classic"}}
	if got := classic.queueName(p, "Message"); got != "9ce35207-e415.message" {
		t.Errorf("classic = %q", got)
	}
	desc := &Manager{opts: Options{QueueNaming: "descriptive"}}
	if got := desc.queueName(p, "Receipt"); got != "empresa-3.comercial-parana.9ce35207-e415.receipt" {
		t.Errorf("descriptive = %q", got)
	}
	if got := desc.queueName(&Profile{ID: "x", Name: "a.b"}, "Message"); got != "sem-empresa.ab.x.message" {
		t.Errorf("ponto no nome não pode virar separador: %q", got)
	}
}

func TestSlugLimit(t *testing.T) {
	long := "abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz"
	if got := slug(long); len(got) != 40 {
		t.Errorf("slug deveria ter 40 caracteres, tem %d (%q)", len(got), got)
	}
}

// Conexões publicam ao mesmo tempo: o nome de uma não pode misturar com o da outra.
func TestSlugConcurrent(t *testing.T) {
	names := map[string]string{"Loja São José": "loja-sao-jose", "Atendimento Matriz 01": "atendimento-matriz-01", "Açaí": "acai", "vendas": "vendas"}
	var wg sync.WaitGroup
	for range 8 {
		for in, want := range names {
			wg.Go(func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("slug quebrou: %v", r)
					}
				}()
				for range 3000 {
					if got := slug(in); got != want {
						t.Errorf("slug(%q) = %q, queria %q", in, got, want)
						return
					}
				}
			})
		}
	}
	wg.Wait()
}

func TestSwapLID(t *testing.T) {
	lid := types.JID{User: "7272", Server: types.HiddenUserServer, Device: 3}
	pn := types.JID{User: "5545", Server: types.DefaultUserServer, Device: 51}

	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: lid.ToNonAD(), Sender: lid, SenderAlt: pn}}
	swapLID(&info)
	if info.Sender.String() != "5545@s.whatsapp.net" || info.SenderAlt.String() != "7272@lid" || info.Chat.String() != "5545@s.whatsapp.net" {
		t.Errorf("troca recebida: sender=%s alt=%s chat=%s", info.Sender, info.SenderAlt, info.Chat)
	}

	// Enviada pela própria conta: o Chat (destinatário) não é trocado.
	other := types.NewJID("9999", types.HiddenUserServer)
	info = types.MessageInfo{MessageSource: types.MessageSource{Chat: other, Sender: lid, SenderAlt: pn, IsFromMe: true}}
	swapLID(&info)
	if info.Chat != other {
		t.Errorf("IsFromMe não deveria trocar o Chat: %s", info.Chat)
	}

	// Sem alternativo: só tira o aparelho.
	info = types.MessageInfo{MessageSource: types.MessageSource{Sender: pn}}
	swapLID(&info)
	if info.Sender.String() != "5545@s.whatsapp.net" {
		t.Errorf("deveria tirar o aparelho: %s", info.Sender)
	}
}

func TestPublishable(t *testing.T) {
	proto0 := func(tp waE2E.ProtocolMessage_Type, withKey bool) *waE2E.Message {
		pm := &waE2E.ProtocolMessage{Type: tp.Enum()}
		if withKey {
			pm.Key = &waCommon.MessageKey{ID: proto.String("ABC")}
		}
		return &waE2E.Message{ProtocolMessage: pm}
	}
	cases := []struct {
		name string
		msg  *waE2E.Message
		want bool
	}{
		{"texto", &waE2E.Message{Conversation: proto.String("oi")}, true},
		{"apagada com alvo", proto0(waE2E.ProtocolMessage_REVOKE, true), true},
		{"apagada sem alvo", proto0(waE2E.ProtocolMessage_REVOKE, false), false},
		{"edição", proto0(waE2E.ProtocolMessage_MESSAGE_EDIT, true), true},
		{"temporárias", proto0(waE2E.ProtocolMessage_EPHEMERAL_SETTING, false), true},
		{"troca de chaves", proto0(waE2E.ProtocolMessage_APP_STATE_SYNC_KEY_SHARE, false), false},
	}
	for _, c := range cases {
		if got := publishable(c.msg); got != c.want {
			t.Errorf("%s: publishable = %v, queria %v", c.name, got, c.want)
		}
	}
}

func TestStripThumbnailsKeepsOriginal(t *testing.T) {
	orig := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{JPEGThumbnail: []byte{1, 2, 3}, Caption: proto.String("foto")}}
	out := stripThumbnails(orig)
	if out.GetImageMessage().GetJPEGThumbnail() != nil {
		t.Error("miniatura deveria sair")
	}
	if orig.GetImageMessage().GetJPEGThumbnail() == nil {
		t.Error("a mensagem original (usada pela whatsmeow) não pode ser alterada")
	}
	if out.GetImageMessage().GetCaption() != "foto" {
		t.Error("legenda deveria ficar")
	}
}

// Estrutura real vista em 14/12/2026: o conteúdo decifrado da edição já vem
// como protocolMessage tipo 14 com editedMessage (não pode embrulhar de novo).
func TestEditAsProtocol(t *testing.T) {
	key := &waCommon.MessageKey{ID: proto.String("3A3B9C55FCA00DAE7BC8"), FromMe: proto.Bool(true)}
	ready := &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), Key: key,
		EditedMessage: &waE2E.Message{Conversation: proto.String("Opa222")},
	}}
	out := editAsProtocol(ready, key, nil, 0)
	if got := out.GetProtocolMessage().GetEditedMessage().GetConversation(); got != "Opa222" {
		t.Fatalf("texto da edição deveria estar em protocolMessage.editedMessage.conversation, veio %q", got)
	}
	if out.GetProtocolMessage().GetEditedMessage().GetProtocolMessage() != nil {
		t.Fatal("embrulhou duas vezes")
	}

	// Conteúdo puro: embrulha uma vez, com o alvo.
	plain := &waE2E.Message{Conversation: proto.String("novo")}
	out = editAsProtocol(plain, key, nil, 0)
	if out.GetProtocolMessage().GetEditedMessage().GetConversation() != "novo" || out.GetProtocolMessage().GetKey().GetID() != "3A3B9C55FCA00DAE7BC8" {
		t.Fatal("embrulho do conteúdo puro errado")
	}
}

// Visto em 14/12/2026 num grupo: a distribuição de chave chega como mensagem
// separada, com o mesmo ID, sem conteúdo. Não pode ser publicada.
func TestGroupKeyDistributionIsSkipped(t *testing.T) {
	skdm := &waE2E.SenderKeyDistributionMessage{GroupID: proto.String("120363000000000001@g.us")}
	onlyKey := &waE2E.Message{SenderKeyDistributionMessage: skdm, MessageContextInfo: &waE2E.MessageContextInfo{}}
	if publishable(onlyKey) {
		t.Error("mensagem só com distribuição de chave não pode ser publicada")
	}
	withText := &waE2E.Message{SenderKeyDistributionMessage: skdm, Conversation: proto.String("Opa")}
	if !publishable(withText) {
		t.Error("mensagem com texto + distribuição de chave tem que ser publicada")
	}
}

func TestSentDocumentWithCaptionIsUnwrapped(t *testing.T) {
	wrapped := &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{
		Message: &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			Caption: proto.String("legenda"), JPEGThumbnail: []byte{1, 2, 3},
		}},
	}}
	out := stripThumbnails(waEvents.UnwrapMessage(wrapped))
	if out.GetDocumentMessage().GetCaption() != "legenda" || out.GetDocumentMessage().GetJPEGThumbnail() != nil {
		t.Fatalf("documento com legenda deve sair desembrulhado e sem miniatura: %v", out)
	}
	if wrapped.GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage().GetJPEGThumbnail() == nil {
		t.Fatal("a mensagem original (resposta da API) não pode ser alterada")
	}
}

func TestWithLegacyResponse(t *testing.T) {
	ci := &waE2E.ContextInfo{StanzaID: proto.String("ORIG")}
	reply := &waE2E.Message{InteractiveResponseMessage: &waE2E.InteractiveResponseMessage{
		Body:        &waE2E.InteractiveResponseMessage_Body{Text: proto.String("Sim")},
		ContextInfo: ci,
		InteractiveResponseMessage: &waE2E.InteractiveResponseMessage_NativeFlowResponseMessage_{NativeFlowResponseMessage: &waE2E.InteractiveResponseMessage_NativeFlowResponseMessage{
			Name: proto.String("quick_reply"), ParamsJSON: proto.String(`{"id":"op_sim"}`),
		}},
	}}
	out := withLegacyResponse(reply)
	b := out.GetButtonsResponseMessage()
	if out.GetConversation() != "Sim" || b.GetSelectedButtonID() != "op_sim" || b.GetSelectedDisplayText() != "Sim" || b.GetContextInfo().GetStanzaID() != "ORIG" || out.GetInteractiveResponseMessage() == nil {
		t.Fatalf("botão: %v", out)
	}
	if reply.ButtonsResponseMessage != nil {
		t.Fatal("o original não pode mudar")
	}
	list := &waE2E.Message{InteractiveResponseMessage: &waE2E.InteractiveResponseMessage{
		Body: &waE2E.InteractiveResponseMessage_Body{Text: proto.String("Básico")},
		InteractiveResponseMessage: &waE2E.InteractiveResponseMessage_NativeFlowResponseMessage_{NativeFlowResponseMessage: &waE2E.InteractiveResponseMessage_NativeFlowResponseMessage{
			Name: proto.String("single_select"), ParamsJSON: proto.String(`{"id":"plano_basico","title":"Básico","description":"Plano de entrada"}`),
		}},
	}}
	l := withLegacyResponse(list).GetListResponseMessage()
	if l.GetTitle() != "Básico" || l.GetSingleSelectReply().GetSelectedRowID() != "plano_basico" || l.GetDescription() != "Plano de entrada" {
		t.Fatalf("lista: %v", l)
	}
	old := &waE2E.Message{ButtonsResponseMessage: &waE2E.ButtonsResponseMessage{
		SelectedButtonID: proto.String("foto_ok"),
		Response:         &waE2E.ButtonsResponseMessage_SelectedDisplayText{SelectedDisplayText: "Vi a foto"},
	}}
	if got := withLegacyResponse(old); got.GetConversation() != "Vi a foto" || old.Conversation != nil {
		t.Fatalf("resposta antiga do iPhone: %v", got)
	}
	plain := &waE2E.Message{Conversation: proto.String("oi")}
	if withLegacyResponse(plain) != plain {
		t.Fatal("mensagem comum passa igual")
	}
}
