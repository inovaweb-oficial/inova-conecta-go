// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package mcpsrv expõe o Inova Conecta Go como servidor MCP (Model Context
// Protocol) em /mcp, para uma IA operar as conexões: ver, diagnosticar, mudar
// configurações, conectar, reconectar e (com confirmação) apagar.
//
// Cada ferramenta chama a própria API HTTP por dentro, com a chave de quem está
// usando: valem as mesmas validações e limites (a chave de uma conexão só
// alcança aquela conexão). Chaves nunca aparecem nas respostas.
package mcpsrv

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/mcpaudit"
)

// Options configuram o servidor MCP.
type Options struct {
	GlobalKey string
	Version   string
	// Flags diz, a cada chamada, se o MCP está ligado e se é só leitura
	// (trocado pelo painel, sem reiniciar).
	Flags Flags
	// Audit guarda no banco tudo o que a IA fez (nil = só no log).
	Audit *mcpaudit.Store
}

// Flags é a chave de liga/desliga do MCP e a chave própria dele.
type Flags interface {
	MCPEnabled() bool
	MCPReadOnly() bool
	// CheckMCPKey confere a chave do MCP (gerada no painel; separada da GLOBAL_API_KEY).
	CheckMCPKey(key string) bool
}

// Server é o servidor MCP.
type Server struct {
	repo     *instances.Repository
	log      *slog.Logger
	opts     Options
	backend  http.Handler // a API (definida depois de montada)
	full     *mcp.Server  // todas as ferramentas
	readOnly *mcp.Server  // só as de leitura

	mu       sync.Mutex
	confirms map[string]confirmation
}

type ctxKey struct{}

// caller é quem está usando o MCP.
type caller struct {
	key        string // chave que chegou (identifica o código de confirmação)
	apiKey     string // chave usada nas chamadas à API por dentro
	instanceID string // vazio = chave do MCP (acesso total)
}

func New(repo *instances.Repository, log *slog.Logger, opts Options) *Server {
	s := &Server{repo: repo, log: log.With("origem", "mcp"), opts: opts, confirms: map[string]confirmation{}}
	impl := &mcp.Implementation{Name: "inova-conecta-go", Title: "Inova Conecta Go", Version: opts.Version}
	s.full = mcp.NewServer(impl, &mcp.ServerOptions{Instructions: instructions})
	s.readOnly = mcp.NewServer(impl, &mcp.ServerOptions{Instructions: instructions + "\nEste servidor está em modo só leitura: não há ferramentas de alteração."})
	s.registerTools(s.full, false)
	s.registerTools(s.readOnly, true)
	return s
}

// SetBackend liga o MCP à API já montada.
func (s *Server) SetBackend(h http.Handler) { s.backend = h }

// Register publica /mcp no roteador.
func (s *Server) Register(mux *http.ServeMux) {
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		if s.opts.Flags.MCPReadOnly() {
			return s.readOnly
		}
		return s.full
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux.Handle("/mcp", s.enabled(s.auth(h)))
}

// enabled responde 503 quando o MCP está desligado no painel.
func (s *Server) enabled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.opts.Flags.MCPEnabled() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"o MCP está desligado neste servidor (ligue no painel, na aba Servidor)"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// auth aceita "Authorization: Bearer <chave>" ou "apikey: <chave>".
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if key == "" {
			key = r.Header.Get("apikey")
		}
		key = strings.TrimSpace(key)
		c := caller{key: key, apiKey: key}
		switch {
		case key == "":
			mcpError(w, http.StatusUnauthorized, "chave de acesso ausente")
			return
		case s.opts.Flags.CheckMCPKey(key):
			// Chave do MCP: acesso total. Por dentro, as ferramentas chamam a API
			// com a chave global, que nunca sai do servidor.
			c.apiKey = s.opts.GlobalKey
		case subtle.ConstantTimeCompare([]byte(key), []byte(s.opts.GlobalKey)) == 1:
			// A chave global não vale aqui: se vazar para uma IA, trocar exige
			// reiniciar e derruba a API. A do MCP é revogada no painel, sem reiniciar.
			s.log.Warn("tentativa de usar a chave global no MCP")
			mcpError(w, http.StatusUnauthorized, "a chave global não vale no MCP: use a chave do MCP (gere no painel, aba Servidor) ou a chave de uma conexão")
			return
		default:
			inst, err := s.repo.FindByToken(r.Context(), key)
			if err != nil {
				mcpError(w, http.StatusUnauthorized, "chave de acesso inválida")
				return
			}
			c.instanceID = inst.ID
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, c)))
	})
}

