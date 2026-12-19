// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inova-conecta-go/internal/authguard"
	"inova-conecta-go/internal/netguard"
	"inova-conecta-go/internal/serverconf"
)

// SetGuard liga o limite de tentativas com chave errada. trusted: há proxies
// de confiança configurados (TRUSTED_PROXIES).
func (s *Server) SetGuard(g *authguard.Guard, trusted bool) { s.guard, s.trustedProxies = g, trusted }

// statusWriter guarda o status da resposta (para contar os 401). Repassa
// Flush (SSE) e Unwrap (idioma e http.ResponseController).
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// sentKey diz se o pedido trouxe alguma chave (só esses contam como tentativa).
func sentKey(r *http.Request) bool {
	return strings.TrimSpace(r.Header.Get("apikey")) != "" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// openPath: rotas que abrem mesmo com o IP bloqueado (saúde e arquivos do
// painel; as chamadas do painel à API continuam bloqueadas).
func openPath(p string) bool {
	return p == "/health" || p == "/" || strings.HasPrefix(p, "/painel")
}

// withGuard bloqueia o IP depois de muitas chaves erradas (429) e conta cada
// 401 de quem mandou uma chave: API própria, API compatível, MCP e métricas.
func (s *Server) withGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.guard == nil || openPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		ip := s.guard.ClientIP(r)
		if blocked, until := s.guard.Blocked(ip); blocked {
			secs := int(time.Until(until).Seconds()) + 1
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeError(w, http.StatusTooManyRequests, fmt.Sprintf("muitas tentativas com chave inválida: este IP (%s) está bloqueado por mais %s. Desbloqueie no painel, aba Segurança", ip, waitText(w, secs)))
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == http.StatusUnauthorized && sentKey(r) {
			s.guard.Fail(ip, r.Method+" "+r.URL.Path)
		}
	})
}

func waitText(w http.ResponseWriter, secs int) string {
	if secs >= 120 {
		return fmt.Sprintf(tr(w, "%d min", "%d min"), (secs+59)/60)
	}
	return fmt.Sprintf(tr(w, "%d s", "%d s"), secs)
}

// ---------- rotas do painel de segurança ----------

type securityView struct {
	Settings       authguard.Settings `json:"settings"`
	Blocked        []authguard.Block  `json:"blocked"`
	ClientIP       string             `json:"clientIp"`
	TrustedProxies bool               `json:"trustedProxies"`
	WindowSeconds  int                `json:"windowSeconds"`
	// Bloqueio de endereços internos (SSRF): ligado e redes liberadas.
	Outbound serverconf.Outbound `json:"outbound"`
}

func (s *Server) securityView(r *http.Request) securityView {
	return securityView{
		Settings: s.guard.Settings(), Blocked: s.guard.Blocks(), ClientIP: s.guard.ClientIP(r),
		TrustedProxies: s.trustedProxies, WindowSeconds: int(authguard.Window.Seconds()),
		Outbound: serverconf.Outbound{Enabled: netguard.Enabled(), AllowNetworks: netguard.Allowed()},
	}
}

func (s *Server) getSecurity(w http.ResponseWriter, r *http.Request) {
	if s.guard == nil {
		writeError(w, http.StatusNotImplemented, "segurança indisponível")
		return
	}
	writeJSON(w, http.StatusOK, s.securityView(r))
}

func (s *Server) putSecurity(w http.ResponseWriter, r *http.Request) {
	if s.guard == nil {
		writeError(w, http.StatusNotImplemented, "segurança indisponível")
		return
	}
	cur := s.guard.Settings()
	var body struct {
		MaxFailures  *int      `json:"maxFailures"`
		BlockSeconds *int      `json:"blockSeconds"`
		AllowIPs     *[]string `json:"allowIPs"`
		// Bloqueio de endereços internos (SSRF).
		OutboundEnabled *bool     `json:"outboundEnabled"`
		OutboundAllow   *[]string `json:"outboundAllow"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.MaxFailures != nil {
		cur.MaxFailures = *body.MaxFailures
	}
	if body.BlockSeconds != nil {
		cur.BlockSeconds = *body.BlockSeconds
	}
	if body.AllowIPs != nil {
		cur.AllowIPs = *body.AllowIPs
	}
	if msg := authguard.Validate(cur); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	out := serverconf.Outbound{Enabled: netguard.Enabled(), AllowNetworks: netguard.Allowed()}
	if body.OutboundEnabled != nil {
		out.Enabled = *body.OutboundEnabled
	}
	if body.OutboundAllow != nil {
		out.AllowNetworks = *body.OutboundAllow
	}
	if err := netguard.Validate(out.AllowNetworks); err != nil {
		writeError(w, http.StatusBadRequest, "outboundAllow inválido: "+err.Error())
		return
	}
	if (body.OutboundEnabled != nil || body.OutboundAllow != nil) && s.flags == nil {
		writeError(w, http.StatusNotImplemented, "segurança indisponível")
		return
	}
	if err := s.guard.SetSettings(r.Context(), cur); err != nil {
		s.fail(w, err)
		return
	}
	if body.OutboundEnabled != nil || body.OutboundAllow != nil {
		if err := s.flags.SetOutbound(r.Context(), out); err != nil {
			s.fail(w, err)
			return
		}
		if out.Enabled {
			s.log.Info("bloqueio de endereços internos alterado pelo painel/API", "ligado", true, "redes_liberadas", len(out.AllowNetworks))
		} else {
			s.log.Warn("bloqueio de endereços internos DESLIGADO pelo painel/API: o serviço chama qualquer endereço")
		}
	}
	s.log.Info("regras do limite de tentativas alteradas pelo painel/API", "max_falhas", cur.MaxFailures, "bloqueio_segundos", cur.BlockSeconds, "ips_liberados", len(cur.AllowIPs))
	writeJSON(w, http.StatusOK, s.securityView(r))
}

func (s *Server) unblockIP(w http.ResponseWriter, r *http.Request) {
	if s.guard == nil {
		writeError(w, http.StatusNotImplemented, "segurança indisponível")
		return
	}
	ip := r.PathValue("ip")
	writeJSON(w, http.StatusOK, map[string]any{"ip": ip, "unblocked": s.guard.Unblock(ip)})
}
