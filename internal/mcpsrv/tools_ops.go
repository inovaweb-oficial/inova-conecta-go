// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package mcpsrv

// Ferramentas de saúde do número, catálogo, stories, alertas e backup.
//
// Ficam de fora de propósito, só no painel: baixar backup (leva as sessões),
// restaurar e mudar de servidor (trocam ou param tudo), e os destinos e senhas
// dos alertas e do S3 (uma IA enganada não pode desviar avisos nem cópias).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const statusChat = "status@broadcast"

type catalogoIn struct {
	Conexao string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão"`
	Limite  int    `json:"limite,omitempty" jsonschema:"produtos por página (padrão 20, até 50)"`
	Apos    string `json:"apos,omitempty" jsonschema:"o campo next da página anterior, para ver a próxima"`
}

type backupsIn struct {
	IncluirS3 bool `json:"incluirS3,omitempty" jsonschema:"consultar também o S3 (mais lento)"`
}

type storyIn struct {
	Conexao     string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão que posta"`
	Tipo        string `json:"tipo" jsonschema:"text, image, video ou audio"`
	Texto       string `json:"texto,omitempty" jsonschema:"texto do story (tipo text, até 700 letras)"`
	URL         string `json:"url,omitempty" jsonschema:"endereço http(s) da foto, do vídeo mp4 ou do áudio"`
	Legenda     string `json:"legenda,omitempty" jsonschema:"legenda da foto ou do vídeo"`
	CorFundo    string `json:"corFundo,omitempty" jsonschema:"cor de fundo #RRGGBB (texto e áudio)"`
	CorTexto    string `json:"corTexto,omitempty" jsonschema:"cor da letra #RRGGBB (texto)"`
	Fonte       string `json:"fonte,omitempty" jsonschema:"system, bold, script, breeze, calistoga, exo ou typewriter (texto)"`
	Confirmacao string `json:"confirmacao,omitempty" jsonschema:"código de confirmação devolvido pela primeira chamada, depois que o usuário autorizou"`
}

type apagarStoryIn struct {
	Conexao     string `json:"conexao,omitempty" jsonschema:"nome ou ID da conexão que postou"`
	Story       string `json:"story" jsonschema:"ID do story (data.Info.ID na resposta de postar_story)"`
	Confirmacao string `json:"confirmacao,omitempty" jsonschema:"código de confirmação devolvido pela primeira chamada, depois que o usuário autorizou"`
}

type alertasIn struct {
	EsperaMinutos *int     `json:"esperaMinutos,omitempty" jsonschema:"minutos fora do ar até avisar (1 a 1440)"`
	AvisarVolta   *bool    `json:"avisarVolta,omitempty" jsonschema:"avisar quando a conexão voltar"`
	AvisarBackup  *bool    `json:"avisarBackup,omitempty" jsonschema:"avisar quando um backup falhar"`
	AvisarSaude   *bool    `json:"avisarSaude,omitempty" jsonschema:"avisar quando a saúde de um número mudar"`
	Telegram      *bool    `json:"telegram,omitempty" jsonschema:"ligar ou desligar o Telegram (já configurado no painel)"`
	Email         *bool    `json:"email,omitempty" jsonschema:"ligar ou desligar o e-mail (já configurado no painel)"`
	Webhook       *bool    `json:"webhook,omitempty" jsonschema:"ligar ou desligar o webhook dos alertas (já configurado no painel)"`
	Silenciar     []string `json:"silenciar,omitempty" jsonschema:"conexões (nome ou ID) que deixam de avisar"`
	Reativar      []string `json:"reativar,omitempty" jsonschema:"conexões (nome ou ID) que voltam a avisar"`
}

type canalIn struct {
	Canal string `json:"canal" jsonschema:"telegram, email ou webhook"`
}

type backupConfigIn struct {
	Ligado   *bool   `json:"ligado,omitempty" jsonschema:"fazer backup automático todo dia"`
	Horario  *string `json:"horario,omitempty" jsonschema:"horário HH:MM, no fuso do servidor"`
	Diarios  *int    `json:"diarios,omitempty" jsonschema:"quantos diários guardar (1 a 60)"`
	Semanais *int    `json:"semanais,omitempty" jsonschema:"quantos semanais guardar (0 a 52)"`
	S3       *bool   `json:"s3,omitempty" jsonschema:"ligar ou desligar o envio ao S3 (já configurado no painel)"`
}

