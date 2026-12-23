// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package mcpsrv

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func ptr[T any](v T) *T { return &v }

var (
	readOnly    = &mcp.ToolAnnotations{ReadOnlyHint: true}
	change      = &mcp.ToolAnnotations{DestructiveHint: ptr(false)}
	destructive = &mcp.ToolAnnotations{DestructiveHint: ptr(true)}
)

// ---------- entradas ----------

type vazio struct{}

type porConexao struct {
	Conexao string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão (com a chave de uma conexão pode ficar vazio)"`
}

type logsIn struct {
	Conexao string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão; vazio = todas (só com a chave do MCP)"`
	Nivel   string `json:"nivel,omitempty" jsonschema:"nível mínimo: debug, info, warn ou error (padrão info)"`
	Busca   string `json:"busca,omitempty" jsonschema:"trecho para procurar no texto"`
	Periodo string `json:"periodo,omitempty" jsonschema:"janela de tempo como 15m, 1h, 6h (padrão 1h)"`
	Limite  int    `json:"limite,omitempty" jsonschema:"máximo de registros (padrão 100, até 1000)"`
}

type historicoIn struct {
	Conexao string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão"`
	Limite  int    `json:"limite,omitempty" jsonschema:"máximo de mudanças (padrão 30)"`
}

type numerosIn struct {
	Conexao string   `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão que faz a consulta"`
	Numeros []string `json:"numeros" jsonschema:"números com DDI, só dígitos (ex.: 5511999998888)"`
}

type criarIn struct {
	Nome     string   `json:"nome" jsonschema:"nome da conexão: letras, números, ponto, hífen ou sublinhado"`
	Empresa  string   `json:"empresa,omitempty" jsonschema:"empresa dona da conexão (vai em todo evento)"`
	Webhook  string   `json:"webhook,omitempty" jsonschema:"URL do webhook (opcional)"`
	Eventos  []string `json:"eventos,omitempty" jsonschema:"eventos assinados (ex.: MESSAGE, CONNECTION); vazio = padrão"`
	RabbitMQ bool     `json:"rabbitmq,omitempty" jsonschema:"publicar também no RabbitMQ"`
}

type configIn struct {
	Conexao            string    `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão"`
	Empresa            *string   `json:"empresa,omitempty" jsonschema:"empresa (tenant)"`
	Webhook            *string   `json:"webhook,omitempty" jsonschema:"URL do webhook; texto vazio desliga"`
	Eventos            *[]string `json:"eventos,omitempty" jsonschema:"lista completa de eventos assinados (substitui a atual); ALL = todos"`
	RabbitMQ           *bool     `json:"rabbitmq,omitempty" jsonschema:"publicar no RabbitMQ"`
	SempreOnline       *bool     `json:"sempreOnline,omitempty" jsonschema:"aparecer como online"`
	RejeitarChamadas   *bool     `json:"rejeitarChamadas,omitempty" jsonschema:"recusar chamadas de voz e vídeo"`
	MensagemChamada    *string   `json:"mensagemChamada,omitempty" jsonschema:"mensagem enviada a quem ligou quando a chamada é recusada"`
	MarcarComoLida     *bool     `json:"marcarComoLida,omitempty" jsonschema:"marcar como lidas as mensagens recebidas"`
	IgnorarGrupos      *bool     `json:"ignorarGrupos,omitempty" jsonschema:"não enviar eventos de grupos"`
	IgnorarStatusStory *bool     `json:"ignorarStatus,omitempty" jsonschema:"não enviar eventos de status (stories)"`
}

type renomearIn struct {
	Conexao  string `json:"conexao,omitempty" jsonschema:"nome atual ou ID da conexão"`
	NovoNome string `json:"novoNome" jsonschema:"nome novo: 1 a 64 letras, números, ponto, hífen ou sublinhado"`
}

type proxyIn struct {
	Conexao   string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão"`
	Protocolo string `json:"protocolo,omitempty" jsonschema:"http, https ou socks5 (padrão http)"`
	Host      string `json:"host" jsonschema:"endereço do proxy; vazio remove o proxy"`
	Porta     string `json:"porta,omitempty" jsonschema:"porta do proxy (1 a 65535)"`
	Usuario   string `json:"usuario,omitempty" jsonschema:"usuário do proxy"`
	Senha     string `json:"senha,omitempty" jsonschema:"senha do proxy (vazio mantém a guardada)"`
}