func callerOf(ctx context.Context) caller {
	c, _ := ctx.Value(ctxKey{}).(caller)
	return c
}

// ---------- chamada à API por dentro ----------

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
func (r *recorder) WriteHeader(code int)        { r.status = code }

// call chama a API com a chave de quem usa o MCP (ou a chave informada).
func (s *Server) call(ctx context.Context, method, path string, body any, key ...string) (int, []byte, error) {
	if s.backend == nil {
		return 0, nil, errors.New("servidor MCP sem API ligada")
	}
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, path, rd)
	if err != nil {
		return 0, nil, err
	}
	k := callerOf(ctx).apiKey
	if len(key) > 0 {
		k = key[0]
	}
	req.Header.Set("apikey", k)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	s.backend.ServeHTTP(rec, req)
	return rec.status, rec.body.Bytes(), nil
}

// result transforma a resposta da API no resultado da ferramenta, sem chaves.
func (s *Server) result(ctx context.Context, tool, instance string, status int, body []byte, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		s.audit(ctx, tool, instance, "erro: "+err.Error())
		return errResult(err.Error()), nil, nil
	}
	text := strings.TrimSpace(string(body))
	var v any
	if json.Unmarshal(body, &v) == nil {
		v = mask(v)
		if b, err := json.MarshalIndent(v, "", "  "); err == nil {
			text = string(b)
		}
	}
	if text == "" {
		text = "ok"
	}
	if status >= 400 {
		s.audit(ctx, tool, instance, fmt.Sprintf("erro %d", status))
		return errResult(fmt.Sprintf("a API respondeu %d: %s", status, text)), nil, nil
	}
	s.audit(ctx, tool, instance, "ok")
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

func errResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

func textResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// mask troca o valor de campos de chave por "***".
func mask(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			lk := strings.ToLower(k)
			if lk == "token" || lk == "instancetoken" || lk == "apikey" || lk == "password" || lk == "accesskey" {
				t[k] = "***"
				continue
			}
			t[k] = mask(val)
		}
	case []any:
		for i := range t {
			t[i] = mask(t[i])
		}
	}
	return v
}

// audit registra toda ação feita pela IA: no log e no banco (ic_mcp_audit,
// 90 dias, para auditar depois em GET /server/mcp-audit e no painel).
func (s *Server) audit(ctx context.Context, tool, instance, outcome string) {
	who := s.callerName(ctx)
	s.log.Info("ação do MCP", "ferramenta", tool, "instancia", instance, "quem", who, "resultado", outcome)
	s.opts.Audit.Add(mcpaudit.Entry{Tool: tool, Instance: instance, Caller: who, Outcome: outcome})
}

// callerName descreve quem chamou, sem a chave.
func (s *Server) callerName(ctx context.Context) string {
	c := callerOf(ctx)
	if c.instanceID == "" {
		return "chave do MCP"
	}
	if inst, err := s.repo.Get(ctx, c.instanceID); err == nil {
		return "chave da conexão " + inst.Name
	}
	return "chave da conexão " + c.instanceID
}

// ---------- conexão pelo nome ou ID ----------

