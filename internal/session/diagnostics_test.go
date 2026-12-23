// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func logSession(buf *bytes.Buffer) *Session {
	log := slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return &Session{m: &Manager{ctx: context.Background(), log: log}, log: log}
}

func TestLibLogHarmless(t *testing.T) {
	lthash := fmt.Errorf("failed to decode app state regular_low patches: %w", appstate.ErrMismatchingLTHash)
	cases := []struct {
		format string
		args   []any
		shown  bool
	}{
		{"Set status notification has unexpected content (%T)", []any{nil}, false},
		{"Got %v error while trying to decrypt prekey message from %s, clearing stored identity and retrying", []any{"untrusted identity", "1@lid"}, false},
		{"Unavailable message %s from %s (type: %q)", []any{"A", "1@lid", ""}, false},
		{"Missing response in item #%d of response to %s", []any{1, "A"}, false},
		{"Error decrypting message %s from %s: %v", []any{"A", "1@lid in status@broadcast", errors.New("no sender key")}, false},
		{"Error decrypting message %s from %s: %v", []any{"A", "1@lid", errors.New("no session")}, true},
		{"Server returned different participant list hash (%s != %s) when sending to %s. Some devices may not have received the message.", []any{"2:a", "2:b", "status@broadcast"}, false},
		{"Server returned different participant list hash (%s != %s) when sending to %s. Some devices may not have received the message.", []any{"2:a", "2:b", "1@g.us"}, true},
		{"Error decrypting message %s from %s: %v", []any{"A", "1@lid in 2@g.us", errors.New("no sender key for 1 in status")}, true},
		{"Failed to sync app state after notification: %v", []any{lthash}, false},
		{"Failed to sync app state after notification: %v", []any{errors.New("timeout")}, true},
		{"Error reading from websocket: %v", []any{errors.New("EOF")}, true},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		l := newLibLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), "warn")
		l.Warnf(c.format, c.args...)
		if got := buf.Len() > 0; got != c.shown {
			t.Errorf("%q %v: apareceu=%v, quero %v", c.format, c.args, got, c.shown)
		}
	}
	// Com LIB_LOG_LEVEL=debug nada se perde: sai como DEBUG.
	var buf bytes.Buffer
	l := newLibLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), "debug")
	l.Warnf("Unavailable message %s from %s (type: %q)", "A", "1@lid", "")
	if !strings.Contains(buf.String(), "level=DEBUG") {
		t.Errorf("esperava DEBUG, veio %q", buf.String())
	}
}

func undecryptable(id string, chat types.JID) *events.UndecryptableMessage {
	return &events.UndecryptableMessage{IsUnavailable: true, Info: types.MessageInfo{
		ID: id, Timestamp: time.Now(), MessageSource: types.MessageSource{Chat: chat, Sender: chat},
	}}
}

