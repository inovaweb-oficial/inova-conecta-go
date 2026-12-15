// Gera public/openapi.json (OpenAPI 3.1) a partir da tabela de rotas abaixo.
// Fonte única da referência da API usada pelo painel (Testador e Documentação)
// e publicada junto com o projeto. Mantenha igual a docs/api.md.
import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

const N = "5511999998888";

// auth: "global" | "conexao" | "ambas" | "nenhuma"
const routes = [
  // ---------- Sistema ----------
  { tag: "Sistema", m: "get", p: "/health", auth: "nenhuma", s: "Saúde, versão e banco",
    d: "200 quando o serviço e o banco respondem; 503 se o banco não responder em 2 s (healthcheck do Docker). panel = arquivo principal do painel embutido: o painel aberto compara com o seu e, se mudou, se atualiza sozinho (versão nova sem Shift+F5).",
    res: { status: "ok", version: "1.0.0", database: "ok", panel: "index-AbC123.js" } },
  { tag: "Sistema", m: "get", p: "/metrics", auth: "global", s: "Métricas (Prometheus)",
    d: "Texto no formato do Prometheus: conexões por status e no ar, RabbitMQ, eventos parados, eventos publicados, entregas, mensagens enviadas, quedas, memória. Aceita também a METRICS_KEY (só abre esta rota)." },

  // ---------- API própria ----------
  { tag: "Conexões", m: "post", p: "/instances", auth: "global", s: "Criar conexão",
    d: "Cria uma conexão. `token` vazio gera uma chave. A chave só aparece nesta resposta (e em GET /instances/{id}/token).",
    body: { name: "comercial", tenant: "Minha Empresa", token: "", webhookUrl: "https://meu-sistema.exemplo/webhook", events: ["MESSAGE", "CONNECTION"], rabbitmq: true,
      proxy: { protocol: "http", host: "", port: "", username: "", password: "" } },
    res: { instance: { id: "9ce35207-...", name: "comercial", status: "created" }, token: "<chave da conexão>" }, code: 201 },
  { tag: "Conexões", m: "get", p: "/instances", auth: "global", s: "Listar conexões", res: [{ id: "9ce35207-...", name: "comercial", status: "connected", connected: true, loggedIn: true }] },
  { tag: "Conexões", m: "get", p: "/instances/{id}", auth: "ambas", s: "Dados de uma conexão",
    res: { id: "9ce35207-...", name: "comercial", tenant: "Minha Empresa", jid: N + ":51@s.whatsapp.net", status: "connected", connected: true, loggedIn: true, profileName: "Nome do perfil", settings: { webhookUrl: "", events: ["MESSAGE"], rabbitmq: true } } },
  { tag: "Conexões", m: "delete", p: "/instances/{id}", auth: "global", s: "Apagar conexão", d: "Sai do aparelho, apaga a sessão, a chave, os eventos parados e as filas da conexão no RabbitMQ (se o RabbitMQ estiver fora, apaga depois, sozinho).", code: 204 },
  { tag: "Conexões", m: "put", p: "/instances/{id}/settings", auth: "ambas", s: "Trocar configurações",
    d: "Substitui empresa, webhook, eventos, RabbitMQ e opções. Vale na hora. Mudança de fato avisa o webhook (evento InstanceUpdated).",
    body: { tenant: "Minha Empresa", webhookUrl: "https://meu-sistema.exemplo/webhook", events: ["MESSAGE", "READ_RECEIPT", "CONNECTION"], rabbitmq: true,
      alwaysOnline: false, rejectCall: true, msgRejectCall: "Não atendemos ligações.", readMessages: false, ignoreGroups: false, ignoreStatus: true } },
  { tag: "Conexões", m: "put", p: "/instances/{id}/proxy", auth: "ambas", s: "Gravar ou remover proxy",
    d: "host vazio remove. password vazio com o mesmo username mantém a senha guardada. Vale na próxima conexão. Mudança de fato avisa o webhook (evento InstanceUpdated).",
    body: { protocol: "socks5", host: "proxy.exemplo.com", port: "1080", username: "ana", password: "senha" } },
  { tag: "Conexões", m: "get", p: "/instances/{id}/token", auth: "ambas", s: "Ver a chave da conexão", res: { token: "<chave>" } },
  { tag: "Conexões", m: "post", p: "/instances/{id}/token", auth: "global", s: "Gerar nova chave", d: "A chave antiga deixa de valer na hora. O webhook recebe InstanceUpdated assinado com a chave antiga e a nova em data.token.", res: { token: "<nova chave>" } },
  { tag: "Conexões", m: "post", p: "/instances/{id}/connect", auth: "ambas", s: "Conectar (QR ou código)",
    d: "Sem corpo: gera QR (veja /qr). Com phone: devolve pairingCode.", body: { phone: "" }, res: { instance: { id: "9ce35207-...", status: "qr" }, pairingCode: "" } },
  { tag: "Conexões", m: "get", p: "/instances/{id}/qr", auth: "ambas", s: "QR code atual (texto)", res: { code: "2@...", count: 1, maxCount: 4 } },
  { tag: "Conexões", m: "get", p: "/instances/{id}/qr.png", auth: "ambas", s: "QR code atual (imagem PNG)", png: true },
  { tag: "Conexões", m: "post", p: "/instances/{id}/disconnect", auth: "ambas", s: "Desconectar (mantém a sessão)", code: 204 },
  { tag: "Conexões", m: "post", p: "/instances/{id}/logout", auth: "ambas", s: "Sair do aparelho (apaga a sessão)", code: 204 },
  { tag: "Conexões", m: "post", p: "/instances/{id}/send/text", auth: "ambas", s: "Enviar texto", body: { to: N, text: "Olá!" }, res: { id: "3EB0...", timestamp: "2026-12-14T09:10:00-03:00" } },

  // ---------- Diagnóstico ----------
  { tag: "Diagnóstico", m: "get", p: "/server/status", auth: "global", s: "Status do servidor",
    d: "Versão, tempo no ar, memória, conexões por status, RabbitMQ, eventos parados, limite das filas (queueLimit: limite, se a política está gravada e as filas que chegaram ao limite e estão descartando as mais antigas) e configurações.",
    res: { version: "1.0.0", uptime: "3h12m", instances: { total: 3, online: 2, connected: 2, disconnected: 1 }, rabbitmq: { configured: true, connected: true }, outboxPending: 0,
      queueLimit: { limit: 15000, applied: true, atLimit: [{ name: "empresa.comercial.9ce35207.message", messages: 15000 }], checkedAt: "2026-12-15T13:40:00-03:00" },
      settings: { ffmpeg: "/usr/bin/ffmpeg", queueNaming: "descriptive", qrMaxCodes: 4, panel: true, mcp: true, mcpReadOnly: false } } },
  { tag: "Diagnóstico", m: "get", p: "/server/events", auth: "global", s: "Eventos em tempo real (SSE)",
    d: "Canal aberto (text/event-stream) que o painel usa para se atualizar sozinho. Ao abrir manda event: ready; a cada mudança numa conexão (criada, apagada, status, configuração, proxy, chave), vinda do painel, da API, do MCP ou da própria conexão, manda event: instance com {kind, id}; se avisos se perderam, event: resync (recarregue tudo); e um comentário : ping a cada 25 s. Use fetch com a chave no cabeçalho apikey (o EventSource do navegador não manda cabeçalhos).",
    res: "event: instance\ndata: {\"kind\":\"instance\",\"id\":\"9ce35207-...\"}" },
  { tag: "Diagnóstico", m: "get", p: "/server/resources", auth: "global", s: "CPU, memória e disco",
    d: "Uso de CPU e memória do serviço (process), do contêiner com os limites do Docker (container, cgroup v2), da máquina (host) e espaço em disco (disk). A CPU é medida numa janela de 0,5 s. Fora do Linux só vêm os números do processo (note explica).",
    res: { at: "2026-12-15T14:00:00-03:00", os: "linux", cpus: 4, process: { cpuPercent: 3.2, rssMB: 84.1, heapMB: 31.5, sysMB: 70.2, goroutines: 210 },
      container: { memoryUsedMB: 120.5, memoryLimitMB: 2048, memoryPercent: 5.9, cpuLimit: 0 }, host: { cpuPercent: 12.4, memoryTotalMB: 7962, memoryUsedMB: 3120, memoryPercent: 39.2, load1: 0.42 },
      disk: { path: "/", totalGB: 79.2, freeGB: 51.3, usedPercent: 35.2 } } },
  { tag: "Diagnóstico", m: "get", p: "/server/queues", auth: "global", s: "Filas do RabbitMQ",
    d: "Todas as filas do RabbitMQ, as maiores primeiro: mensagens (total, prontas, sem confirmação), consumidores e estado; mais o total de mensagens, quantas filas estão sem consumidor e o limite por fila. Fila com mensagens acumulando e consumers 0 = ninguém lendo.",
    res: { queues: [{ name: "empresa.comercial.9ce35207.message", messages: 1200, ready: 1200, unacked: 0, consumers: 0, state: "running" }], total: 12, messages: 1200, withoutConsumer: 1, limit: 15000 } },
  { tag: "Diagnóstico", m: "delete", p: "/server/queues/{name}/messages", auth: "global", s: "Esvaziar uma fila do RabbitMQ",
    d: "Apaga as mensagens prontas da fila (a fila continua existindo e os consumidores seguem ligados). Não dá para desfazer. 404 se a fila não existir.",
    res: { queue: "empresa.comercial.9ce35207.message", purged: 1200 } },
  { tag: "Diagnóstico", m: "get", p: "/server/mcp-audit", auth: "global", s: "Auditoria do MCP",
    d: "Tudo o que uma IA fez pelo MCP, mais recentes primeiro: ferramenta, alvo (conexão ou fila), quem chamou (chave global ou da conexão), resultado e quando. Guardado 90 dias. Query: limit (até 1000, padrão 200) e q (trecho do nome da ferramenta ou da conexão).",
    res: { entries: [{ id: 42, at: "2026-12-15T14:00:00-03:00", tool: "esvaziar_fila", instance: "empresa.comercial.9ce35207.message", caller: "chave global", outcome: "ok" }], retentionDays: 90 } },
  { tag: "Diagnóstico", m: "post", p: "/server/restart", auth: "global", s: "Reiniciar o serviço",
    d: "Responde 202 e, 1 s depois, o serviço se encerra com calma (como no SIGTERM); o Docker (restart: unless-stopped) o sobe de novo e as conexões voltam sozinhas em alguns segundos. Fora do Docker o processo só se encerra.",
    code: 202, res: { restarting: true, message: "o serviço vai se encerrar em 1 s e o Docker o sobe de novo" } },
  { tag: "Diagnóstico", m: "get", p: "/server/settings", auth: "global", s: "Configurações do servidor (MCP e limite das filas)",
    d: "Se o MCP está ligado, se está em modo só leitura e o limite de mensagens por fila do RabbitMQ (0 = sem limite). A escolha fica gravada no banco; MCP_ENABLED, MCP_READONLY e QUEUE_MAX_LENGTH só dão o valor inicial.",
    res: { mcpEnabled: true, mcpReadOnly: false, queueMaxLength: 15000 } },
  { tag: "Diagnóstico", m: "put", p: "/server/settings", auth: "global", s: "Trocar o MCP e o limite das filas",
    d: "Muda na hora, sem reiniciar. Campos ausentes ficam como estão. Desligado, /mcp responde 503. queueMaxLength (0 a 10.000.000; 0 = sem limite) grava no RabbitMQ a política inova-conecta-limite-filas (max-length + overflow drop-head) para todas as filas: passou do limite, descarta só as mensagens mais antigas. Se o RabbitMQ não aceitar, responde 502 e nada muda.",
    body: { mcpEnabled: true, mcpReadOnly: false, queueMaxLength: 15000 }, res: { mcpEnabled: true, mcpReadOnly: false, queueMaxLength: 15000 } },
  { tag: "Diagnóstico", m: "get", p: "/logs", auth: "global", s: "Logs do servidor",
    d: "Últimos registros em memória (até 2.000), sem senhas nem chaves. Query: instance (nome ou ID), level (debug, info, warn, error), q (texto), since (30m, 2h ou data RFC3339), limit (até 1000).",
    res: [{ time: "2026-12-14T09:10:00-03:00", level: "WARN", message: "conexão caiu; a biblioteca vai reconectar", instance: "comercial", attrs: { instancia: "comercial" } }] },
  { tag: "Diagnóstico", m: "get", p: "/outbox", auth: "global", s: "Eventos parados na fila de saída",
    d: "O que não chegou ao webhook ou ao RabbitMQ, por conexão e destino, com o último erro. Query: instance (ID).",
    res: [{ instanceId: "9ce35207-...", target: "webhook", destination: "https://meu-sistema.exemplo", count: 3, oldest: "2026-12-14T09:00:00-03:00", attempts: 4, lastError: "webhook respondeu 502" }] },
  { tag: "Diagnóstico", m: "delete", p: "/instances/{id}/diagnostics", auth: "ambas", s: "Limpar o diagnóstico",
    d: "Apaga o histórico de status da conexão (o servidor guarda 7 dias) e os logs dela em memória. Não mexe na conexão nem na sessão; o checklist do diagnóstico é sempre calculado na hora.",
    res: { history: 12, logs: 38 } },
  { tag: "Diagnóstico", m: "get", p: "/instances/{id}/diagnostics", auth: "ambas", s: "Diagnosticar conexão",
    d: "Checklist (sessão, se está no ar, quedas em 24 h, webhook respondendo, RabbitMQ, eventos parados, proxy, erros recentes) com o que fazer, mais histórico e logs recentes. status: ok, warn ou fail.",
    res: { status: "warn", summary: "Há pontos de atenção.", checks: [{ id: "quedas", label: "Quedas nas últimas 24 h", status: "warn", detail: "2 queda(s).", hint: "Algumas quedas são normais (rede, reinício)..." }], history: [], pending: [], recentLogs: [] } },
  { tag: "Diagnóstico", m: "get", p: "/instances/{id}/history", auth: "ambas", s: "Histórico de status",
    d: "Mudanças de status dos últimos 7 dias, da mais recente para a mais antiga. Query: limit (até 500).",
    res: [{ status: "connected", at: "2026-12-14T09:10:00-03:00" }, { status: "reconnecting", reason: "", at: "2026-12-14T09:09:40-03:00" }] },
  { tag: "Diagnóstico", m: "get", p: "/instances/{id}/logs", auth: "ambas", s: "Logs de uma conexão", d: "Mesmos filtros de GET /logs, só desta conexão (vale com a chave da conexão)." },
  { tag: "Diagnóstico", m: "post", p: "/instances/{id}/reconnect", auth: "ambas", s: "Reconectar", d: "Derruba e abre de novo a conexão (conexão presa ou depois de trocar o proxy)." },
  { tag: "Diagnóstico", m: "post", p: "/instances/{id}/webhook/test", auth: "ambas", s: "Testar webhook",
    d: "Manda um evento WebhookTest (mesmo envelope dos eventos reais) direto ao webhook e devolve o que ele respondeu.",
    res: { ok: true, status: 200, ms: 84, response: "{\"ok\":true}" } },

  // ---------- Formato Evolution Go: instância ----------
  { tag: "Instância (formato Evolution Go)", m: "post", p: "/instance/create", auth: "global", s: "Criar instância",
    body: { name: "Comercial", token: "chave-escolhida-com-16-a-128-caracteres", tenant: "Minha Empresa",
      advancedSettings: { alwaysOnline: false, rejectCall: false, msgRejectCall: "", readMessages: false, ignoreGroups: false, ignoreStatus: true } }, evo: true },
  { tag: "Instância (formato Evolution Go)", m: "get", p: "/instance/all", auth: "global", s: "Listar instâncias", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "get", p: "/instance/info/{id}", auth: "global", s: "Dados de uma instância", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "delete", p: "/instance/delete/{id}", auth: "global", s: "Apagar instância", d: "Igual a DELETE /instances/{id}, inclusive as filas no RabbitMQ.", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "post", p: "/instance/forcereconnect/{id}", auth: "ambas", s: "Reconectar pela sessão guardada do número", body: { number: N }, evo: true },
  { tag: "Instância (formato Evolution Go)", m: "post", p: "/instance/connect", auth: "conexao", s: "Gravar webhook/eventos e conectar",
    d: "Campo ausente mantém o valor salvo. phone pede código de pareamento. history (opcional): importação de conversas do período no próximo pareamento, só pelo webhook (eventos HistoryImport e HistoryMessages); null cancela. Mudança de fato no webhook, eventos ou RabbitMQ avisa o webhook (evento InstanceUpdated).",
    body: { webhookUrl: "https://meu-sistema.exemplo/webhook", subscribe: ["MESSAGE", "SEND_MESSAGE", "READ_RECEIPT", "CONNECTION", "QRCODE"], rabbitmqEnable: "enabled", phone: "", history: { from: "2026-11-01", to: "2026-11-30", groups: false } },
    res: { message: "success", data: { jid: "", webhookUrl: "https://meu-sistema.exemplo/webhook", eventString: "MESSAGE,..." } }, evo: true },
  { tag: "Instância (formato Evolution Go)", m: "get", p: "/instance/qr", auth: "conexao", s: "QR code atual", res: { message: "success", data: { qrcode: "data:image/png;base64,...", code: "2@..." } }, evo: true },
  { tag: "Instância (formato Evolution Go)", m: "get", p: "/instance/status", auth: "conexao", s: "Status", res: { message: "success", data: { Connected: true, LoggedIn: true, Name: "Nome do perfil" } }, evo: true },
  { tag: "Instância (formato Evolution Go)", m: "post", p: "/instance/disconnect", auth: "conexao", s: "Desconectar", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "delete", p: "/instance/history", auth: "conexao", s: "Cancelar a importação de conversas",
    d: "Apaga o pedido de importação e, se estiver rodando, para de mandar lotes; o webhook recebe HistoryImport com status cancelled. Os lotes já mandados não voltam.",
    res: { message: "success", data: { cancelled: true, wasRunning: true } } },
  { tag: "Instância (formato Evolution Go)", m: "post", p: "/instance/reconnect", auth: "conexao", s: "Reconectar", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "delete", p: "/instance/logout", auth: "conexao", s: "Sair do aparelho", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "get", p: "/instance/{id}/advanced-settings", auth: "conexao", s: "Ler opções avançadas", evo: true },
  { tag: "Instância (formato Evolution Go)", m: "put", p: "/instance/{id}/advanced-settings", auth: "conexao", s: "Gravar opções avançadas", d: "Mudança de fato avisa o webhook (evento InstanceUpdated).",
    body: { alwaysOnline: false, rejectCall: true, msgRejectCall: "Não atendemos ligações.", readMessages: false, ignoreGroups: false, ignoreStatus: true }, evo: true },

  // ---------- Envio ----------
  { tag: "Envio", m: "post", p: "/send/text", auth: "conexao", s: "Texto", body: { number: N, text: "Olá! *negrito* _itálico_", formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/media", auth: "conexao", s: "Mídia (foto, vídeo, áudio, documento)",
    d: "type: image, video, ptv, audio (sempre voz) ou document. url: endereço http(s), data URI ou base64. Também aceita multipart (campo file).",
    body: { number: N, type: "image", url: "https://picsum.photos/600/400", caption: "Legenda", filename: "foto.jpg", formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/sticker", auth: "conexao", s: "Figurinha", d: "WebP vai como veio; PNG/JPG viram WebP 512x512; GIF vira figurinha animada.",
    body: { number: N, sticker: "https://picsum.photos/300", formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/location", auth: "conexao", s: "Localização", body: { number: N, latitude: -23.5505, longitude: -46.6333, name: "Praça da Sé", address: "São Paulo - SP", formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/contact", auth: "conexao", s: "Cartão de contato", body: { number: N, vcard: { fullName: "Maria Silva", organization: "Loja Exemplo", phone: "5511988887777" }, formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/poll", auth: "conexao", s: "Enquete", d: "De 2 a 12 opções. maxAnswer 1 = uma resposta; 0 = várias.",
    body: { number: N, question: "Qual horário prefere?", options: ["Manhã", "Tarde", "Noite"], maxAnswer: 1, formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/link", auth: "conexao", s: "Texto com prévia de link", body: { number: N, text: "Veja: https://go.dev", formatJid: true }, send: true },
  { tag: "Envio", m: "post", p: "/send/button", auth: "conexao", s: "Botões",
    d: "type: reply (até 3), url, copy, call, pix (sozinho). reply não se mistura com url/copy/call.",
    body: { number: N, title: "Confirma o pedido?", description: "Pedido #123", footer: "Loja Exemplo", formatJid: true,
      buttons: [{ type: "reply", id: "sim", displayText: "Sim" }, { type: "reply", id: "nao", displayText: "Não" }] }, send: true },
  { tag: "Envio", m: "post", p: "/send/carousel", auth: "conexao", s: "Carrossel", d: "1 a 10 cards. Botões: REPLY, URL (id = endereço), CALL (id = telefone), COPY (copyCode).",
    body: { number: N, body: "Confira as ofertas", footer: "Loja Exemplo", formatJid: true,
      cards: [{ header: { title: "Tênis", subtitle: "R$ 199", imageUrl: "https://picsum.photos/600/400" }, body: { text: "Tamanhos 34 a 44" }, buttons: [{ type: "REPLY", displayText: "Quero este", id: "tenis" }] }] }, send: true },
  { tag: "Envio", m: "post", p: "/send/list", auth: "conexao", s: "Lista (não suportada)", d: "Responde 501: nenhum formato de lista aparece no iPhone. Use botões ou menu numerado.", code: 501 },

  // ---------- Mensagens ----------
  { tag: "Mensagens", m: "post", p: "/message/react", auth: "conexao", s: "Reagir", body: { number: N + "@s.whatsapp.net", id: "3EB0...", reaction: "👍", fromMe: false }, send: true },
  { tag: "Mensagens", m: "post", p: "/message/edit", auth: "conexao", s: "Editar", body: { chat: N + "@s.whatsapp.net", messageId: "3EB0...", message: "Texto novo" }, res: { message: "success", data: { messageId: "3EB0...", timestamp: "..." } } },
  { tag: "Mensagens", m: "post", p: "/message/delete", auth: "conexao", s: "Apagar para todos", body: { chat: N + "@s.whatsapp.net", messageId: "3EB0..." }, res: { message: "success", data: { messageId: "3EB0...", timestamp: "..." } } },
  { tag: "Mensagens", m: "post", p: "/message/markread", auth: "conexao", s: "Marcar como lida", body: { number: N + "@s.whatsapp.net", id: ["3EB0..."] }, res: { message: "success", data: { timestamp: "..." } } },
  { tag: "Mensagens", m: "post", p: "/message/presence", auth: "conexao", s: "Digitando / gravando", body: { number: N, state: "composing", isAudio: false }, res: { message: "success", data: { timestamp: "..." } } },
  { tag: "Mensagens", m: "post", p: "/message/status", auth: "conexao", s: "Status de uma mensagem enviada", body: { id: "3EB0..." },
    res: { message: "success", data: { result: { message_id: "3EB0...", status: "Delivered", timestamp: "...", source: "api" } } } },

  // ---------- Usuário ----------
  { tag: "Usuário", m: "post", p: "/user/check", auth: "conexao", s: "Conferir números", body: { number: [N], formatJid: true },
    res: { message: "success", data: { Users: [{ Query: N, IsInWhatsapp: true, JID: N + "@s.whatsapp.net", RemoteJID: N + "@s.whatsapp.net", LID: "123@lid", PhoneNumber: "", VerifiedName: "" }] } } },
  { tag: "Usuário", m: "post", p: "/user/avatar", auth: "conexao", s: "Foto de perfil", body: { number: N, preview: false }, res: { message: "success", data: { url: "https://...", id: "1", type: "image" } } },
  { tag: "Usuário", m: "get", p: "/user/contacts", auth: "conexao", s: "Contatos", res: { message: "success", data: [{ Jid: N + "@s.whatsapp.net", Found: true, FullName: "Maria", PushName: "Maria", BusinessName: "" }] } },
  { tag: "Usuário", m: "post", p: "/user/profileName", auth: "conexao", s: "Mudar o nome do perfil", d: "Muda o perfil real da conta conectada.", body: { name: "Loja Exemplo" }, res: { message: "success", data: { success: true } } },
  { tag: "Usuário", m: "post", p: "/user/profilePicture", auth: "conexao", s: "Mudar a foto do perfil", d: "Muda a foto real da conta conectada. image: URL, data URI ou base64 (até 10 MB).", body: { image: "https://picsum.photos/640" }, res: { message: "success", data: { success: true } } },
];

const sendResponse = { message: "success", data: { Info: { ID: "3EB0B624E97D99B205EB8D", Chat: N + "@s.whatsapp.net", IsFromMe: true, Timestamp: "2026-12-14T09:10:00-03:00" }, Message: {} } };

const security = {
  global: [{ chaveGlobal: [] }],
  conexao: [{ chaveConexao: [] }],
  ambas: [{ chaveGlobal: [] }, { chaveConexao: [] }],
  nenhuma: [],
};

const paths = {};
for (const r of routes) {
  const op = {
    tags: [r.tag],
    summary: r.s,
    ...(r.d ? { description: r.d } : {}),
    "x-auth": r.auth,
    security: security[r.auth],
    parameters: [...r.p.matchAll(/\{(\w+)\}/g)].map((m) => ({ name: m[1], in: "path", required: true, schema: { type: "string" }, description: "ID da conexão" })),
    responses: {},
  };
  if (r.body) op.requestBody = { required: true, content: { "application/json": { schema: { type: "object" }, example: r.body } } };
  const code = String(r.code || 200);
  if (r.png) op.responses["200"] = { description: "Imagem PNG", content: { "image/png": { schema: { type: "string", format: "binary" } } } };
  else if (code === "204") op.responses["204"] = { description: "Sem conteúdo" };
  else {
    const example = r.res ?? (r.send ? sendResponse : r.evo ? { message: "success" } : undefined);
    op.responses[code] = { description: code === "501" ? "Não suportado" : "Sucesso", ...(example !== undefined ? { content: { "application/json": { example } } } : {}) };
  }
  op.responses["4XX"] = { description: "Erro", content: { "application/json": { example: { error: "mensagem" } } } };
  (paths[r.p] ||= {})[r.m] = op;
}

const spec = {
  openapi: "3.1.0",
  info: {
    title: "Inova Conecta Go",
    version: "1.0.0",
    description: "API de conexões de WhatsApp (aparelho conectado). Duas APIs no mesmo servidor: a própria (/instances) e a compatível com o formato da Evolution Go (/instance, /send, /message, /user). Guia completo: docs/api.md.",
    license: { name: "GPL-3.0-only", url: "https://www.gnu.org/licenses/gpl-3.0.html" },
  },
  servers: [{ url: "/", description: "Este servidor" }],
  components: {
    securitySchemes: {
      chaveGlobal: { type: "apiKey", in: "header", name: "apikey", description: "GLOBAL_API_KEY do servidor (acesso total)." },
      chaveConexao: { type: "apiKey", in: "header", name: "apikey", description: "Chave de uma conexão (acesso só a ela)." },
    },
  },
  tags: [
    { name: "Sistema" },
    { name: "Conexões", description: "API própria: criar, conectar e configurar conexões." },
    { name: "Diagnóstico", description: "Logs, histórico, fila de saída, status do servidor e testes." },
    { name: "Instância (formato Evolution Go)", description: "Mesmos caminhos e respostas da Evolution Go." },
    { name: "Envio", description: "Rotas /send no formato da Evolution Go (chave da conexão)." },
    { name: "Mensagens" },
    { name: "Usuário" },
  ],
  paths,
};

const out = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "public", "openapi.json");
writeFileSync(out, JSON.stringify(spec, null, 2) + "\n");
console.log(`openapi.json: ${routes.length} rotas`);