// resolve acha a conexão pela ID ou pelo nome. Com a chave de uma conexão, é
// sempre ela (o parâmetro pode vir vazio).
func (s *Server) resolve(ctx context.Context, ref string) (instances.Instance, error) {
	c := callerOf(ctx)
	ref = strings.TrimSpace(ref)
	if c.instanceID != "" {
		inst, err := s.repo.Get(ctx, c.instanceID)
		if err != nil {
			return inst, err
		}
		if ref != "" && ref != inst.ID && !strings.EqualFold(ref, inst.Name) {
			return inst, errors.New("esta chave só dá acesso à conexão " + inst.Name)
		}
		return inst, nil
	}
	if ref == "" {
		return instances.Instance{}, errors.New("informe a conexão (nome ou ID); use listar_conexoes para ver")
	}
	if inst, err := s.repo.Get(ctx, ref); err == nil {
		return inst, nil
	}
	list, err := s.repo.List(ctx)
	if err != nil {
		return instances.Instance{}, err
	}
	var found []instances.Instance
	for _, i := range list {
		if strings.EqualFold(i.Name, ref) {
			found = append(found, i)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return instances.Instance{}, fmt.Errorf("conexão %q não encontrada", ref)
	}
	ids := []string{}
	for _, i := range found {
		ids = append(ids, i.ID)
	}
	return instances.Instance{}, fmt.Errorf("há %d conexões chamadas %q; use a ID: %s", len(found), ref, strings.Join(ids, ", "))
}

// ---------- confirmação das ações destrutivas ----------

type confirmation struct {
	tool, instanceID, callerKey string
	expires                     time.Time
}

// needConfirm devolve true quando a ação pode seguir; senão, o resultado com o
// código que a IA deve mostrar ao usuário.
func (s *Server) needConfirm(ctx context.Context, tool string, inst instances.Instance, code, what string) (bool, *mcp.CallToolResult) {
	return s.needConfirmTarget(ctx, tool, inst.ID, inst.Name, "Conexão", code, what)
}

// needConfirmTarget confirma uma ação sobre qualquer alvo (conexão, servidor,
// fila). A confirmação acontece SÓ na conversa: a IA mostra o resumo ao usuário
// e chama de novo com o código; não há passo no painel.
func (s *Server) needConfirmTarget(ctx context.Context, tool, targetID, targetName, targetLabel, code, what string) (bool, *mcp.CallToolResult) {
	c := callerOf(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.confirms {
		if now.After(v.expires) {
			delete(s.confirms, k)
		}
	}
	if code = strings.ToUpper(strings.TrimSpace(code)); code != "" {
		if v, ok := s.confirms[code]; ok && v.tool == tool && v.instanceID == targetID && v.callerKey == c.key {
			delete(s.confirms, code)
			return true, nil
		}
		return false, errResult("código de confirmação inválido ou vencido; chame de novo sem o código para gerar outro")
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	code = fmt.Sprintf("%X-%X", b[:2], b[2:])
	s.confirms[code] = confirmation{tool: tool, instanceID: targetID, callerKey: c.key, expires: now.Add(2 * time.Minute)}
	s.audit(ctx, tool, targetName, "confirmação pedida")
	return false, textResult(fmt.Sprintf(
		"CONFIRMAÇÃO NECESSÁRIA (nada foi feito ainda).\nAção: %s\n%s: %s (%s)\n\n"+
			"Mostre isto ao usuário e só continue se ele autorizar. Para executar, chame %s de novo com confirmacao=%q (vale 2 minutos).",
		what, targetLabel, targetName, targetID, tool, code))
}

const instructions = `Servidor MCP do Inova Conecta Go: conexões de WhatsApp (aparelho conectado) usadas por um sistema de atendimento.
Para investigar um problema de conexão, comece por diagnosticar_conexao (checklist com o que fazer), depois ver_logs e ver_historico.
Status: connected (no ar), qr (esperando QR), reconnecting (caiu e está voltando), disconnected (parada), logged_out (saiu pelo celular: precisa parear de novo), qr_expired (4 QR sem leitura: pedir conectar de novo).
Servidor (só com a chave do MCP): ver_recursos (CPU, memória, disco), ver_filas_rabbitmq (tamanho, consumidores, mensagens paradas), ver_configuracoes_servidor / alterar_configuracoes_servidor (ex.: limite das filas), ver_auditoria_mcp (tudo o que a IA fez).
Risco de bloqueio: ver_saude_numero (verde, amarelo ou vermelho, com o que fazer). Alertas: ver_alertas, alterar_alertas, testar_alerta. Backup: listar_backups, fazer_backup, alterar_backup; baixar, restaurar e mudar de servidor só no painel, aba Backup.
Ações que pedem autorização (gerar_nova_chave, sair_do_aparelho, apagar_conexao, esvaziar_fila, reiniciar_servico, postar_story, apagar_story, apagar_backup, retomar_conexoes) exigem um código de confirmação: mostre o resumo ao usuário NA CONVERSA e só chame de novo com o código depois da autorização dele (não existe passo no painel).
Fila cheia quase sempre é consumidor parado (consumers 0): avise o usuário antes de sugerir esvaziar.
Nunca invente números de telefone para mensagem de teste: peça ao usuário.`

// mcpError responde um erro em JSON (o texto vai escapado).
func mcpError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
