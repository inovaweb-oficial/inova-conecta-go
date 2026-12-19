// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package live avisa o painel, em tempo real, que algo mudou numa conexão
// (criada, apagada, status, configuração), venha a mudança do painel, da API,
// do MCP ou da própria conexão. O painel recebe por SSE (GET /server/events)
// e recarrega o que estiver na tela.
package live

import "sync"

// Event é uma mudança: Kind "instance" (ID da conexão) ou "resync" (perdeu
// avisos: recarregar tudo).
type Event struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
}

// Hub distribui os avisos para quem está ouvindo.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

func New() *Hub { return &Hub{subs: map[chan Event]struct{}{}} }

// Subscribe devolve o canal de avisos e a função para sair.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

// InstanceChanged avisa que a conexão id mudou. Nunca bloqueia: quem estiver
// atrasado recebe um "resync" no lugar dos avisos perdidos.
func (h *Hub) InstanceChanged(id string) {
	if h == nil {
		return
	}
	h.publish(Event{Kind: "instance", ID: id})
}

func (h *Hub) publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
			// Fila cheia: troca o mais antigo por um resync (o painel recarrega tudo).
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- Event{Kind: "resync"}:
			default:
			}
		}
	}
}

// Listeners diz quantos painéis estão ouvindo.
func (h *Hub) Listeners() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