type conectarIn struct {
	Conexao  string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão"`
	Telefone string `json:"telefone,omitempty" jsonschema:"número com DDI para receber um código de pareamento em vez de QR"`
}

type testeIn struct {
	Conexao string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão que envia"`
	Para    string `json:"para" jsonschema:"número de destino com DDI, informado pelo usuário"`
	Texto   string `json:"texto,omitempty" jsonschema:"texto da mensagem (padrão: mensagem de teste)"`
}

type confirmaIn struct {
	Confirmacao string `json:"confirmacao,omitempty" jsonschema:"código de confirmação devolvido pela primeira chamada, depois que o usuário autorizou na conversa"`
}

type filaIn struct {
	Fila        string `json:"fila" jsonschema:"nome exato da fila (veja ver_filas_rabbitmq)"`
	Confirmacao string `json:"confirmacao,omitempty" jsonschema:"código de confirmação devolvido pela primeira chamada, depois que o usuário autorizou na conversa"`
}

type servidorConfigIn struct {
	LimiteFilas *int `json:"limiteFilas,omitempty" jsonschema:"máximo de mensagens por fila do RabbitMQ (0 = sem limite; passou, descarta as mais antigas)"`
}

type auditoriaIn struct {
	Limite int    `json:"limite,omitempty" jsonschema:"máximo de registros (padrão 50, até 1000)"`
	Busca  string `json:"busca,omitempty" jsonschema:"trecho do nome da ferramenta ou da conexão"`
}

type destrutivaIn struct {
	Conexao     string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão"`
	Confirmacao string `json:"confirmacao,omitempty" jsonschema:"código de confirmação devolvido pela primeira chamada, depois que o usuário autorizou"`
}

// ---------- registro ----------

