// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// formatNumber aplica as regras de número por país (formatJid=true):
//   - Brasil (55 + DDD + 9 dígitos = 13): DDD 31 ou maior com celular
//     começando em 7, 8 ou 9 perde o 9º dígito (é como a conta existe lá);
//   - México (52 1 ...) e Argentina (54 9 ...): tira o dígito de celular.
func formatNumber(digits string) string {
	if len(digits) == 13 {
		switch digits[:2] {
		case "52":
			if digits[2] == '1' {
				return digits[:2] + digits[3:]
			}
		case "54":
			if digits[2] == '9' {
				return digits[:2] + digits[3:]
			}
		case "55":
			ddd, err := strconv.Atoi(digits[2:4])
			if err == nil && ddd >= 31 && digits[4] >= '7' {
				return digits[:4] + digits[5:]
			}
		}
	}
	return digits
}

// withNinthDigit: celular brasileiro escrito sem o 9 (55 + DDD + 8 dígitos
// começando em 6 a 9) ganha o 9. Contas novas só existem com ele; fixo
// (começa em 2 a 5) fica como está.
func withNinthDigit(digits string) string {
	if len(digits) == 12 && digits[:2] == "55" && digits[4] >= '6' {
		return digits[:4] + "9" + digits[4:]
	}
	return digits
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isSpecialJID: grupo, lista de transmissão, canal e LID vão como vieram.
func isSpecialJID(s string) bool {
	return strings.Contains(s, "@g.us") || strings.Contains(s, "@broadcast") ||
		strings.Contains(s, "@newsletter") || strings.Contains(s, "@lid")
}

// parseLoose converte sem consultar o servidor: JID completo vai como veio;
// número vira <número>@s.whatsapp.net (com as regras de país se format=true).
func parseLoose(number string, format bool) (types.JID, error) {
	number = strings.TrimSpace(number)
	if number == "" {
		return types.JID{}, errors.New("number is required")
	}
	if strings.Contains(number, "@") {
		user, server, _ := strings.Cut(number, "@")
		if server == types.DefaultUserServer {
			user = onlyDigits(strings.Split(user, ":")[0])
			if format {
				user = formatNumber(user)
			}
			return types.NewJID(user, server), nil
		}
		jid, err := types.ParseJID(strings.TrimPrefix(number, "+"))
		if err != nil {
			return types.JID{}, fmt.Errorf("invalid phone number: %s", number)
		}
		return jid, nil
	}
	// Grupo antigo escrito sem o @g.us: "5511...-1600000000" ou id longo.
	clean := strings.NewReplacer(" ", "", "+", "", "(", "", ")", "").Replace(strings.Split(number, ":")[0])
	if (strings.Contains(clean, "-") && len(clean) >= 24) || len(onlyDigits(clean)) >= 18 {
		id := strings.Map(func(r rune) rune {
			if (r >= '0' && r <= '9') || r == '-' {
				return r
			}
			return -1
		}, clean)
		return types.NewJID(id, types.GroupServer), nil
	}
	digits := onlyDigits(clean)
	if digits == "" {
		return types.JID{}, fmt.Errorf("invalid phone number: %s", number)
	}
	if format {
		digits = formatNumber(digits)
	}
	return types.NewJID(digits, types.DefaultUserServer), nil
}

// recipientCache guarda o resultado da checagem de número por 30 min (e o
// "não tem conta" por 5 min), para não perguntar ao servidor a cada envio.
type recipientCache struct {
	mu    sync.Mutex
	items map[string]recipientEntry
}

type recipientEntry struct {
	jid     types.JID
	found   bool
	expires time.Time
}

func newRecipientCache() *recipientCache {
	return &recipientCache{items: map[string]recipientEntry{}}
}

func (c *recipientCache) get(key string) (recipientEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok || time.Now().After(e.expires) {
		return recipientEntry{}, false
	}
	return e, true
}

func (c *recipientCache) put(key string, e recipientEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) > 50000 {
		c.items = map[string]recipientEntry{}
	}
	c.items[key] = e
}

// resolveRecipient acha o destinatário de um envio. Número comum: pergunta ao
// servidor se tem conta, primeiro como veio e depois com as regras de país, e
// usa o número que o servidor devolveu. Se a pergunta falhar (rede), segue
// com o número montado.
func (h *Handler) resolveRecipient(ctx context.Context, client *whatsmeow.Client, instanceID, number string, formatJid *bool) (types.JID, error) {
	number = strings.TrimSpace(number)
	format := formatJid == nil || *formatJid
	if isSpecialJID(number) || !h.checkExists {
		return parseLoose(number, format)
	}
	// Grupo escrito sem o @g.us não é telefone: não há conta para conferir.
	if jid, err := parseLoose(number, format); err == nil && jid.Server == types.GroupServer {
		return jid, nil
	}
	raw := onlyDigits(strings.Split(strings.Split(number, "@")[0], ":")[0])
	if raw == "" {
		return types.JID{}, fmt.Errorf("invalid phone number: %s", number)
	}
	key := instanceID + "|" + raw
	if e, ok := h.recipients.get(key); ok {
		if !e.found {
			return types.JID{}, fmt.Errorf("number %s is not registered on WhatsApp", number)
		}
		return e.jid, nil
	}

	candidates := []string{raw}
	if f := formatNumber(raw); f != raw {
		candidates = append(candidates, f)
	}
	if w := withNinthDigit(raw); w != raw {
		candidates = append(candidates, w)
	}
	for _, c := range candidates {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		resp, err := client.IsOnWhatsApp(cctx, []string{"+" + c})
		cancel()
		if err != nil {
			h.log.Warn("checagem de número falhou; enviando sem conferir", "erro", err)
			return parseLoose(number, format)
		}
		for _, item := range resp {
			if item.IsIn {
				jid := item.JID.ToNonAD()
				h.recipients.put(key, recipientEntry{jid: jid, found: true, expires: time.Now().Add(30 * time.Minute)})
				return jid, nil
			}
		}
	}
	h.recipients.put(key, recipientEntry{found: false, expires: time.Now().Add(5 * time.Minute)})
	return types.JID{}, fmt.Errorf("number %s is not registered on WhatsApp", number)
}
