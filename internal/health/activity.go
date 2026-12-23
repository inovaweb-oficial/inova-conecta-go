// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package health

import (
	"crypto/hmac"
	"crypto/sha256"
	"strings"
	"time"
)

type contact [16]byte // número embaralhado; o número em si não é guardado aqui

// activity é o que aconteceu há pouco em uma conexão (só em memória).
type activity struct {
	in      map[contact]time.Time            // última mensagem recebida de cada um
	saved   map[contact]time.Time            // última vez que o contato foi mandado ao banco
	same    map[uint64]map[contact]time.Time // conteúdo igual: para quem e quando
	minutes map[int64]map[contact]struct{}   // pessoas por minuto
}

func newActivity() *activity {
	return &activity{in: map[contact]time.Time{}, saved: map[contact]time.Time{}, same: map[uint64]map[contact]time.Time{}, minutes: map[int64]map[contact]struct{}{}}
}

// row é a gravação que espera para ir ao banco.
type row struct {
	cold    time.Time // primeiro contato partiu daqui (pela API)
	firstIn time.Time
	lastIn  time.Time
	seen    time.Time
}

type rowKey struct {
	instance string
	who      contact
}

// key embaralha o número. who é só o número ("5545...") ou "<lid>@lid". O 9º
// dígito brasileiro sai, para as duas formas serem a mesma pessoa.
func (s *Service) key(who string) contact {
	if !strings.HasSuffix(who, "@lid") {
		who, _, _ = strings.Cut(who, "@")
		if len(who) == 13 && strings.HasPrefix(who, "55") && who[4] == '9' {
			who = who[:4] + who[5:]
		}
	}
	h := hmac.New(sha256.New, s.salt)
	h.Write([]byte(who))
	return contact(h.Sum(nil)[:16])
}

func (s *Service) act(id string) *activity {
	a := s.live[id]
	if a == nil {
		a = newActivity()
		s.live[id] = a
	}
	return a
}

const saveEvery = 10 * time.Minute // o mesmo contato vai ao banco no máximo a cada 10 min

func (s *Service) queue(id string, a *activity, k contact, now time.Time, in, cold bool) {
	rk := rowKey{id, k}
	r := s.pending[rk]
	if r == nil {
		if now.Sub(a.saved[k]) < saveEvery && !(in && a.in[k].Before(a.saved[k])) {
			return
		}
		r = &row{}
		if cold {
			r.cold = now
		}
		s.pending[rk] = r
	}
	if in {
		if r.firstIn.IsZero() {
			r.firstIn = now
		}
		r.lastIn = now
	}
	r.seen = now
	a.saved[k] = now
}

// Sent registra uma mensagem enviada pela API para uma pessoa. content
// identifica o conteúdo (0 = não comparar).
func (s *Service) Sent(id, who string, content uint64, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, k := s.act(id), s.key(who)
	s.queue(id, a, k, now, false, true)
	if now.Sub(a.in[k]) < activeFor {
		return // está respondendo quem escreveu: não conta como envio em massa
	}
	if content != 0 {
		if a.same[content] == nil {
			a.same[content] = map[contact]time.Time{}
		}
		a.same[content][k] = now
	}
	m := now.Unix() / 60
	if a.minutes[m] == nil {
		a.minutes[m] = map[contact]struct{}{}
	}
	a.minutes[m][k] = struct{}{}
}

// Received registra uma mensagem recebida de uma pessoa.
func (s *Service) Received(id, who string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, k := s.act(id), s.key(who)
	s.queue(id, a, k, now, true, false)
	a.in[k] = now
}

// Known registra uma conversa iniciada pelo celular: a pessoa deixa de ser
// contato novo, sem contar como envio daqui.
func (s *Service) Known(id, who string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue(id, s.act(id), s.key(who), now, false, false)
}

// measure descarta o que venceu e devolve o maior grupo com o mesmo conteúdo em
// 1 hora e o maior ritmo mantido por 5 minutos completos.
func (a *activity) measure(now time.Time) (same, perMinute int) {
	for k, t := range a.in {
		if now.Sub(t) > activeFor {
			delete(a.in, k)
		}
	}
	for k, t := range a.saved {
		if now.Sub(t) > saveEvery {
			delete(a.saved, k)
		}
	}
	for c, who := range a.same {
		for k, t := range who {
			if now.Sub(t) > time.Hour {
				delete(who, k)
			}
		}
		if len(who) == 0 {
			delete(a.same, c)
		}
		same = max(same, len(who))
	}
	cur := now.Unix() / 60
	for m := range a.minutes {
		if cur-m > 15 {
			delete(a.minutes, m)
		}
	}
	for end := cur - 15 + speedMinutes; end <= cur; end++ {
		low := len(a.minutes[end])
		for m := end - speedMinutes + 1; m < end; m++ {
			low = min(low, len(a.minutes[m]))
		}
		perMinute = max(perMinute, low)
	}
	return
}
