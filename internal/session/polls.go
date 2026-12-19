// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// Voto de enquete: chega criptografado (pollUpdateMessage) e, decifrado, traz
// só o SHA-256 do texto de cada opção escolhida. Por isso as opções de cada
// enquete (enviada pela API, pelo celular ou recebida) ficam guardadas na
// ic_polls e o voto sai no evento Message, no campo "pollVote", já com os textos.

// pollVoteData é o campo "pollVote" do evento Message.
type pollVoteData struct {
	// PollMessageID é o ID da mensagem da enquete votada.
	PollMessageID string `json:"pollMessageId"`
	// PollName é a pergunta da enquete ("" se a enquete não é conhecida).
	PollName string `json:"pollName,omitempty"`
	// SelectedOptions são os textos das opções escolhidas, na ordem da enquete.
	// Vazio = a pessoa tirou o voto.
	SelectedOptions []string `json:"selectedOptions"`
	// SelectedHashes são os SHA-256 (hex) das opções escolhidas, como vieram.
	SelectedHashes []string `json:"selectedHashes"`
	// Known diz se a enquete é conhecida (todas as opções traduzidas). Enquete
	// criada antes da conexão existir (ou há mais de 30 dias) vem com false e
	// só os hashes.
	Known bool `json:"known"`
}

// pollOf devolve a pergunta e as opções de uma mensagem de enquete criada.
func pollOf(msg *waE2E.Message) (string, []string, bool) {
	p := msg.GetPollCreationMessage()
	for _, alt := range []*waE2E.PollCreationMessage{
		msg.GetPollCreationMessageV2(), msg.GetPollCreationMessageV3(),
		msg.GetPollCreationMessageV5(), msg.GetPollCreationMessageV6(),
	} {
		if p == nil {
			p = alt
		}
	}
	if p == nil {
		return "", nil, false
	}
	options := make([]string, 0, len(p.GetOptions()))
	for _, o := range p.GetOptions() {
		options = append(options, o.GetOptionName())
	}
	return p.GetName(), options, len(options) > 0
}

// rememberPoll guarda as opções se a mensagem for uma enquete criada. Síncrono
// (é raro e rápido): o voto pode chegar logo em seguida.
func (s *Session) rememberPoll(messageID string, msg *waE2E.Message) {
	if msg == nil || messageID == "" {
		return
	}
	name, options, ok := pollOf(events.UnwrapMessage(msg))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(s.m.ctx, 5*time.Second)
	defer cancel()
	if err := s.m.repo.SavePoll(ctx, s.id, messageID, name, options); err != nil {
		s.log.Warn("não foi possível guardar as opções da enquete", "id", messageID, "erro", err)
	}
}

// decodePollVote decifra o voto e traduz as opções. nil se não for voto ou se
// não der para decifrar (a mensagem sai como veio, igual antes).
func (s *Session) decodePollVote(ctx context.Context, client *whatsmeow.Client, evt *events.Message) *pollVoteData {
	update := evt.Message.GetPollUpdateMessage()
	if update == nil || client == nil {
		return nil
	}
	vote, err := client.DecryptPollVote(ctx, evt)
	if err != nil {
		s.log.Warn("não foi possível decifrar o voto da enquete", "id", evt.Info.ID, "erro", err)
		return nil
	}
	out := &pollVoteData{
		PollMessageID:   update.GetPollCreationMessageKey().GetID(),
		SelectedOptions: []string{},
		SelectedHashes:  []string{},
	}
	for _, h := range vote.GetSelectedOptions() {
		out.SelectedHashes = append(out.SelectedHashes, hex.EncodeToString(h))
	}

	name, options, err := s.m.repo.GetPoll(ctx, s.id, out.PollMessageID)
	if err != nil {
		return out
	}
	out.PollName = name
	matchPollOptions(out, options)
	return out
}

// matchPollOptions preenche SelectedOptions (na ordem da enquete) e Known.
func matchPollOptions(out *pollVoteData, options []string) {
	chosen := make(map[string]bool, len(out.SelectedHashes))
	for _, h := range out.SelectedHashes {
		chosen[h] = true
	}
	found := 0
	for _, opt := range options {
		sum := sha256.Sum256([]byte(opt))
		if chosen[hex.EncodeToString(sum[:])] {
			out.SelectedOptions = append(out.SelectedOptions, opt)
			found++
		}
	}
	out.Known = found == len(out.SelectedHashes)
}
