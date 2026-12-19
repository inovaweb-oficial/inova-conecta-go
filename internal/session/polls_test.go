// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

func hashesOf(options ...string) []string {
	var out []string
	for _, h := range whatsmeow.HashPollOptions(options) {
		out = append(out, hex.EncodeToString(h))
	}
	return out
}

func TestMatchPollOptions(t *testing.T) {
	options := []string{"Sim", "Não", "Talvez 🤔"}

	// Escolhas fora de ordem: saem na ordem da enquete.
	v := &pollVoteData{SelectedHashes: hashesOf("Talvez 🤔", "Sim")}
	matchPollOptions(v, options)
	if !v.Known || strings.Join(v.SelectedOptions, "|") != "Sim|Talvez 🤔" {
		t.Fatalf("voto = %+v", v)
	}

	// Voto retirado (nenhuma opção): conhecido, lista vazia.
	v = &pollVoteData{SelectedOptions: []string{}, SelectedHashes: []string{}}
	matchPollOptions(v, options)
	if !v.Known || len(v.SelectedOptions) != 0 {
		t.Fatalf("voto retirado = %+v", v)
	}

	// Opção que não é desta enquete: não conhecido.
	v = &pollVoteData{SelectedHashes: hashesOf("Outra")}
	matchPollOptions(v, options)
	if v.Known {
		t.Fatalf("opção desconhecida marcada como conhecida: %+v", v)
	}
}

func TestPollOf(t *testing.T) {
	cli := &whatsmeow.Client{}
	name, options, ok := pollOf(cli.BuildPollCreation("Qual dia?", []string{"Seg", "Ter"}, 1))
	if !ok || name != "Qual dia?" || strings.Join(options, ",") != "Seg,Ter" {
		t.Fatalf("pollOf = %q %v %v", name, options, ok)
	}
	v3 := &waE2E.Message{PollCreationMessageV3: &waE2E.PollCreationMessage{
		Name:    new("V3"),
		Options: []*waE2E.PollCreationMessage_Option{{OptionName: new("A")}},
	}}
	if name, _, ok := pollOf(v3); !ok || name != "V3" {
		t.Fatalf("V3 não reconhecida: %q %v", name, ok)
	}
	if _, _, ok := pollOf(&waE2E.Message{Conversation: new("oi")}); ok {
		t.Fatal("texto reconhecido como enquete")
	}
}

func TestPollVoteJSON(t *testing.T) {
	raw, _ := json.Marshal(messageData{PollVote: &pollVoteData{PollMessageID: "3EB0", SelectedOptions: []string{}, SelectedHashes: []string{}}})
	if !strings.Contains(string(raw), `"pollVote":{"pollMessageId":"3EB0","selectedOptions":[],"selectedHashes":[],"known":false}`) {
		t.Fatalf("JSON = %s", raw)
	}
	raw, _ = json.Marshal(messageData{})
	if strings.Contains(string(raw), "pollVote") {
		t.Fatalf("pollVote deveria sumir sem voto: %s", raw)
	}
}

func TestQuotedOfPtv(t *testing.T) {
	msg := &waE2E.Message{PtvMessage: &waE2E.VideoMessage{ContextInfo: &waE2E.ContextInfo{
		StanzaID:      new("ABC"),
		QuotedMessage: &waE2E.Message{Conversation: new("original")},
	}}}
	if q := quotedOf(msg); q == nil || q.StanzaID != "ABC" {
		t.Fatalf("citação do vídeo bolinha perdida: %+v", q)
	}
}
