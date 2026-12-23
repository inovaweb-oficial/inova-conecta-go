// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package health estima a saúde do número de cada conexão: compara entregas,
// contatos novos, respostas e ritmo de envio com o normal daquela conexão. Só
// mostra e avisa; não mexe em nenhum envio. É uma estimativa: o WhatsApp não
// informa quem bloqueou ou denunciou, nem divulga os limites dele.
package health

import (
	"fmt"
	"math"
	"time"
)

// Níveis.
const (
	Learning = "learning" // ainda não sabe o normal deste número
	Green    = "green"
	Yellow   = "yellow"
	Red      = "red"
)

// Sinais.
const (
	SigUndelivered = "undelivered"
	SigNewContacts = "new_contacts"
	SigReplies     = "replies"
	SigSameText    = "same_text"
	SigSpeed       = "speed"
	SigBanned      = "banned"
)

// Limites de partida, escolhidos por nós.
const (
	learnFor     = 7 * 24 * time.Hour  // tempo para conhecer o número
	youngFor     = 14 * 24 * time.Hour // conexão nova: metade dos limites de quantidade
	banFor       = 3 * 24 * time.Hour  // bloqueio temporário deixa vermelho por este tempo
	deliverIn    = 6 * time.Hour       // prazo para a entrega
	replyIn      = 48 * time.Hour      // prazo para o contato novo responder
	markFor      = 24 * time.Hour      // texto repetido e velocidade ficam valendo por este tempo
	activeFor    = 24 * time.Hour      // quem escreveu há menos que isso está em atendimento
	minSample    = 30                  // mínimo de mensagens (ou contatos) para tirar conclusão
	speedMinutes = 5                   // minutos seguidos no ritmo alto

	undeliveredYellow, undeliveredRed = 0.25, 0.50
	newYellow, newRed                 = 30, 100
	sameYellow, sameRed               = 50, 200
	speedYellow                       = 20
	repliesYellow                     = 0.10
)

// Numbers são as contagens usadas na conta (e mostradas no painel).
type Numbers struct {
	Sent              int     `json:"sent"`              // envios das últimas 24 h já com prazo de entrega vencido
	Undelivered       int     `json:"undelivered"`       // destes, quantos não foram entregues no prazo
	NormalUndelivered float64 `json:"normalUndelivered"` // proporção normal (0 a 1)
	NewContacts       int     `json:"newContacts"`       // contatos novos chamados nas últimas 24 h
	NormalNewContacts float64 `json:"normalNewContacts"` // normal por dia com envio
	Called            int     `json:"called"`            // contatos novos da última semana já com prazo de resposta vencido
	Replied           int     `json:"replied"`           // destes, quantos responderam no prazo
	SameText          int     `json:"sameText"`          // maior nº de pessoas com o mesmo texto em 1 hora
	PerMinute         int     `json:"perMinute"`         // maior ritmo mantido por 5 minutos
}