func (s *Server) registerTools(srv *mcp.Server, readOnlyMode bool) {

	// Leitura
	mcp.AddTool(srv, &mcp.Tool{Name: "status_servidor", Title: "Status do servidor", Annotations: readOnly,
		Description: "Versão, tempo no ar, memória, conexões por status, RabbitMQ, eventos parados na fila e configurações do servidor. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			st, b, err := s.call(ctx, http.MethodGet, "/server/status", nil)
			return s.result(ctx, "status_servidor", "", st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "listar_conexoes", Title: "Listar conexões", Annotations: readOnly,
		Description: "Lista as conexões com status, número, nome do perfil e configurações. Com a chave de uma conexão, mostra só ela."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			if id := callerOf(ctx).instanceID; id != "" {
				st, b, err := s.call(ctx, http.MethodGet, "/instances/"+id, nil)
				return s.result(ctx, "listar_conexoes", "", st, b, err)
			}
			st, b, err := s.call(ctx, http.MethodGet, "/instances", nil)
			return s.result(ctx, "listar_conexoes", "", st, b, err)
		})

	s.instanceTool(srv, "ver_conexao", "Ver conexão", readOnly, "Dados de uma conexão: status, motivo, número, perfil, webhook, eventos, RabbitMQ, opções e proxy.",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodGet, "/instances/"+id, nil)
		})

	s.instanceTool(srv, "diagnosticar_conexao", "Diagnosticar conexão", readOnly,
		"Checklist da conexão (sessão, se está no ar, quedas em 24 h, webhook respondendo, RabbitMQ, eventos parados, proxy, erros recentes) com o que fazer em cada problema, mais histórico e logs recentes. Comece por aqui.",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodGet, "/instances/"+id+"/diagnostics", nil)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "ver_historico", Title: "Histórico de status", Annotations: readOnly,
		Description: "Mudanças de status da conexão nos últimos 7 dias (conectou, caiu, QR, saiu do aparelho...), da mais recente para a mais antiga."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in historicoIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			limit := in.Limite
			if limit <= 0 {
				limit = 30
			}
			st, b, err := s.call(ctx, http.MethodGet, "/instances/"+inst.ID+"/history?limit="+itoa(limit), nil)
			return s.result(ctx, "ver_historico", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "ver_logs", Title: "Ver logs", Annotations: readOnly,
		Description: "Últimos registros de log do servidor (sem senhas nem chaves), filtrados por conexão, nível, texto e período."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in logsIn) (*mcp.CallToolResult, any, error) {
			q := url.Values{}
			q.Set("level", firstNonEmpty(in.Nivel, "info"))
			q.Set("since", firstNonEmpty(in.Periodo, "1h"))
			if in.Busca != "" {
				q.Set("q", in.Busca)
			}
			limit := in.Limite
			if limit <= 0 {
				limit = 100
			}
			q.Set("limit", itoa(limit))
			path := "/logs?" + q.Encode()
			name := ""
			if in.Conexao != "" || callerOf(ctx).instanceID != "" {
				inst, err := s.resolve(ctx, in.Conexao)
				if err != nil {
					return errResult(err.Error()), nil, nil
				}
				path, name = "/instances/"+inst.ID+"/logs?"+q.Encode(), inst.Name
			}
			st, b, err := s.call(ctx, http.MethodGet, path, nil)
			return s.result(ctx, "ver_logs", name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "ver_fila_saida", Title: "Eventos parados", Annotations: readOnly,
		Description: "Eventos que não chegaram ao webhook ou ao RabbitMQ e esperam na fila de saída (por conexão e destino), com o último erro. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in porConexao) (*mcp.CallToolResult, any, error) {
			path := "/outbox"
			if in.Conexao != "" {
				inst, err := s.resolve(ctx, in.Conexao)
				if err != nil {
					return errResult(err.Error()), nil, nil
				}
				path += "?instance=" + url.QueryEscape(inst.ID)
			}
			st, b, err := s.call(ctx, http.MethodGet, path, nil)
			return s.result(ctx, "ver_fila_saida", in.Conexao, st, b, err)
		})

	s.instanceTool(srv, "ver_qr", "Ver QR code", readOnly,
		"Texto do QR code atual e a contagem (x de 4). Para ler, a pessoa deve abrir o painel em Conexões > Conectar; o texto serve para gerar a imagem.",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodGet, "/instances/"+id+"/qr", nil)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "conferir_numeros", Title: "Conferir números", Annotations: readOnly,
		Description: "Confere se números têm conta no WhatsApp (devolve o número certo, com ou sem o 9º dígito, e o LID). A conexão precisa estar no ar."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in numerosIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			key, err := s.instanceKey(ctx, inst.ID)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPost, "/user/check", map[string]any{"number": in.Numeros, "formatJid": true}, key)
			return s.result(ctx, "conferir_numeros", inst.Name, st, b, err)
		})

	// Servidor (leitura; as rotas exigem a chave do MCP)
	mcp.AddTool(srv, &mcp.Tool{Name: "ver_recursos", Title: "CPU, memória e disco", Annotations: readOnly,
		Description: "Uso de CPU e memória do serviço, do contêiner (limites do Docker) e da máquina, e espaço em disco. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			st, b, err := s.call(ctx, http.MethodGet, "/server/resources", nil)
			return s.result(ctx, "ver_recursos", "", st, b, err)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "ver_filas_rabbitmq", Title: "Filas do RabbitMQ", Annotations: readOnly,
		Description: "Filas do RabbitMQ com mensagens (total, prontas, sem confirmação), consumidores e estado, as maiores primeiro, e o limite por fila. consumers 0 com mensagens acumulando = ninguém lendo. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			st, b, err := s.call(ctx, http.MethodGet, "/server/queues", nil)
			return s.result(ctx, "ver_filas_rabbitmq", "", st, b, err)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "ver_configuracoes_servidor", Title: "Configurações do servidor", Annotations: readOnly,
		Description: "Configurações do servidor que mudam sem reiniciar: MCP ligado/só leitura e limite de mensagens por fila do RabbitMQ. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			st, b, err := s.call(ctx, http.MethodGet, "/server/settings", nil)
			return s.result(ctx, "ver_configuracoes_servidor", "", st, b, err)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "ver_auditoria_mcp", Title: "Auditoria do MCP", Annotations: readOnly,
		Description: "Tudo o que a IA fez pelo MCP (ferramenta, conexão, quem chamou, resultado, quando), mais recentes primeiro. Guardado por 90 dias. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in auditoriaIn) (*mcp.CallToolResult, any, error) {
			limit := in.Limite
			if limit <= 0 {
				limit = 50
			}
			path := "/server/mcp-audit?limit=" + itoa(limit)
			if q := strings.TrimSpace(in.Busca); q != "" {
				path += "&q=" + url.QueryEscape(q)
			}
			st, b, err := s.call(ctx, http.MethodGet, path, nil)
			return s.result(ctx, "ver_auditoria_mcp", "", st, b, err)
		})

	s.registerOpsRead(srv)

	if readOnlyMode {
		return
	}
	s.registerOpsWrite(srv)

	// Alteração
	mcp.AddTool(srv, &mcp.Tool{Name: "criar_conexao", Title: "Criar conexão", Annotations: change,
		Description: "Cria uma conexão (só com a chave do MCP). Depois use conectar para gerar o QR. A chave criada não é mostrada aqui: veja no painel."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in criarIn) (*mcp.CallToolResult, any, error) {
			body := map[string]any{"name": in.Nome, "tenant": in.Empresa, "webhookUrl": in.Webhook, "events": in.Eventos, "rabbitmq": in.RabbitMQ}
			st, b, err := s.call(ctx, http.MethodPost, "/instances", body)
			return s.result(ctx, "criar_conexao", in.Nome, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "alterar_configuracoes", Title: "Alterar configurações", Annotations: change,
		Description: "Muda só os campos informados: empresa, webhook, eventos, RabbitMQ e opções (sempre online, rejeitar chamadas, marcar como lida, ignorar grupos/status). Vale na hora."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in configIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			cur := inst.Settings
			body := map[string]any{
				"tenant": inst.Tenant, "webhookUrl": cur.WebhookURL, "events": cur.Events, "rabbitmq": cur.RabbitMQ,
				"alwaysOnline": cur.AlwaysOnline, "rejectCall": cur.RejectCall, "msgRejectCall": cur.MsgRejectCall,
				"readMessages": cur.ReadMessages, "ignoreGroups": cur.IgnoreGroups, "ignoreStatus": cur.IgnoreStatus,
			}
			setIf(body, "tenant", in.Empresa)
			setIf(body, "webhookUrl", in.Webhook)
			setIf(body, "events", in.Eventos)
			setIf(body, "rabbitmq", in.RabbitMQ)
			setIf(body, "alwaysOnline", in.SempreOnline)
			setIf(body, "rejectCall", in.RejeitarChamadas)
			setIf(body, "msgRejectCall", in.MensagemChamada)
			setIf(body, "readMessages", in.MarcarComoLida)
			setIf(body, "ignoreGroups", in.IgnorarGrupos)
			setIf(body, "ignoreStatus", in.IgnorarStatusStory)
			st, b, err := s.call(ctx, http.MethodPut, "/instances/"+inst.ID+"/settings", body)
			return s.result(ctx, "alterar_configuracoes", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "renomear_conexao", Title: "Renomear conexão", Annotations: change,
		Description: "Troca o nome da conexão sem desconectar (ID, chave e sessão continuam). Com RabbitMQ no formato padrão, as filas levam o nome: os eventos passam a sair em filas com o nome novo. Avise o usuário se o sistema dele lê filas com nome fixo."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in renomearIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPut, "/instances/"+inst.ID+"/name", map[string]any{"name": in.NovoNome})
			return s.result(ctx, "renomear_conexao", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "alterar_proxy", Title: "Alterar proxy", Annotations: change,
		Description: "Grava ou remove (host vazio) o proxy da conexão. Vale a partir da próxima conexão: depois use reconectar."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in proxyIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			body := map[string]any{"protocol": in.Protocolo, "host": in.Host, "port": in.Porta, "username": in.Usuario, "password": in.Senha}
			st, b, err := s.call(ctx, http.MethodPut, "/instances/"+inst.ID+"/proxy", body)
			return s.result(ctx, "alterar_proxy", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "conectar", Title: "Conectar", Annotations: change,
		Description: "Abre a conexão. Com sessão salva, volta sozinha; sem sessão, gera QR (até 4) ou, com telefone, um código de pareamento para digitar no celular."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in conectarIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			body := map[string]any{}
			if p := strings.TrimSpace(in.Telefone); p != "" {
				body["phone"] = p
			}
			st, b, err := s.call(ctx, http.MethodPost, "/instances/"+inst.ID+"/connect", body)
			return s.result(ctx, "conectar", inst.Name, st, b, err)
		})

	s.instanceTool(srv, "desconectar", "Desconectar", change, "Desliga a conexão e mantém a sessão (volta sem QR com conectar). Não volta sozinha ao reiniciar o serviço.",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodPost, "/instances/"+id+"/disconnect", nil)
		})

	s.instanceTool(srv, "reconectar", "Reconectar", change, "Derruba e abre de novo a conexão (resolve conexão presa ou depois de trocar o proxy).",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodPost, "/instances/"+id+"/reconnect", nil)
		})

	s.instanceTool(srv, "testar_webhook", "Testar webhook", change, "Manda um evento WebhookTest ao webhook da conexão e mostra o que ele respondeu (código, tempo, resposta).",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodPost, "/instances/"+id+"/webhook/test", nil)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "enviar_mensagem_teste", Title: "Enviar mensagem de teste", Annotations: change,
		Description: "Envia um texto de teste pela conexão. Use só um número que o usuário informou."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in testeIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			text := firstNonEmpty(in.Texto, "Mensagem de teste do Inova Conecta Go ✅")
			st, b, err := s.call(ctx, http.MethodPost, "/instances/"+inst.ID+"/send/text", map[string]any{"to": in.Para, "text": text})
			return s.result(ctx, "enviar_mensagem_teste", inst.Name, st, b, err)
		})

	s.instanceTool(srv, "limpar_diagnostico", "Limpar diagnóstico", change,
		"Limpa o diagnóstico da conexão: apaga o histórico de status (guardado 7 dias) e os logs dela em memória. Não mexe na conexão nem na sessão; o checklist continua sendo calculado na hora.",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodDelete, "/instances/"+id+"/diagnostics", nil)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "alterar_configuracoes_servidor", Title: "Alterar configurações do servidor", Annotations: change,
		Description: "Troca, na hora e sem reiniciar, as configurações do servidor: limiteFilas = máximo de mensagens por fila do RabbitMQ (0 = sem limite; passou, o RabbitMQ descarta só as mais antigas). Ligar/desligar o MCP e o só leitura NÃO é possível por aqui (só no painel). Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in servidorConfigIn) (*mcp.CallToolResult, any, error) {
			if in.LimiteFilas == nil {
				return errResult("informe o que mudar (ex.: limiteFilas)"), nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPut, "/server/settings", map[string]any{"queueMaxLength": *in.LimiteFilas})
			return s.result(ctx, "alterar_configuracoes_servidor", "", st, b, err)
		})

	// Destrutivas (dois passos, confirmação SÓ na conversa)
	mcp.AddTool(srv, &mcp.Tool{Name: "esvaziar_fila", Title: "Esvaziar fila do RabbitMQ", Annotations: destructive,
		Description: "AÇÃO DESTRUTIVA: apaga todas as mensagens prontas de UMA fila do RabbitMQ (a fila continua existindo; não dá para desfazer). A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com confirmacao. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in filaIn) (*mcp.CallToolResult, any, error) {
			name := strings.TrimSpace(in.Fila)
			if name == "" {
				return errResult("informe a fila (veja ver_filas_rabbitmq)"), nil, nil
			}
			if callerOf(ctx).instanceID != "" {
				return errResult("esvaziar fila só com a chave do MCP"), nil, nil
			}
			if ok, res := s.needConfirmTarget(ctx, "esvaziar_fila", "fila:"+name, name, "Fila", in.Confirmacao,
				"esvaziar a fila "+name+" do RabbitMQ (todas as mensagens prontas são apagadas)"); !ok {
				return res, nil, nil
			}
			st, b, err := s.call(ctx, http.MethodDelete, "/server/queues/"+url.PathEscape(name)+"/messages", nil)
			return s.result(ctx, "esvaziar_fila", name, st, b, err)
		})
	mcp.AddTool(srv, &mcp.Tool{Name: "reiniciar_servico", Title: "Reiniciar o serviço", Annotations: destructive,
		Description: "AÇÃO DESTRUTIVA: reinicia o Inova Conecta Go (o serviço se encerra e o Docker o sobe de novo; as conexões caem por alguns segundos e voltam sozinhas). A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com confirmacao. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in confirmaIn) (*mcp.CallToolResult, any, error) {
			if callerOf(ctx).instanceID != "" {
				return errResult("reiniciar o serviço só com a chave do MCP"), nil, nil
			}
			if ok, res := s.needConfirmTarget(ctx, "reiniciar_servico", "servidor", "Inova Conecta Go", "Servidor", in.Confirmacao,
				"reiniciar o serviço (todas as conexões caem por alguns segundos e voltam sozinhas)"); !ok {
				return res, nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPost, "/server/restart", nil)
			return s.result(ctx, "reiniciar_servico", "", st, b, err)
		})

	// Destrutivas de conexão (dois passos)
	s.destructiveTool(srv, "gerar_nova_chave", "Gerar nova chave", "gerar uma chave nova (a atual deixa de valer na hora; quem usa a antiga para de funcionar)",
		func(ctx context.Context, id string) (int, []byte, error) {
			st, b, err := s.call(ctx, http.MethodPost, "/instances/"+id+"/token", nil)
			if err == nil && st < 400 {
				b = []byte(`{"resultado":"nova chave gerada; veja no painel em Conexões > Visão geral (Mostrar)"}`)
			}
			return st, b, err
		})
	s.destructiveTool(srv, "sair_do_aparelho", "Sair do aparelho", "sair do aparelho e apagar a sessão (para voltar, é preciso ler o QR de novo)",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodPost, "/instances/"+id+"/logout", nil)
		})
	s.destructiveTool(srv, "apagar_conexao", "Apagar conexão", "apagar a conexão, a sessão, a chave e as filas dela no RabbitMQ (não dá para desfazer)",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodDelete, "/instances/"+id, nil)
		})
}