func TestMissingMessage(t *testing.T) {
	var buf bytes.Buffer
	s := logSession(&buf)
	pessoa := types.NewJID("554500000000", types.DefaultUserServer)
	texto := func(id string) *events.Message {
		return &events.Message{Info: undecryptable(id, pessoa).Info, Message: &waE2E.Message{Conversation: proto.String("oi")}}
	}

	// Recuperada: registra uma vez e não avisa depois.
	perdida := undecryptable("A1", pessoa)
	s.onUndecryptable(perdida)
	s.onUndecryptable(perdida) // nova tentativa da mesma mensagem
	// A distribuição de chave vem com o mesmo ID e não é a mensagem.
	s.onRecovered(&events.Message{Info: perdida.Info, Message: &waE2E.Message{SenderKeyDistributionMessage: &waE2E.SenderKeyDistributionMessage{}}})
	if !s.missing.has("A1") {
		t.Fatal("a distribuição de chave não pode contar como recuperada")
	}
	s.onRecovered(texto("A1"))
	s.onRecovered(texto("A1"))
	s.reportMissing(perdida.Info)
	if out := buf.String(); strings.Count(out, "foi recuperada") != 1 || strings.Contains(out, "level=WARN") || !strings.Contains(out, "554500000000") {
		t.Errorf("recuperada: %q", out)
	}

	// Não recuperada: avisa; e ainda reconhece a chegada tardia.
	buf.Reset()
	s.onUndecryptable(undecryptable("B1", pessoa))
	s.reportMissing(undecryptable("B1", pessoa).Info)
	if out := buf.String(); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "id=B1") {
		t.Errorf("não recuperada: %q", out)
	}
	s.onRecovered(texto("B1"))
	if !strings.Contains(buf.String(), "foi recuperada") {
		t.Error("a chegada tardia não foi registrada")
	}

	// Mensagem comum não gera registro; status, ver uma vez e "hide" não são acompanhados.
	buf.Reset()
	s.onRecovered(texto("C1"))
	s.onUndecryptable(undecryptable("D1", types.StatusBroadcastJID))
	umaVez := undecryptable("D2", pessoa)
	umaVez.UnavailableType = events.UnavailableTypeViewOnce
	s.onUndecryptable(umaVez)
	voto := undecryptable("D3", pessoa)
	voto.DecryptFailMode = events.DecryptFailHide
	s.onUndecryptable(voto)
	if buf.Len() > 0 || len(s.missing.items) != 0 {
		t.Errorf("não deveria acompanhar: %q %v", buf.String(), s.missing.items)
	}

	// Limite e validade da lista.
	now := time.Now()
	for i := range missingMax + 10 {
		s.missing.add(fmt.Sprint("L", i), now)
	}
	if len(s.missing.items) != missingMax {
		t.Errorf("lista com %d, quero %d", len(s.missing.items), missingMax)
	}
	s.missing.add("N", now.Add(missingKeep+time.Minute))
	if len(s.missing.items) != 1 {
		t.Errorf("os vencidos deviam sair: %d", len(s.missing.items))
	}
}

type fakeAppState struct {
	fetchErr error
	fetched  []bool
	peer     []*waE2E.Message
}

func (f *fakeAppState) FetchAppState(_ context.Context, _ appstate.WAPatchName, full, _ bool) error {
	f.fetched = append(f.fetched, full)
	return f.fetchErr
}

func (f *fakeAppState) SendPeerMessage(_ context.Context, m *waE2E.Message) (whatsmeow.SendResponse, error) {
	f.peer = append(f.peer, m)
	return whatsmeow.SendResponse{}, nil
}

func TestRepairAppState(t *testing.T) {
	cases := []struct {
		name string
		err  error
		peer int
		log  string
	}{
		{"baixar de novo resolve", nil, 0, "sincronizados de novo"},
		{"ainda não bate: pede ao celular", fmt.Errorf("x: %w", appstate.ErrMismatchingLTHash), 1, "pedida ao celular"},
		{"rede: não pede ao celular", errors.New("timeout"), 0, "level=WARN"},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		f := &fakeAppState{fetchErr: c.err}
		logSession(&buf).repairAppState(f, appstate.WAPatchRegularLow)
		if len(f.fetched) != 1 || !f.fetched[0] || len(f.peer) != c.peer || !strings.Contains(buf.String(), c.log) {
			t.Errorf("%s: fetched=%v peer=%d log=%q", c.name, f.fetched, len(f.peer), buf.String())
		}
		if c.peer == 1 {
			req := f.peer[0].GetProtocolMessage().GetPeerDataOperationRequestMessage().GetSyncdCollectionFatalRecoveryRequest()
			if req.GetCollectionName() != string(appstate.WAPatchRegularLow) {
				t.Errorf("coleção errada no pedido: %q", req.GetCollectionName())
			}
		}
	}

	if appStateCorrupted(appstate.ErrKeyNotFound) {
		t.Error("chave que falta não é corrupção (a biblioteca pede a chave)")
	}
	s, now := &Session{}, time.Now()
	if !s.claimAppStateRepair(appstate.WAPatchRegular, now) || s.claimAppStateRepair(appstate.WAPatchRegular, now.Add(time.Hour)) ||
		!s.claimAppStateRepair(appstate.WAPatchRegularLow, now) || !s.claimAppStateRepair(appstate.WAPatchRegular, now.Add(appStateRepairEvery)) {
		t.Error("intervalo entre consertos errado")
	}
}
