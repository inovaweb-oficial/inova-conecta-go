// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"context"
	"net/http"

	"inova-conecta-go/internal/queuelimit"
	"inova-conecta-go/internal/serverconf"
)

// SetFlags liga as configurações do servidor trocadas pelo painel.
func (s *Server) SetFlags(f *serverconf.Flags) { s.flags = f }

// SetQueueLimiter liga o limite de mensagens por fila do RabbitMQ.
func (s *Server) SetQueueLimiter(l *queuelimit.Limiter) { s.limiter = l }

// maxQueueLength é o teto aceito (bem acima do uso normal).
const maxQueueLength = 10_000_000

type serverSettings struct {
	MCPEnabled  bool `json:"mcpEnabled"`
	MCPReadOnly bool `json:"mcpReadOnly"`
	// Mensagens por fila do RabbitMQ (0 = sem limite). Passou: descarta as mais antigas.
	QueueMaxLength int `json:"queueMaxLength"`
	// Chave própria do MCP (sem revelar a chave).
	MCPKey serverconf.MCPKeyInfo `json:"mcpKey"`
}

// serverSettingsInput: campo ausente mantém o valor atual.
type serverSettingsInput struct {
	MCPEnabled     *bool `json:"mcpEnabled"`
	MCPReadOnly    *bool `json:"mcpReadOnly"`
	QueueMaxLength *int  `json:"queueMaxLength"`
}

func (s *Server) currentSettings() serverSettings {
	if s.flags == nil {
		return serverSettings{MCPEnabled: s.info.MCP, MCPReadOnly: s.info.MCPReadOnly}
	}
	return serverSettings{MCPEnabled: s.flags.MCPEnabled(), MCPReadOnly: s.flags.MCPReadOnly(), QueueMaxLength: s.flags.QueueMaxLength(), MCPKey: s.flags.MCPKey()}
}

func (s *Server) getServerSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.currentSettings())
}

// putServerSettings troca o MCP na hora (vale também depois de reiniciar).
func (s *Server) putServerSettings(w http.ResponseWriter, r *http.Request) {
	if s.flags == nil {
		writeError(w, http.StatusNotImplemented, "configurações do servidor indisponíveis")
		return
	}
	var body serverSettingsInput
	if !readJSON(w, r, &body) {
		return
	}
	cur := s.currentSettings()
	if body.QueueMaxLength != nil && (*body.QueueMaxLength < 0 || *body.QueueMaxLength > maxQueueLength) {
		writeError(w, http.StatusBadRequest, "queueMaxLength precisa ser de 0 (sem limite) a 10000000")
		return
	}
	if body.MCPEnabled != nil || body.MCPReadOnly != nil {
		enabled, readOnly := cur.MCPEnabled, cur.MCPReadOnly
		if body.MCPEnabled != nil {
			enabled = *body.MCPEnabled
		}
		if body.MCPReadOnly != nil {
			readOnly = *body.MCPReadOnly
		}
		if err := s.flags.SetMCP(r.Context(), enabled, readOnly); err != nil {
			s.fail(w, err)
			return
		}
		s.log.Info("configurações do servidor alteradas pelo painel/API", "mcp", enabled, "mcp_somente_leitura", readOnly)
	}
	if body.QueueMaxLength != nil && *body.QueueMaxLength != cur.QueueMaxLength {
		n := *body.QueueMaxLength
		if n > 0 && s.limiter == nil {
			writeError(w, http.StatusBadRequest, "limite das filas precisa do RabbitMQ (AMQP_URL)")
			return
		}
		// Primeiro o RabbitMQ: se a política não gravar, nada muda.
		if err := s.limiter.Want(r.Context(), n); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		if err := s.flags.SetQueueMaxLength(r.Context(), n); err != nil {
			s.fail(w, err)
			return
		}
		go s.limiter.Check(context.WithoutCancel(r.Context()))
		s.log.Info("limite das filas do RabbitMQ alterado pelo painel/API", "max_mensagens_por_fila", n)
	}
	writeJSON(w, http.StatusOK, s.currentSettings())
}

// ---------- chave do MCP ----------
// Separada da GLOBAL_API_KEY: o /mcp não aceita a global. Gerar uma nova
// invalida a anterior na hora; revogar deixa o MCP só com chaves de conexão.
// Nada disso reinicia o serviço nem afeta a API.

func (s *Server) getMCPKey(w http.ResponseWriter, _ *http.Request) {
	if s.flags == nil {
		writeError(w, http.StatusNotImplemented, "chave do MCP indisponível")
		return
	}
	writeJSON(w, http.StatusOK, s.flags.MCPKey())
}

// newMCPKey gera (ou troca) a chave do MCP e a devolve uma única vez.
func (s *Server) newMCPKey(w http.ResponseWriter, r *http.Request) {
	if s.flags == nil {
		writeError(w, http.StatusNotImplemented, "chave do MCP indisponível")
		return
	}
	replaced := s.flags.MCPKey().Configured
	key, err := s.flags.NewMCPKey(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.log.Info("chave do MCP gerada pelo painel/API", "substituiu_a_anterior", replaced)
	info := s.flags.MCPKey()
	writeJSON(w, http.StatusCreated, map[string]any{"key": key, "createdAt": info.CreatedAt, "hint": info.Hint, "replaced": replaced})
}

func (s *Server) revokeMCPKey(w http.ResponseWriter, r *http.Request) {
	if s.flags == nil {
		writeError(w, http.StatusNotImplemented, "chave do MCP indisponível")
		return
	}
	had := s.flags.MCPKey().Configured
	if err := s.flags.RevokeMCPKey(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	s.log.Info("chave do MCP revogada pelo painel/API", "havia_chave", had)
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": had})
}