// instanceTool registra uma ferramenta que só precisa da conexão.
func (s *Server) instanceTool(srv *mcp.Server, name, title string, ann *mcp.ToolAnnotations, desc string, run func(context.Context, string) (int, []byte, error)) {
	mcp.AddTool(srv, &mcp.Tool{Name: name, Title: title, Annotations: ann, Description: desc},
		func(ctx context.Context, _ *mcp.CallToolRequest, in porConexao) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			st, b, err := run(ctx, inst.ID)
			return s.result(ctx, name, inst.Name, st, b, err)
		})
}

// destructiveTool registra uma ação que pede confirmação em dois passos.
func (s *Server) destructiveTool(srv *mcp.Server, name, title, what string, run func(context.Context, string) (int, []byte, error)) {
	mcp.AddTool(srv, &mcp.Tool{Name: name, Title: title, Annotations: destructive,
		Description: "AÇÃO DESTRUTIVA: " + what + ". A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com confirmacao."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in destrutivaIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			if ok, res := s.needConfirm(ctx, name, inst, in.Confirmacao, what); !ok {
				return res, nil, nil
			}
			st, b, err := run(ctx, inst.ID)
			return s.result(ctx, name, inst.Name, st, b, err)
		})
}

// instanceKey pega a chave da conexão (para as rotas no formato Evolution, que
// pedem a chave da própria conexão). Ela não sai na resposta.
func (s *Server) instanceKey(ctx context.Context, id string) (string, error) {
	st, b, err := s.call(ctx, http.MethodGet, "/instances/"+id+"/token", nil)
	if err != nil {
		return "", err
	}
	var v struct {
		Token string `json:"token"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(b, &v)
	if st >= 400 || v.Token == "" {
		return "", errorf("não foi possível usar a chave da conexão: %s", firstNonEmpty(v.Error, http.StatusText(st)))
	}
	return v.Token, nil
}

func setIf[T any](m map[string]any, k string, v *T) {
	if v != nil {
		m[k] = *v
	}
}

func firstNonEmpty(v ...string) string {
	for _, x := range v {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func itoa(n int) string { return strconv.Itoa(n) }

func errorf(format string, a ...any) error { return fmt.Errorf(format, a...) }