type apagarBackupIn struct {
	Nome        string `json:"nome" jsonschema:"nome exato do arquivo (veja listar_backups)"`
	Confirmacao string `json:"confirmacao,omitempty" jsonschema:"código de confirmação devolvido pela primeira chamada, depois que o usuário autorizou"`
}

func (s *Server) registerOpsRead(srv *mcp.Server) {
	s.instanceTool(srv, "ver_saude_numero", "Saúde do número", readOnly,
		"Risco estimado do número: level = learning (aprendendo, 7 primeiros dias), green, yellow, red ou vazio (sem número), os motivos com o que fazer (signals), as contagens (numbers) e os últimos 30 dias (days). É só uma estimativa: não prova nem descarta bloqueio.",
		func(ctx context.Context, id string) (int, []byte, error) {
			return s.call(ctx, http.MethodGet, "/instances/"+id+"/health", nil)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "ver_catalogo", Title: "Catálogo do WhatsApp Business", Annotations: readOnly,
		Description: "Produtos do catálogo da conta conectada (nome, descrição, preço, código, situação e fotos), só leitura. price 0 = sem preço. Os endereços das fotos são temporários. A conexão precisa estar no ar."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in catalogoIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			q := url.Values{}
			q.Set("limit", "20")
			if in.Limite > 0 {
				q.Set("limit", itoa(in.Limite))
			}
			if in.Apos != "" {
				q.Set("after", in.Apos)
			}
			st, b, err := s.call(ctx, http.MethodGet, "/instances/"+inst.ID+"/catalog?"+q.Encode(), nil)
			return s.result(ctx, "ver_catalogo", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "ver_alertas", Title: "Ver alertas", Annotations: readOnly,
		Description: "Configuração dos alertas (Telegram, e-mail e webhook), último envio de cada canal (last) e quantos esperam para sair (pending). Senhas e o caminho do webhook não aparecem. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			st, b, err := s.call(ctx, http.MethodGet, "/server/alerts", nil)
			return s.result(ctx, "ver_alertas", "", st, hideAlertURL(b), err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "listar_backups", Title: "Listar backups", Annotations: readOnly,
		Description: "Backups guardados, configuração, resultado do último (last) e da última restauração. persistent=false: a pasta não é um volume e os backups somem ao recriar o contêiner. paused=true: conexões paradas para mudar de servidor. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in backupsIn) (*mcp.CallToolResult, any, error) {
			path := "/server/backups"
			if in.IncluirS3 {
				path += "?s3=1"
			}
			st, b, err := s.call(ctx, http.MethodGet, path, nil)
			return s.result(ctx, "listar_backups", "", st, b, err)
		})
}

func (s *Server) registerOpsWrite(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{Name: "alterar_alertas", Title: "Alterar alertas", Annotations: change,
		Description: "Muda só os campos informados dos alertas: espera, o que avisar, canais ligados e conexões silenciadas. Token, senha e destinos (chat, e-mails, endereço do webhook) só se mudam no painel. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in alertasIn) (*mcp.CallToolResult, any, error) {
			cur, res := s.settingsOf(ctx, "alterar_alertas", "/server/alerts")
			if res != nil {
				return res, nil, nil
			}
			setIf(cur, "waitMinutes", in.EsperaMinutos)
			setIf(cur, "recovered", in.AvisarVolta)
			setIf(cur, "backups", in.AvisarBackup)
			setIf(cur, "health", in.AvisarSaude)
			setIf(sub(cur, "telegram"), "enabled", in.Telegram)
			setIf(sub(cur, "email"), "enabled", in.Email)
			setIf(sub(cur, "webhook"), "enabled", in.Webhook)
			muted := []string{}
			list, _ := cur["muted"].([]any)
			for _, v := range list {
				if id, ok := v.(string); ok {
					muted = append(muted, id)
				}
			}
			for _, ref := range in.Silenciar {
				inst, err := s.resolve(ctx, ref)
				if err != nil {
					return errResult(err.Error()), nil, nil
				}
				if !slices.Contains(muted, inst.ID) {
					muted = append(muted, inst.ID)
				}
			}
			for _, ref := range in.Reativar {
				inst, err := s.resolve(ctx, ref)
				if err != nil {
					return errResult(err.Error()), nil, nil
				}
				muted = slices.DeleteFunc(muted, func(id string) bool { return id == inst.ID })
			}
			cur["muted"] = muted
			st, b, err := s.call(ctx, http.MethodPut, "/server/alerts", cur)
			return s.result(ctx, "alterar_alertas", "", st, hideAlertURL(b), err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "testar_alerta", Title: "Testar alerta", Annotations: change,
		Description: "Manda um aviso de teste pelo canal já configurado no painel. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in canalIn) (*mcp.CallToolResult, any, error) {
			cur, res := s.settingsOf(ctx, "testar_alerta", "/server/alerts")
			if res != nil {
				return res, nil, nil
			}
			cur["channel"] = strings.ToLower(strings.TrimSpace(in.Canal))
			st, b, err := s.call(ctx, http.MethodPost, "/server/alerts/test", cur)
			return s.result(ctx, "testar_alerta", "", st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "fazer_backup", Title: "Fazer backup", Annotations: change,
		Description: "Faz um backup criptografado agora, sem parar as conexões. Fica guardado até alguém apagar. Baixar, restaurar e mudar de servidor só no painel, aba Backup. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ vazio) (*mcp.CallToolResult, any, error) {
			st, b, err := s.call(ctx, http.MethodPost, "/server/backups", nil)
			return s.result(ctx, "fazer_backup", "", st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "alterar_backup", Title: "Alterar backup automático", Annotations: change,
		Description: "Muda só os campos informados do backup automático: ligado, horário, quantos guardar e envio ao S3. Endereço e chaves do S3 só se mudam no painel. Guardar menos apaga os automáticos que sobrarem no próximo backup: avise o usuário. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in backupConfigIn) (*mcp.CallToolResult, any, error) {
			cur, res := s.settingsOf(ctx, "alterar_backup", "/server/backups")
			if res != nil {
				return res, nil, nil
			}
			setIf(cur, "enabled", in.Ligado)
			setIf(cur, "time", in.Horario)
			setIf(cur, "daily", in.Diarios)
			setIf(cur, "weekly", in.Semanais)
			setIf(sub(cur, "s3"), "enabled", in.S3)
			st, b, err := s.call(ctx, http.MethodPut, "/server/backups/settings", cur)
			return s.result(ctx, "alterar_backup", "", st, b, err)
		})

	// Dois passos: aparecem para os contatos ou não dá para desfazer.
	mcp.AddTool(srv, &mcp.Tool{Name: "postar_story", Title: "Postar story", Annotations: destructive,
		Description: "Posta um story (Status) que os CONTATOS da conta veem por 24 horas: texto, foto, vídeo ou áudio. A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com o mesmo conteúdo e confirmacao."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in storyIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			kind := strings.ToLower(strings.TrimSpace(in.Tipo))
			what := "postar para os contatos o story de texto: " + in.Texto
			if kind != "text" {
				if u, err := url.Parse(in.URL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
					return errResult("informe a url http(s) do arquivo"), nil, nil
				}
				what = "postar para os contatos o story (" + kind + ") " + in.URL
				if in.Legenda != "" {
					what += " com a legenda: " + in.Legenda
				}
			} else if strings.TrimSpace(in.Texto) == "" {
				return errResult("informe o texto do story"), nil, nil
			}
			body := map[string]any{"type": kind, "text": in.Texto, "url": in.URL, "caption": in.Legenda,
				"backgroundColor": in.CorFundo, "textColor": in.CorTexto, "font": in.Fonte}
			// O código vale só para este conteúdo: outro texto pede outra autorização.
			raw, _ := json.Marshal(body)
			sum := sha256.Sum256(raw)
			if ok, res := s.needConfirmTarget(ctx, "postar_story", inst.ID+"#"+hex.EncodeToString(sum[:4]), inst.Name, "Conexão", in.Confirmacao, what); !ok {
				return res, nil, nil
			}
			key, err := s.instanceKey(ctx, inst.ID)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPost, "/send/story", body, key)
			return s.result(ctx, "postar_story", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "apagar_story", Title: "Apagar story", Annotations: destructive,
		Description: "AÇÃO DESTRUTIVA: apaga para todos um story postado pela conta. A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com confirmacao."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in apagarStoryIn) (*mcp.CallToolResult, any, error) {
			inst, err := s.resolve(ctx, in.Conexao)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			story := strings.TrimSpace(in.Story)
			if story == "" {
				return errResult("informe o ID do story"), nil, nil
			}
			if ok, res := s.needConfirmTarget(ctx, "apagar_story", inst.ID+"#"+story, inst.Name, "Conexão", in.Confirmacao, "apagar para todos o story "+story); !ok {
				return res, nil, nil
			}
			key, err := s.instanceKey(ctx, inst.ID)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPost, "/message/delete", map[string]any{"chat": statusChat, "messageId": story}, key)
			return s.result(ctx, "apagar_story", inst.Name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "apagar_backup", Title: "Apagar backup", Annotations: destructive,
		Description: "AÇÃO DESTRUTIVA: apaga um backup do servidor e do S3 (não dá para desfazer). A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com confirmacao. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in apagarBackupIn) (*mcp.CallToolResult, any, error) {
			name := strings.TrimSpace(in.Nome)
			if name == "" {
				return errResult("informe o nome do backup (veja listar_backups)"), nil, nil
			}
			if callerOf(ctx).instanceID != "" {
				return errResult("apagar backup só com a chave do MCP"), nil, nil
			}
			if ok, res := s.needConfirmTarget(ctx, "apagar_backup", "backup:"+name, name, "Backup", in.Confirmacao,
				"apagar o backup "+name+" do servidor e do S3 (não dá para desfazer)"); !ok {
				return res, nil, nil
			}
			st, b, err := s.call(ctx, http.MethodDelete, "/server/backups/"+url.PathEscape(name), nil)
			return s.result(ctx, "apagar_backup", name, st, b, err)
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "retomar_conexoes", Title: "Retomar conexões pausadas", Annotations: destructive,
		Description: "AÇÃO DESTRUTIVA: reabre as conexões paradas para a mudança de servidor (paused=true em listar_backups). NUNCA use se elas já abriram no servidor novo: uma derruba a outra e pode ser preciso ler os QR de novo. A primeira chamada só devolve um resumo e um código; mostre ao usuário e, com a autorização dele, chame de novo com confirmacao. Só com a chave do MCP."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in confirmaIn) (*mcp.CallToolResult, any, error) {
			if callerOf(ctx).instanceID != "" {
				return errResult("retomar as conexões só com a chave do MCP"), nil, nil
			}
			if ok, res := s.needConfirmTarget(ctx, "retomar_conexoes", "servidor", "Inova Conecta Go", "Servidor", in.Confirmacao,
				"reabrir aqui as conexões pausadas para a mudança de servidor (só se elas NÃO estiverem abertas no servidor novo)"); !ok {
				return res, nil, nil
			}
			st, b, err := s.call(ctx, http.MethodPost, "/server/connections/resume", nil)
			return s.result(ctx, "retomar_conexoes", "", st, b, err)
		})
}

// settingsOf lê a configuração atual (campo "settings"), para mudar só parte dela.
func (s *Server) settingsOf(ctx context.Context, tool, path string) (map[string]any, *mcp.CallToolResult) {
	st, b, err := s.call(ctx, http.MethodGet, path, nil)
	var v struct {
		Settings map[string]any `json:"settings"`
	}
	if err == nil && st < 400 {
		if err = json.Unmarshal(b, &v); err == nil && v.Settings != nil {
			return v.Settings, nil
		}
	}
	res, _, _ := s.result(ctx, tool, "", st, b, err)
	res.IsError = true
	return nil, res
}

// sub devolve o objeto de dentro (cria se faltar).
func sub(m map[string]any, k string) map[string]any {
	v, ok := m[k].(map[string]any)
	if !ok {
		v = map[string]any{}
		m[k] = v
	}
	return v
}

// hideAlertURL deixa só o servidor do webhook dos alertas: no Slack e no
// Discord, o endereço inteiro é a própria chave.
func hideAlertURL(body []byte) []byte {
	var v map[string]any
	if json.Unmarshal(body, &v) != nil {
		return body
	}
	settings, ok := v["settings"].(map[string]any)
	if !ok {
		return body
	}
	hook := sub(settings, "webhook")
	if raw, _ := hook["url"].(string); raw != "" {
		hook["url"] = "***"
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			hook["url"] = u.Scheme + "://" + u.Host + "/***"
		}
	}
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return out
}