// Signal é um motivo para a cor.
type Signal struct {
	ID     string  `json:"id"`
	Level  string  `json:"level"`
	Value  float64 `json:"value"`
	Normal float64 `json:"normal,omitempty"`
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// limit corta pela metade os limites de quantidade da conexão nova.
func limit(n int, young bool) int {
	if young {
		return n / 2
	}
	return n
}

// evaluate decide a cor e os motivos.
func evaluate(n Numbers, since, paired, banned, now time.Time) (string, []Signal) {
	young, learning := now.Sub(paired) < youngFor, now.Sub(since) < learnFor
	out := []Signal{}
	add := func(id string, red bool, value, normal float64) {
		l := Yellow
		if red {
			l = Red
		}
		out = append(out, Signal{ID: id, Level: l, Value: value, Normal: normal})
	}
	if !banned.IsZero() && now.Sub(banned) < banFor {
		add(SigBanned, true, 0, 0)
	}
	if n.SameText >= limit(sameYellow, young) {
		add(SigSameText, n.SameText >= limit(sameRed, young), float64(n.SameText), 0)
	}
	if !learning {
		if r := ratio(n.Undelivered, n.Sent); n.Sent >= minSample && r > undeliveredYellow && r >= 2*n.NormalUndelivered {
			add(SigUndelivered, r > undeliveredRed, r, n.NormalUndelivered)
		}
		if c := float64(n.NewContacts); n.NewContacts >= limit(newYellow, young) && c >= 3*n.NormalNewContacts {
			add(SigNewContacts, n.NewContacts >= limit(newRed, young) && c >= 5*n.NormalNewContacts, c, n.NormalNewContacts)
		}
		if r := ratio(n.Replied, n.Called); n.Called >= minSample && r < repliesYellow {
			add(SigReplies, false, r, 0)
		}
		if n.PerMinute >= limit(speedYellow, young) {
			add(SigSpeed, false, float64(n.PerMinute), 0)
		}
	}
	level := Green
	if learning {
		level = Learning
	}
	if len(out) > 0 {
		level = Yellow
	}
	for _, s := range out {
		if s.Level == Red {
			level = Red
		}
	}
	if len(out) >= 3 {
		level = Red
	}
	return level, out
}

func rank(level string) int {
	switch level {
	case Yellow:
		return 1
	case Red:
		return 2
	}
	return 0
}

func pct(v float64) string { return fmt.Sprintf("%d%%", int(math.Round(v*100))) }

// Text explica o sinal; Hint diz o que fazer.
func (s Signal) Text(en bool) string {
	t := func(pt, eng string) string {
		if en {
			return eng
		}
		return pt
	}
	v := int(s.Value)
	switch s.ID {
	case SigUndelivered:
		return fmt.Sprintf(t("%s das mensagens não foram entregues em 6 horas (o normal deste número é %s).",
			"%s of the messages were not delivered within 6 hours (this number's normal is %s)."), pct(s.Value), pct(s.Normal))
	case SigNewContacts:
		return fmt.Sprintf(t("%d contatos novos chamados em 24 horas (o normal deste número é %d por dia).",
			"%d new contacts messaged in 24 hours (this number's normal is %d a day)."), v, int(math.Round(s.Normal)))
	case SigReplies:
		return fmt.Sprintf(t("Só %s dos contatos novos responderam em até 48 horas.", "Only %s of the new contacts replied within 48 hours."), pct(s.Value))
	case SigSameText:
		return fmt.Sprintf(t("O mesmo conteúdo foi para %d pessoas em 1 hora, sem elas terem escrito antes.",
			"The same content went to %d people in 1 hour, and they had not written first."), v)
	case SigSpeed:
		return fmt.Sprintf(t("%d pessoas por minuto, por 5 minutos seguidos, sem elas terem escrito antes.",
			"%d people per minute for 5 minutes in a row, and they had not written first."), v)
	case SigBanned:
		return t("O WhatsApp aplicou um bloqueio temporário neste número nos últimos 3 dias.", "WhatsApp applied a temporary ban to this number in the last 3 days.")
	}
	return s.ID
}

func (s Signal) Hint(en bool) string {
	t := func(pt, eng string) string {
		if en {
			return eng
		}
		return pt
	}
	switch s.ID {
	case SigUndelivered:
		return t("Pare os envios em massa e confira se a lista tem números antigos ou errados.", "Stop bulk sending and check the list for old or wrong numbers.")
	case SigNewContacts:
		return t("Não chame mais contatos novos hoje. Responder quem já conversa com você pode continuar.", "Do not message new contacts for the rest of the day. Replying to people who already talk to you is fine.")
	case SigReplies:
		return t("Chame menos gente nova e dê preferência a quem pediu contato.", "Message fewer new people and prefer those who asked to be contacted.")
	case SigSameText:
		return t("Espalhe os envios em mais horas e varie o texto.", "Spread the messages over more hours and vary the text.")
	case SigSpeed:
		return t("Aumente o intervalo entre uma pessoa e outra.", "Increase the interval between one person and the next.")
	case SigBanned:
		return t("Pare os envios em massa e deixe só o atendimento a quem escreve para você.", "Stop bulk sending and only reply to people who write to you.")
	}
	return ""
}
