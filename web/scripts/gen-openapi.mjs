// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Gera a referência da API (OpenAPI 3.1) a partir da tabela de rotas abaixo,
// em duas línguas: public/openapi.json (inglês, o padrão para baixar) e
// public/openapi.pt-BR.json (português). Cada texto vem como L(pt, en).
// Fonte única da Referência e do Explorador do painel. Mantenha igual a
// docs/api.md e docs/pt-BR/api.md.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

const N = "5511999998888";
const VERSION = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8")).version;

// auth: "global" | "conexao" | "ambas" | "nenhuma"
function routes(L) {
  const T = {
    sys: L("Sistema", "System"),
    conn: L("Conexões", "Connections"),
    diag: L("Diagnóstico", "Diagnostics"),
    evo: L("Instância (formato Evolution Go)", "Instance (Evolution Go format)"),
    send: L("Envio", "Sending"),
    msg: L("Mensagens", "Messages"),
    user: L("Usuário", "User"),
  };
  const company = L("Minha Empresa", "My Company");
  const store = L("Loja Exemplo", "Example Store");
  const hook = L("https://meu-sistema.exemplo/webhook", "https://my-system.example/webhook");
  const name = L("comercial", "sales");
  const noCalls = L("Não atendemos ligações.", "We do not take calls.");
  const ALERTS = { serverName: "VPS 1", waitMinutes: 5, recovered: true, backups: true, health: true, lang: L("pt-BR", "en"), muted: [],
    telegram: { enabled: true, chatId: "-1001234567890" }, webhook: { enabled: false, url: "" },
    email: { enabled: false, host: "smtp.example.com", port: 465, security: "tls", user: "alerts@example.com", from: "alerts@example.com", to: ["team@example.com"] } };
  const BACKUP = { enabled: true, time: "03:00", daily: 7, weekly: 4, s3: { enabled: true, endpoint: "https://s3.example.com", region: "", bucket: "backups", folder: "conecta", accessKey: "AKIA..." } };
  const R = [
    // ---------- Sistema ----------
    { tag: T.sys, m: "get", p: "/health", auth: "nenhuma", s: L("Saúde, versão e banco", "Health, version and database"),
      d: L("200 quando o serviço e o banco respondem; 503 se o banco não responder em 2 s (healthcheck do Docker). panel = arquivo principal do painel embutido: o painel aberto compara com o seu e, se mudou, se atualiza sozinho (versão nova sem Shift+F5).",
        "200 when the service and the database answer; 503 if the database does not answer within 2 s (Docker healthcheck). panel = main file of the embedded panel: an open panel compares it with its own and, if it changed, refreshes on its own (new version without Shift+F5)."),
      res: { status: "ok", version: VERSION, database: "ok", panel: "index-AbC123.js" } },
    { tag: T.sys, m: "get", p: "/metrics", auth: "global", s: L("Métricas (Prometheus)", "Metrics (Prometheus)"),
      d: L("Texto no formato do Prometheus: conexões por status e no ar, RabbitMQ, eventos parados, eventos publicados, entregas, mensagens enviadas, quedas, memória. Aceita também a METRICS_KEY (só abre esta rota).",
        "Prometheus text format: connections by status and online, RabbitMQ, pending events, published events, deliveries, sent messages, drops, memory. Also accepts METRICS_KEY (opens only this route).") },

    // ---------- API própria ----------
    { tag: T.conn, m: "post", p: "/instances", auth: "global", s: L("Criar conexão", "Create connection"),
      d: L("Cria uma conexão. `token` vazio gera uma chave. A chave só aparece nesta resposta (e em GET /instances/{id}/token).",
        "Creates a connection. An empty `token` generates a key. The key only appears in this response (and in GET /instances/{id}/token)."),
      body: { name, tenant: company, token: "", webhookUrl: hook, events: ["MESSAGE", "CONNECTION"], rabbitmq: true,
        proxy: { protocol: "http", host: "", port: "", username: "", password: "" } },
      res: { instance: { id: "9ce35207-...", name, status: "created" }, token: L("<chave da conexão>", "<connection key>") }, code: 201 },
    { tag: T.conn, m: "get", p: "/instances", auth: "global", s: L("Listar conexões", "List connections"), res: [{ id: "9ce35207-...", name, status: "connected", connected: true, loggedIn: true }] },
    { tag: T.conn, m: "get", p: "/instances/{id}", auth: "ambas", s: L("Dados de uma conexão", "Connection data"),
      res: { id: "9ce35207-...", name, tenant: company, jid: N + ":51@s.whatsapp.net", status: "connected", connected: true, loggedIn: true, profileName: L("Nome do perfil", "Profile name"), settings: { webhookUrl: "", events: ["MESSAGE"], rabbitmq: true } } },
    { tag: T.conn, m: "delete", p: "/instances/{id}", auth: "global", s: L("Apagar conexão", "Delete connection"),
      d: L("Sai do aparelho, apaga a sessão, a chave, os eventos parados e as filas da conexão no RabbitMQ (se o RabbitMQ estiver fora, apaga depois, sozinho).",
        "Logs out of the device, deletes the session, the key, the pending events and the connection's RabbitMQ queues (if RabbitMQ is down, they are deleted later on their own)."), code: 204 },
    { tag: T.conn, m: "put", p: "/instances/{id}/name", auth: "ambas", s: L("Renomear conexão", "Rename connection"),
      d: L("Troca o nome sem desconectar: a ID, a chave e a sessão continuam. O webhook recebe InstanceUpdated (changed: name). Com RabbitMQ no formato padrão (QUEUE_NAMING=descriptive), os eventos passam a sair em filas com o nome novo; as antigas ficam até a conexão ser apagada. Responde a conexão atualizada.",
        "Changes the name without disconnecting: the ID, the key and the session stay the same. The webhook receives InstanceUpdated (changed: name). With RabbitMQ in the default format (QUEUE_NAMING=descriptive), events start going to queues with the new name; the old ones stay until the connection is deleted. Returns the updated connection."),
      body: { name } },
    { tag: T.conn, m: "get", p: "/instances/{id}/catalog", auth: "ambas", s: L("Ler o catálogo", "Read the catalog"),
      d: L("Produtos do catálogo da conta conectada (WhatsApp Business), só leitura. O preço vem na moeda; 0 = sem preço. Os endereços das fotos são temporários: baixe na hora. Sem next na resposta = última página.",
        "Products in the connected account's catalog (WhatsApp Business), read-only. The price is in the currency; 0 = no price. Image addresses are temporary: download them right away. No next in the response = last page."),
      q: { limit: L("Produtos por página (até 50)", "Products per page (up to 50)"), after: L("O next da página anterior", "The next from the previous page") },
      res: { products: [{ id: "29363989549922178", retailerId: "SKU-1", name: L("Camiseta", "T-shirt"), description: L("Algodão", "Cotton"), price: 89.9, currency: "BRL", hidden: false, status: "APPROVED",
        images: [{ url: "https://media.../foto.jpg", thumbnail: "https://media.../mini.jpg" }] }], next: "QVFI..." } },
    { tag: T.conn, m: "put", p: "/instances/{id}/settings", auth: "ambas", s: L("Trocar configurações", "Change settings"),
      d: L("Substitui empresa, webhook, eventos, RabbitMQ e opções. Vale na hora. Mudança de fato avisa o webhook (evento InstanceUpdated). Com a proteção de endereços internos ligada, webhook em endereço interno só funciona se a rede estiver liberada (aba Segurança).",
        "Replaces tenant, webhook, events, RabbitMQ and options. Takes effect immediately. An actual change notifies the webhook (InstanceUpdated event). With the internal address protection on, a webhook on an internal address only works if its network is allowed (Security tab)."),
      body: { tenant: company, webhookUrl: hook, events: ["MESSAGE", "READ_RECEIPT", "CONNECTION"], rabbitmq: true,
        alwaysOnline: false, rejectCall: true, msgRejectCall: noCalls, readMessages: false, ignoreGroups: false, ignoreStatus: true } },
    { tag: T.conn, m: "put", p: "/instances/{id}/proxy", auth: "ambas", s: L("Gravar ou remover proxy", "Save or remove proxy"),
      d: L("host vazio remove. password vazio com o mesmo username mantém a senha guardada. Vale na próxima conexão. Mudança de fato avisa o webhook (evento InstanceUpdated).",
        "An empty host removes it. An empty password with the same username keeps the stored password. Takes effect on the next connection. An actual change notifies the webhook (InstanceUpdated event)."),
      body: { protocol: "socks5", host: L("proxy.exemplo.com", "proxy.example.com"), port: "1080", username: "ana", password: L("senha", "secret") } },
    { tag: T.conn, m: "get", p: "/instances/{id}/token", auth: "ambas", s: L("Ver a chave da conexão", "Show the connection key"), res: { token: L("<chave>", "<key>") } },
    { tag: T.conn, m: "post", p: "/instances/{id}/token", auth: "global", s: L("Gerar nova chave", "Generate new key"),
      d: L("A chave antiga deixa de valer na hora. O webhook recebe InstanceUpdated assinado com a chave antiga e a nova em data.token.",
        "The old key stops working right away. The webhook receives InstanceUpdated signed with the old key and the new one in data.token."), res: { token: L("<nova chave>", "<new key>") } },
    { tag: T.conn, m: "post", p: "/instances/{id}/connect", auth: "ambas", s: L("Conectar (QR ou código)", "Connect (QR or code)"),
      d: L("Sem corpo: gera QR (veja /qr). Com phone: devolve pairingCode.", "No body: generates a QR (see /qr). With phone: returns pairingCode."), body: { phone: "" }, res: { instance: { id: "9ce35207-...", status: "qr" }, pairingCode: "" } },
    { tag: T.conn, m: "get", p: "/instances/{id}/qr", auth: "ambas", s: L("QR code atual (texto)", "Current QR code (text)"), res: { code: "2@...", count: 1, maxCount: 4 } },
    { tag: T.conn, m: "get", p: "/instances/{id}/qr.png", auth: "ambas", s: L("QR code atual (imagem PNG)", "Current QR code (PNG image)"), png: true },
    { tag: T.conn, m: "post", p: "/instances/{id}/disconnect", auth: "ambas", s: L("Desconectar (mantém a sessão)", "Disconnect (keeps the session)"), code: 204 },
    { tag: T.conn, m: "post", p: "/instances/{id}/logout", auth: "ambas", s: L("Sair do aparelho (apaga a sessão)", "Log out of the device (deletes the session)"), code: 204 },
    { tag: T.conn, m: "post", p: "/instances/{id}/send/text", auth: "ambas", s: L("Enviar texto", "Send text"), body: { to: N, text: L("Olá!", "Hello!") }, res: { id: "3EB0...", timestamp: "2026-12-14T09:10:00-03:00" } },

    // ---------- Diagnóstico ----------
    { tag: T.diag, m: "get", p: "/server/status", auth: "global", s: L("Status do servidor", "Server status"),
      d: L("Versão, tempo no ar, memória, conexões por status, RabbitMQ, eventos parados, limite das filas (queueLimit: limite, se a política está gravada e as filas que chegaram ao limite e estão descartando as mais antigas) e configurações.",
        "Version, uptime, memory, connections by status, RabbitMQ, pending events, queue limit (queueLimit: the limit, whether the policy is applied and the queues that reached it and are dropping the oldest messages) and settings."),
      res: { version: VERSION, uptime: "3h12m", instances: { total: 3, online: 2, connected: 2, disconnected: 1 }, rabbitmq: { configured: true, connected: true }, outboxPending: 0,
        queueLimit: { limit: 15000, applied: true, atLimit: [{ name: L("empresa.comercial.9ce35207.message", "my-company.sales.9ce35207.message"), messages: 15000 }], checkedAt: "2026-12-15T13:40:00-03:00" },
        settings: { ffmpeg: "/usr/bin/ffmpeg", queueNaming: "descriptive", qrMaxCodes: 4, panel: true, mcp: true, mcpReadOnly: false } } },
    { tag: T.diag, m: "get", p: "/server/events", auth: "global", s: L("Eventos em tempo real (SSE)", "Real-time events (SSE)"),
      d: L("Canal aberto (text/event-stream) que o painel usa para se atualizar sozinho. Ao abrir manda event: ready; a cada mudança numa conexão (criada, apagada, status, configuração, proxy, chave), vinda do painel, da API, do MCP ou da própria conexão, manda event: instance com {kind, id}; se avisos se perderam, event: resync (recarregue tudo); e um comentário : ping a cada 25 s. Use fetch com a chave no cabeçalho apikey (o EventSource do navegador não manda cabeçalhos).",
        "Open channel (text/event-stream) the panel uses to refresh on its own. On open it sends event: ready; on every change to a connection (created, deleted, status, settings, proxy, key), from the panel, the API, MCP or the connection itself, it sends event: instance with {kind, id}; if notices were lost, event: resync (reload everything); and a : ping comment every 25 s. Use fetch with the key in the apikey header (the browser's EventSource does not send headers)."),
      res: "event: instance\ndata: {\"kind\":\"instance\",\"id\":\"9ce35207-...\"}" },
    { tag: T.diag, m: "get", p: "/server/resources", auth: "global", s: L("CPU, memória e disco", "CPU, memory and disk"),
      d: L("Uso de CPU e memória do serviço (process), do contêiner com os limites do Docker (container, cgroup v2), da máquina (host) e espaço em disco (disk). A CPU é medida numa janela de 0,5 s. Fora do Linux só vêm os números do processo (note explica).",
        "CPU and memory usage of the service (process), the container with Docker limits (container, cgroup v2), the machine (host) and disk space (disk). CPU is measured over a 0.5 s window. Outside Linux only the process numbers come (note explains)."),
      res: { at: "2026-12-15T14:00:00-03:00", os: "linux", cpus: 4, process: { cpuPercent: 3.2, rssMB: 84.1, heapMB: 31.5, sysMB: 70.2, goroutines: 210 },
        container: { memoryUsedMB: 120.5, memoryLimitMB: 2048, memoryPercent: 5.9, cpuLimit: 0 }, host: { cpuPercent: 12.4, memoryTotalMB: 7962, memoryUsedMB: 3120, memoryPercent: 39.2, load1: 0.42 },
        disk: { path: "/", totalGB: 79.2, freeGB: 51.3, usedPercent: 35.2 } } },
    { tag: T.diag, m: "get", p: "/server/queues", auth: "global", s: L("Filas do RabbitMQ", "RabbitMQ queues"),
      d: L("Todas as filas do RabbitMQ, as maiores primeiro: mensagens (total, prontas, sem confirmação), consumidores e estado; mais o total de mensagens, quantas filas estão sem consumidor e o limite por fila. Fila com mensagens acumulando e consumers 0 = ninguém lendo.",
        "All RabbitMQ queues, largest first: messages (total, ready, unacknowledged), consumers and state; plus the total messages, how many queues have no consumer and the per-queue limit. A queue piling up messages with consumers 0 = nobody reading."),
      res: { queues: [{ name: L("empresa.comercial.9ce35207.message", "my-company.sales.9ce35207.message"), messages: 1200, ready: 1200, unacked: 0, consumers: 0, state: "running" }], total: 12, messages: 1200, withoutConsumer: 1, limit: 15000 } },
    { tag: T.diag, m: "delete", p: "/server/queues/{name}/messages", auth: "global", s: L("Esvaziar uma fila do RabbitMQ", "Purge a RabbitMQ queue"),
      d: L("Apaga as mensagens prontas da fila (a fila continua existindo e os consumidores seguem ligados). Não dá para desfazer. 404 se a fila não existir.",
        "Deletes the queue's ready messages (the queue keeps existing and consumers stay attached). Cannot be undone. 404 if the queue does not exist."),
      res: { queue: L("empresa.comercial.9ce35207.message", "my-company.sales.9ce35207.message"), purged: 1200 } },
    { tag: T.diag, m: "get", p: "/server/mcp-audit", auth: "global", s: L("Auditoria do MCP", "MCP audit log"),
      d: L("Tudo o que uma IA fez pelo MCP, mais recentes primeiro: ferramenta, alvo (conexão ou fila), quem chamou (chave global ou da conexão), resultado e quando. Guardado 90 dias. Query: limit (até 1000, padrão 200) e q (trecho do nome da ferramenta ou da conexão).",
        "Everything an AI did through MCP, newest first: tool, target (connection or queue), caller (global or connection key), result and when. Kept for 90 days. Query: limit (up to 1000, default 200) and q (part of the tool or connection name)."),
      res: { entries: [{ id: 42, at: "2026-12-15T14:00:00-03:00", tool: "esvaziar_fila", instance: L("empresa.comercial.9ce35207.message", "my-company.sales.9ce35207.message"), caller: "chave global", outcome: "ok" }], retentionDays: 90 } },
    { tag: T.diag, m: "post", p: "/server/restart", auth: "global", s: L("Reiniciar o serviço", "Restart the service"),
      d: L("Responde 202 e, 1 s depois, o serviço se encerra com calma (como no SIGTERM); o Docker (restart: unless-stopped) o sobe de novo e as conexões voltam sozinhas em alguns segundos. Fora do Docker o processo só se encerra.",
        "Answers 202 and, 1 s later, the service shuts down gracefully (as on SIGTERM); Docker (restart: unless-stopped) starts it again and connections come back on their own within seconds. Outside Docker the process just exits."),
      code: 202, res: { restarting: true, message: "o serviço vai se encerrar em 1 s e o Docker o sobe de novo" } },
    { tag: T.diag, m: "get", p: "/server/settings", auth: "global", s: L("Configurações do servidor (MCP e limite das filas)", "Server settings (MCP and queue limit)"),
      d: L("Se o MCP está ligado, se está em modo só leitura, o limite de mensagens por fila do RabbitMQ (0 = sem limite) e a situação da chave do MCP (mcpKey, sem a chave). A escolha fica gravada no banco; MCP_ENABLED, MCP_READONLY e QUEUE_MAX_LENGTH só dão o valor inicial.",
        "Whether MCP is on, whether it is read-only, the per-queue RabbitMQ message limit (0 = no limit) and the MCP key status (mcpKey, without the key). The choice is saved in the database; MCP_ENABLED, MCP_READONLY and QUEUE_MAX_LENGTH only give the initial value."),
      res: { mcpEnabled: true, mcpReadOnly: false, queueMaxLength: 15000, mcpKey: { configured: true, createdAt: "2026-12-17T10:00:00Z", hint: "9f3a" } } },
    { tag: T.diag, m: "get", p: "/server/security", auth: "global", s: L("Segurança: regras e IPs bloqueados", "Security: rules and blocked IPs"),
      d: L("Regras do limite de tentativas (maxFailures chaves erradas em 1 minuto bloqueiam o IP por blockSeconds; 0 desliga), IPs que nunca são bloqueados, IPs bloqueados agora (motivo, desde, até), o seu IP como o servidor vê e se há TRUSTED_PROXIES.",
        "Failed-attempt rules (maxFailures wrong keys in 1 minute block the IP for blockSeconds; 0 turns it off), IPs that are never blocked, IPs blocked now (reason, since, until), your IP as the server sees it and whether TRUSTED_PROXIES is set."),
      res: { settings: { maxFailures: 10, blockSeconds: 900, allowIPs: ["10.0.0.12"] }, blocked: [{ ip: "203.0.113.9", since: "2026-12-17T10:00:00Z", until: "2026-12-17T10:15:00Z", failures: 10, lastPath: "GET /instances" }], clientIp: "198.51.100.4", trustedProxies: false, windowSeconds: 60, outbound: { enabled: true, allowNetworks: ["10.0.0.12"] } } },
    { tag: T.diag, m: "put", p: "/server/security", auth: "global", s: L("Trocar as regras de segurança", "Change the security rules"),
      d: L("Muda na hora, sem reiniciar; campos ausentes ficam como estão. maxFailures de 0 (desligado) a 1000; blockSeconds de 60 a 604800 (7 dias); allowIPs = IPs ou redes (CIDR) que nunca são bloqueados (liberar um IP bloqueado solta ele na hora). Bloqueio de endereços internos (SSRF): outboundEnabled liga/desliga (vem desligada numa instalação nova; recomendado ligar em produção) e outboundAllow = IPs ou redes internas liberadas (ex.: quem recebe o webhook).",
        "Takes effect immediately, without a restart; missing fields stay as they are. maxFailures from 0 (off) to 1000; blockSeconds from 60 to 604800 (7 days); allowIPs = IPs or networks (CIDR) that are never blocked (allowing a blocked IP releases it right away). Internal address blocking (SSRF): outboundEnabled turns it on/off (off in a new installation; turning it on is recommended in production) and outboundAllow = allowed internal IPs or networks (e.g. whoever receives the webhook)."),
      body: { maxFailures: 10, blockSeconds: 600, allowIPs: ["10.0.0.12"], outboundEnabled: true, outboundAllow: ["10.0.0.12"] } },
    { tag: T.diag, m: "delete", p: "/server/security/blocked/{ip}", auth: "global", s: L("Desbloquear um IP", "Unblock an IP"),
      d: L("Tira o bloqueio e as falhas contadas do IP (ex.: o próprio sistema errou a chave). unblocked=false se ele não estava bloqueado.",
        "Removes the block and the counted failures of the IP (e.g. your own system got the key wrong). unblocked=false if it was not blocked."),
      res: { ip: "203.0.113.9", unblocked: true } },
    { tag: T.diag, m: "get", p: "/server/alerts", auth: "global", s: L("Alertas: configuração e últimos envios", "Alerts: settings and last deliveries"),
      d: L("Avisos de conexão fora do ar e de backup que falhou, por Telegram, e-mail e webhook. Os segredos nunca voltam (só hasToken e hasPassword). last = último envio de cada canal; pending = avisos esperando para sair.",
        "Messages about offline connections and failed backups, by Telegram, e-mail and webhook. Secrets are never returned (only hasToken and hasPassword). last = last delivery of each channel; pending = alerts waiting to be sent."),
      res: { settings: ALERTS, last: { telegram: { at: "2026-12-22T10:00:00-03:00", ok: true } }, pending: 0 } },
    { tag: T.diag, m: "put", p: "/server/alerts", auth: "global", s: L("Configurar os alertas", "Configure the alerts"),
      d: L("Manda a configuração inteira. waitMinutes (1 a 1440) = tempo fora do ar até avisar; saída do aparelho, bloqueio e sessão aberta em outro lugar avisam na hora. muted = IDs das conexões que não avisam. telegramToken e emailPassword vazios mantêm os salvos. email.security: tls, starttls ou none.",
        "Send the whole configuration. waitMinutes (1 to 1440) = time offline before alerting; logged out, banned and session opened elsewhere alert immediately. muted = IDs of the connections that do not alert. Empty telegramToken and emailPassword keep the saved ones. email.security: tls, starttls or none."),
      body: { ...ALERTS, telegramToken: "", emailPassword: "" } },
    { tag: T.diag, m: "post", p: "/server/alerts/test", auth: "global", s: L("Enviar um alerta de teste", "Send a test alert"),
      d: L("Mesmo corpo do PUT mais channel (telegram, webhook ou email). Usa o que veio no corpo, sem salvar. 400 com o motivo se o canal recusar.",
        "Same body as the PUT plus channel (telegram, webhook or email). Uses what is in the body, without saving. 400 with the reason if the channel refuses."),
      body: { ...ALERTS, channel: "telegram", telegramToken: "", emailPassword: "" }, res: { sent: true } },
    { tag: T.diag, m: "post", p: "/server/alerts/telegram/chats", auth: "global", s: L("Achar o chat do Telegram", "Find the Telegram chat"),
      d: L("Lista quem falou com o bot nas últimas 24 horas, para descobrir o chatId. telegramToken vazio usa o salvo.",
        "Lists who talked to the bot in the last 24 hours, to find the chatId. An empty telegramToken uses the saved one."),
      body: { telegramToken: "" }, res: [{ id: "-1001234567890", title: L("Equipe", "Team"), type: "supergroup" }] },
    { tag: T.diag, m: "get", p: "/server/backups", auth: "global", s: L("Backups: lista e configuração", "Backups: list and settings"),
      d: L("Backups guardados no servidor, configuração e resultado do último. Com s3=1, junta os que estão no S3. persistent=false: a pasta não é um volume. paused=true: conexões paradas para a mudança de servidor.",
        "Backups stored on the server, settings and the last result. With s3=1, also those on S3. persistent=false: the folder is not a volume. paused=true: connections stopped for the server move."),
      q: { s3: L("1 = consultar também o S3", "1 = also query S3") },
      res: { settings: BACKUP, last: { at: "2026-12-22T03:00:00-03:00", name: "auto-20261222-030000.icb", ok: true }, items: [{ name: "auto-20261222-030000.icb", kind: "auto", createdAt: "2026-12-22T03:00:00-03:00", size: 142336, local: true, remote: true }], persistent: true, timezone: "-03", now: "2026-12-22T10:00:00-03:00", paused: false } },
    { tag: T.diag, m: "post", p: "/server/backups", auth: "global", s: L("Fazer um backup agora", "Make a backup now"),
      d: L("As conexões continuam no ar. Com move: true, para todas as conexões antes (mudança de servidor): elas só voltam com POST /server/connections/resume.",
        "Connections stay online. With move: true, stops every connection first (server move): they only come back with POST /server/connections/resume."),
      body: { move: false }, code: 201, res: { name: "manual-20261222-101500.icb", kind: "manual", createdAt: "2026-12-22T10:15:00-03:00", size: 142336, local: true, remote: false } },
    { tag: T.diag, m: "put", p: "/server/backups/settings", auth: "global", s: L("Configurar os backups", "Configure the backups"),
      d: L("Horário no fuso do servidor (TZ), quantos diários (1 a 60) e semanais (0 a 52) guardar, e envio para S3. Com o S3 ligado, o acesso é testado antes de salvar. s3SecretKey vazia mantém a salva.",
        "Time in the server's time zone (TZ), how many daily (1 to 60) and weekly (0 to 52) to keep, and upload to S3. With S3 on, access is tested before saving. An empty s3SecretKey keeps the saved one."),
      body: { ...BACKUP, s3SecretKey: "" } },
    { tag: T.diag, m: "get", p: "/server/backups/{name}", auth: "global", s: L("Baixar um backup", "Download a backup"),
      d: L("O arquivo .icb (criptografado com a TOKEN_ENCRYPTION_KEY), do servidor ou do S3.", "The .icb file (encrypted with TOKEN_ENCRYPTION_KEY), from the server or from S3.") },
    { tag: T.diag, m: "delete", p: "/server/backups/{name}", auth: "global", s: L("Apagar um backup", "Delete a backup"),
      d: L("Apaga do servidor e do S3 (204).", "Deletes it from the server and from S3 (204)."), code: 204 },
    { tag: T.diag, m: "post", p: "/server/backups/restore", auth: "global", s: L("Restaurar: enviar e conferir", "Restore: send and check"),
      d: L("Recebe o arquivo no corpo (application/octet-stream) ou, em JSON, o name de um backup guardado. Só confere: nada muda até confirmar. Se o backup é de outro servidor, mande a TOKEN_ENCRYPTION_KEY dele no cabeçalho X-Backup-Key (sem ela: 422). 409 se for de outra versão.",
        "Takes the file in the body (application/octet-stream) or, as JSON, the name of a stored backup. It only checks: nothing changes until confirmed. If the backup is from another server, send its TOKEN_ENCRYPTION_KEY in the X-Backup-Key header (without it: 422). 409 if it is from another version."),
      body: { name: "auto-20261222-030000.icb" }, res: { backup: { createdAt: "2026-12-22T03:00:00Z", version: VERSION, connections: 7, paired: 7 }, currentConnections: 0 } },
    { tag: T.diag, m: "post", p: "/server/backups/restore/confirm", auth: "global", s: L("Restaurar: confirmar", "Restore: confirm"),
      d: L("Faz uma cópia de segurança do que há agora, reinicia o serviço e troca o banco antes de abrir as conexões (202). Se falhar, o banco fica como estava.",
        "Makes a safety copy of the current data, restarts the service and swaps the database before opening connections (202). If it fails, the database stays as it was."), code: 202 },
    { tag: T.diag, m: "delete", p: "/server/backups/restore", auth: "global", s: L("Restaurar: desistir", "Restore: cancel"),
      d: L("Descarta o arquivo enviado e ainda não confirmado.", "Discards the file sent and not yet confirmed."), code: 204 },
    { tag: T.diag, m: "post", p: "/server/connections/resume", auth: "global", s: L("Retomar as conexões pausadas", "Resume paused connections"),
      d: L("Desiste da mudança de servidor e abre as conexões aqui de novo. Nunca use com elas já abertas no servidor novo.", "Gives up the server move and opens the connections here again. Never use it with them already open on the new server.") },
    { tag: T.diag, m: "get", p: "/server/mcp-key", auth: "global", s: L("Chave do MCP (situação)", "MCP key (status)"),
      d: L("Se há chave do MCP, desde quando e os 4 últimos caracteres (a chave em si nunca é mostrada de novo). O /mcp aceita a chave do MCP (acesso total) ou a chave de uma conexão; a chave global não vale no MCP.",
        "Whether there is an MCP key, since when and its last 4 characters (the key itself is never shown again). /mcp accepts the MCP key (full access) or a connection key; the global key does not work on MCP."),
      res: { configured: true, createdAt: "2026-12-17T10:00:00Z", hint: "9f3a" } },
    { tag: T.diag, m: "post", p: "/server/mcp-key", auth: "global", s: L("Gerar ou trocar a chave do MCP", "Generate or replace the MCP key"),
      d: L("Gera uma chave nova (icmcp_ + 64 caracteres) e a devolve UMA vez; a anterior deixa de valer na hora. Sem reiniciar e sem afetar a API. No banco fica só o hash.",
        "Generates a new key (icmcp_ + 64 characters) and returns it ONCE; the previous one stops working right away. No restart and no effect on the API. Only the hash is stored."),
      code: 201, res: { key: "icmcp_...", createdAt: "2026-12-17T10:00:00Z", hint: "9f3a", replaced: false } },
    { tag: T.diag, m: "delete", p: "/server/mcp-key", auth: "global", s: L("Revogar a chave do MCP", "Revoke the MCP key"),
      d: L("A chave do MCP para de valer na hora (use se vazou). O MCP continua aceitando chaves de conexão. Sem reiniciar e sem afetar a API.",
        "The MCP key stops working right away (use it if it leaked). MCP keeps accepting connection keys. No restart and no effect on the API."),
      res: { revoked: true } },
    { tag: T.diag, m: "get", p: "/server/email", auth: "global", s: L("E-mail de contato e sinal de vida", "Contact email and heartbeat"),
      d: L("Situação do e-mail de contato opcional (pending = ninguém respondeu, skipped = pulou, saved = salvo), o e-mail, se o servidor do projeto confirmou o recebimento, o código aleatório da instalação e o último sinal de vida (de hora em hora, para o servidor de licenças do projeto).",
        "State of the optional contact email (pending = nobody answered, skipped, saved), the email, whether the project server confirmed it, the random installation code and the last heartbeat (hourly, to the project license server)."),
      res: { state: "saved", email: L("voce@empresa.com", "you@company.com"), sent: true, sentAt: "2026-12-18T02:40:35Z", installId: "c75ed2cf-5937-407e-9797-fbeede83c954", heartbeatEnabled: true, lastHeartbeat: "2026-12-18T02:40:35Z" } },
    { tag: T.diag, m: "put", p: "/server/email", auth: "global", s: L("Salvar o e-mail de contato", "Save the contact email"),
      d: L("Salva o e-mail (o mesmo da caixinha do rodapé do painel), substituindo o \"pulou\". Vai uma vez no próximo sinal de vida. 409 se já há e-mail salvo; 400 se o formato for inválido.",
        "Saves the email (the same as the panel footer box), replacing \"skipped\". It goes once in the next heartbeat. 409 if there is already a saved email; 400 if the format is invalid."),
      body: { email: L("voce@empresa.com", "you@company.com") }, res: { state: "saved", email: L("voce@empresa.com", "you@company.com"), sent: false, installId: "c75ed2cf-5937-407e-9797-fbeede83c954", heartbeatEnabled: true } },
    { tag: T.sys, m: "get", p: "/setup/email", auth: "nenhuma", s: L("Tela de boas-vindas (situação)", "Welcome screen (state)"),
      d: L("Aberta, sem chave: diz se o painel deve mostrar a tela de boas-vindas (pending) ou ir para a entrada (skipped, saved). Nunca devolve o e-mail.",
        "Open, no key: tells whether the panel should show the welcome screen (pending) or go to sign-in (skipped, saved). Never returns the email."),
      res: { state: "pending" } },
    { tag: T.sys, m: "post", p: "/setup/email", auth: "nenhuma", s: L("Responder a tela de boas-vindas", "Answer the welcome screen"),
      d: L("Aberta, sem chave, e só uma vez: {\"email\": \"...\"} salva o e-mail; {\"skip\": true} pula. Depois de respondida, 409 (aí só a chave global muda, em PUT /server/email).",
        "Open, no key, and only once: {\"email\": \"...\"} saves the email; {\"skip\": true} skips. Once answered, 409 (then only the global key changes it, with PUT /server/email)."),
      body: { email: L("voce@empresa.com", "you@company.com") }, res: { state: "saved" } },
    { tag: T.diag, m: "put", p: "/server/settings", auth: "global", s: L("Trocar o MCP e o limite das filas", "Change MCP and the queue limit"),
      d: L("Muda na hora, sem reiniciar. Campos ausentes ficam como estão. Desligado, /mcp responde 503. queueMaxLength (0 a 10.000.000; 0 = sem limite) grava no RabbitMQ a política inova-conecta-limite-filas (max-length + overflow drop-head) para todas as filas: passou do limite, descarta só as mensagens mais antigas. Se o RabbitMQ não aceitar, responde 502 e nada muda.",
        "Takes effect immediately, without a restart. Missing fields stay as they are. When off, /mcp answers 503. queueMaxLength (0 to 10,000,000; 0 = no limit) writes the inova-conecta-limite-filas policy (max-length + overflow drop-head) to RabbitMQ for all queues: beyond the limit, only the oldest messages are dropped. If RabbitMQ does not accept it, answers 502 and nothing changes."),
      body: { mcpEnabled: true, mcpReadOnly: false, queueMaxLength: 15000 }, res: { mcpEnabled: true, mcpReadOnly: false, queueMaxLength: 15000 } },
    { tag: T.diag, m: "get", p: "/logs", auth: "global", s: L("Logs do servidor", "Server logs"),
      d: L("Últimos registros em memória (até 2.000), sem senhas nem chaves. Query: instance (nome ou ID), level (debug, info, warn, error), q (texto), since (30m, 2h ou data RFC3339), limit (até 1000).",
        "Latest records in memory (up to 2,000), without passwords or keys. Query: instance (name or ID), level (debug, info, warn, error), q (text), since (30m, 2h or an RFC3339 date), limit (up to 1000)."),
      res: [{ time: "2026-12-14T09:10:00-03:00", level: "WARN", message: "conexão caiu; a biblioteca vai reconectar", instance: name, attrs: { instancia: name } }] },
    { tag: T.diag, m: "get", p: "/outbox", auth: "global", s: L("Eventos parados na fila de saída", "Events waiting in the outbox"),
      d: L("O que não chegou ao webhook ou ao RabbitMQ, por conexão e destino, com o último erro. Query: instance (ID).",
        "What did not reach the webhook or RabbitMQ, per connection and destination, with the last error. Query: instance (ID)."),
      res: [{ instanceId: "9ce35207-...", target: "webhook", destination: L("https://meu-sistema.exemplo", "https://my-system.example"), count: 3, oldest: "2026-12-14T09:00:00-03:00", attempts: 4, lastError: L("webhook respondeu 502", "webhook answered 502") }] },
    { tag: T.diag, m: "delete", p: "/instances/{id}/diagnostics", auth: "ambas", s: L("Limpar o diagnóstico", "Clear diagnostics"),
      d: L("Apaga o histórico de status da conexão (o servidor guarda 7 dias) e os logs dela em memória. Não mexe na conexão nem na sessão; o checklist do diagnóstico é sempre calculado na hora.",
        "Deletes the connection's status history (the server keeps 7 days) and its in-memory logs. Does not touch the connection or the session; the diagnostics checklist is always computed on demand."),
      res: { history: 12, logs: 38 } },
    { tag: T.diag, m: "get", p: "/instances/{id}/diagnostics", auth: "ambas", s: L("Diagnosticar conexão", "Diagnose connection"),
      d: L("Checklist (sessão, se está no ar, quedas em 24 h, webhook respondendo, RabbitMQ, eventos parados, proxy, erros recentes) com o que fazer, mais histórico e logs recentes. status: ok, warn ou fail. Os textos vêm no idioma do cabeçalho Accept-Language (pt-BR ou en).",
        "Checklist (session, online, drops in 24 h, webhook responding, RabbitMQ, pending events, proxy, recent errors) with what to do, plus history and recent logs. status: ok, warn or fail. Texts come in the language of the Accept-Language header (pt-BR or en)."),
      res: L({ status: "warn", summary: "Há pontos de atenção.", checks: [{ id: "quedas", label: "Quedas nas últimas 24 h", status: "warn", detail: "1 queda(s), a última há 8 min; a mais longa durou 2 min.", hint: "Se acontecer de novo, veja a internet do servidor e o proxy." }], history: [], pending: [], recentLogs: [] },
        { status: "warn", summary: "There are points that need attention.", checks: [{ id: "quedas", label: "Drops in the last 24 h", status: "warn", detail: "1 drop(s), the last one 8 min ago; the longest took 2 min.", hint: "If it happens again, check the server's internet and the proxy." }], history: [], pending: [], recentLogs: [] }) },
    { tag: T.diag, m: "get", p: "/instances/{id}/health", auth: "ambas", s: L("Saúde do número", "Number health"),
      d: L("Estimativa de risco do número: level = learning (primeiros 7 dias), green, yellow ou red, com os motivos (signals) e o que fazer. numbers = contagens usadas; days = últimos 30 dias. Conta só o que sai pela API para pessoas. Os textos vêm no idioma do cabeçalho Accept-Language.", "Risk estimate of the number: level = learning (first 7 days), green, yellow or red, with the reasons (signals) and what to do. numbers = counts used; days = last 30 days. It only counts what the API sends to people. Texts come in the language of the Accept-Language header."),
      res: { level: "yellow", since: "2026-12-22T10:00:00-03:00", checkedAt: "2026-12-22T10:05:00-03:00", newConnection: false,
        signals: [{ id: "undelivered", level: "yellow", value: 0.38, normal: 0.09, text: L("38% das mensagens não foram entregues em 6 horas (o normal deste número é 9%).", "38% of the messages were not delivered within 6 hours (this number's normal is 9%)."), hint: L("Pare os envios em massa e confira se a lista tem números antigos ou errados.", "Stop bulk sending and check the list for old or wrong numbers.") }],
        numbers: { sent: 100, undelivered: 38, normalUndelivered: 0.09, newContacts: 12, normalNewContacts: 10, called: 60, replied: 21, sameText: 4, perMinute: 2 },
        days: [{ day: "2026-12-22", sent: 100, undelivered: 38, newContacts: 12, replied: 5 }] } },
    { tag: T.diag, m: "get", p: "/instances/{id}/history", auth: "ambas", s: L("Histórico de status", "Status history"),
      d: L("Mudanças de status dos últimos 7 dias, da mais recente para a mais antiga. Query: limit (até 500).", "Status changes in the last 7 days, newest first. Query: limit (up to 500)."),
      res: [{ status: "connected", at: "2026-12-14T09:10:00-03:00" }, { status: "reconnecting", reason: "", at: "2026-12-14T09:09:40-03:00" }] },
    { tag: T.diag, m: "get", p: "/instances/{id}/logs", auth: "ambas", s: L("Logs de uma conexão", "Logs of a connection"),
      d: L("Mesmos filtros de GET /logs, só desta conexão (vale com a chave da conexão).", "Same filters as GET /logs, only for this connection (works with the connection key).") },
    { tag: T.diag, m: "post", p: "/instances/{id}/reconnect", auth: "ambas", s: L("Reconectar", "Reconnect"),
      d: L("Derruba e abre de novo a conexão (conexão presa ou depois de trocar o proxy).", "Drops and reopens the connection (stuck connection or after changing the proxy).") },
    { tag: T.diag, m: "post", p: "/instances/{id}/webhook/test", auth: "ambas", s: L("Testar webhook", "Test webhook"),
      d: L("Manda um evento WebhookTest (mesmo envelope dos eventos reais) direto ao webhook e devolve o que ele respondeu.", "Sends a WebhookTest event (same envelope as real events) straight to the webhook and returns what it answered."),
      res: { ok: true, status: 200, ms: 84, response: "{\"ok\":true}" } },

    // ---------- Formato Evolution Go: instância ----------
    { tag: T.evo, m: "post", p: "/instance/create", auth: "global", s: L("Criar instância", "Create instance"),
      body: { name: L("Comercial", "Sales"), token: L("chave-escolhida-com-16-a-128-caracteres", "chosen-key-with-16-to-128-characters"), tenant: company,
        advancedSettings: { alwaysOnline: false, rejectCall: false, msgRejectCall: "", readMessages: false, ignoreGroups: false, ignoreStatus: true } }, evo: true },
    { tag: T.evo, m: "get", p: "/instance/all", auth: "global", s: L("Listar instâncias", "List instances"), evo: true },
    { tag: T.evo, m: "get", p: "/instance/info/{id}", auth: "global", s: L("Dados de uma instância", "Instance data"), evo: true },
    { tag: T.evo, m: "delete", p: "/instance/delete/{id}", auth: "global", s: L("Apagar instância", "Delete instance"),
      d: L("Igual a DELETE /instances/{id}, inclusive as filas no RabbitMQ.", "Same as DELETE /instances/{id}, including the RabbitMQ queues."), evo: true },
    { tag: T.evo, m: "post", p: "/instance/forcereconnect/{id}", auth: "ambas", s: L("Reconectar pela sessão guardada do número", "Reconnect using the number's stored session"), body: { number: N }, evo: true },
    { tag: T.evo, m: "post", p: "/instance/connect", auth: "conexao", s: L("Gravar webhook/eventos e conectar", "Save webhook/events and connect"),
      d: L("Campo ausente mantém o valor salvo. phone pede código de pareamento. history (opcional): importação de conversas do período no próximo pareamento, só pelo webhook (eventos HistoryImport e HistoryMessages); null cancela. Mudança de fato no webhook, eventos ou RabbitMQ avisa o webhook (evento InstanceUpdated).",
        "A missing field keeps the saved value. phone requests a pairing code. history (optional): chat history import of the period on the next pairing, webhook only (HistoryImport and HistoryMessages events); null cancels. An actual change to webhook, events or RabbitMQ notifies the webhook (InstanceUpdated event)."),
      body: { webhookUrl: hook, subscribe: ["MESSAGE", "SEND_MESSAGE", "READ_RECEIPT", "CONNECTION", "QRCODE"], rabbitmqEnable: "enabled", phone: "", history: { from: "2026-11-01", to: "2026-11-30", groups: false } },
      res: { message: "success", data: { jid: "", webhookUrl: hook, eventString: "MESSAGE,..." } }, evo: true },
    { tag: T.evo, m: "get", p: "/instance/qr", auth: "conexao", s: L("QR code atual", "Current QR code"), res: { message: "success", data: { qrcode: "data:image/png;base64,...", code: "2@..." } }, evo: true },
    { tag: T.evo, m: "get", p: "/instance/status", auth: "conexao", s: "Status", res: { message: "success", data: { Connected: true, LoggedIn: true, Name: L("Nome do perfil", "Profile name") } }, evo: true },
    { tag: T.evo, m: "post", p: "/instance/disconnect", auth: "conexao", s: L("Desconectar", "Disconnect"), evo: true },
    { tag: T.evo, m: "delete", p: "/instance/history", auth: "conexao", s: L("Cancelar a importação de conversas", "Cancel the chat history import"),
      d: L("Apaga o pedido de importação e, se estiver rodando, para de mandar lotes; o webhook recebe HistoryImport com status cancelled. Os lotes já mandados não voltam.",
        "Deletes the import request and, if it is running, stops sending batches; the webhook receives HistoryImport with status cancelled. Batches already sent are not taken back."),
      res: { message: "success", data: { cancelled: true, wasRunning: true } } },
    { tag: T.evo, m: "post", p: "/instance/reconnect", auth: "conexao", s: L("Reconectar", "Reconnect"), evo: true },
    { tag: T.evo, m: "delete", p: "/instance/logout", auth: "conexao", s: L("Sair do aparelho", "Log out of the device"), evo: true },
    { tag: T.evo, m: "get", p: "/instance/{id}/advanced-settings", auth: "conexao", s: L("Ler opções avançadas", "Read advanced options"), evo: true },
    { tag: T.evo, m: "put", p: "/instance/{id}/advanced-settings", auth: "conexao", s: L("Gravar opções avançadas", "Save advanced options"),
      d: L("Mudança de fato avisa o webhook (evento InstanceUpdated).", "An actual change notifies the webhook (InstanceUpdated event)."),
      body: { alwaysOnline: false, rejectCall: true, msgRejectCall: noCalls, readMessages: false, ignoreGroups: false, ignoreStatus: true }, evo: true },

    // ---------- Envio ----------
    { tag: T.send, m: "post", p: "/send/text", auth: "conexao", s: L("Texto", "Text"), body: { number: N, text: L("Olá! *negrito* _itálico_", "Hello! *bold* _italic_"), formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/media", auth: "conexao", s: L("Mídia (foto, vídeo, áudio, documento)", "Media (photo, video, audio, document)"),
      d: L("type: image, video, ptv, audio (sempre voz) ou document. url: endereço http(s), data URI ou base64. Também aceita multipart (campo file). Com a proteção de endereços internos ligada, URLs da rede interna são bloqueadas, salvo as redes liberadas.",
        "type: image, video, ptv, audio (always a voice note) or document. url: http(s) address, data URI or base64. Also accepts multipart (file field). With the internal address protection on, internal network URLs are blocked, except the allowed networks."),
      body: { number: N, type: "image", url: "https://picsum.photos/600/400", caption: L("Legenda", "Caption"), filename: L("foto.jpg", "photo.jpg"), formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/sticker", auth: "conexao", s: L("Figurinha", "Sticker"),
      d: L("WebP vai como veio; PNG/JPG viram WebP 512x512; GIF vira figurinha animada.", "WebP is sent as is; PNG/JPG become 512x512 WebP; GIF becomes an animated sticker."),
      body: { number: N, sticker: "https://picsum.photos/300", formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/location", auth: "conexao", s: L("Localização", "Location"), body: { number: N, latitude: -23.5505, longitude: -46.6333, name: "Praça da Sé", address: "São Paulo - SP", formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/contact", auth: "conexao", s: L("Cartão de contato", "Contact card"), body: { number: N, vcard: { fullName: "Maria Silva", organization: store, phone: "5511988887777" }, formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/poll", auth: "conexao", s: L("Enquete", "Poll"),
      d: L("De 2 a 12 opções. maxAnswer 1 = uma resposta; 0 = várias.", "From 2 to 12 options. maxAnswer 1 = single answer; 0 = multiple."),
      body: { number: N, question: L("Qual horário prefere?", "Which time do you prefer?"), options: L(["Manhã", "Tarde", "Noite"], ["Morning", "Afternoon", "Evening"]), maxAnswer: 1, formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/link", auth: "conexao", s: L("Texto com prévia de link", "Text with link preview"), body: { number: N, text: L("Veja: https://go.dev", "See: https://go.dev"), formatJid: true }, send: true },
    { tag: T.send, m: "post", p: "/send/button", auth: "conexao", s: L("Botões", "Buttons"),
      d: L("type: reply (até 3), url, copy, call, pix (sozinho). reply não se mistura com url/copy/call.", "type: reply (up to 3), url, copy, call, pix (alone). reply does not mix with url/copy/call."),
      body: { number: N, title: L("Confirma o pedido?", "Confirm the order?"), description: L("Pedido #123", "Order #123"), footer: store, formatJid: true,
        buttons: [{ type: "reply", id: L("sim", "yes"), displayText: L("Sim", "Yes") }, { type: "reply", id: L("nao", "no"), displayText: L("Não", "No") }] }, send: true },
    { tag: T.send, m: "post", p: "/send/carousel", auth: "conexao", s: L("Carrossel", "Carousel"),
      d: L("1 a 10 cards. Botões: REPLY, URL (id = endereço), CALL (id = telefone), COPY (copyCode).", "1 to 10 cards. Buttons: REPLY, URL (id = address), CALL (id = phone), COPY (copyCode)."),
      body: { number: N, body: L("Confira as ofertas", "Check out the deals"), footer: store, formatJid: true,
        cards: [{ header: { title: L("Tênis", "Sneakers"), subtitle: L("R$ 199", "$199"), imageUrl: "https://picsum.photos/600/400" }, body: { text: L("Tamanhos 34 a 44", "Sizes 34 to 44") }, buttons: [{ type: "REPLY", displayText: L("Quero este", "I want this one"), id: L("tenis", "sneakers") }] }] }, send: true },
    { tag: T.send, m: "post", p: "/send/story", auth: "conexao", s: L("Story (Status)", "Story (Status)"),
      d: L("type: text (com backgroundColor, textColor e font), image, video (caption) ou audio (backgroundColor). url: endereço http(s), data URI ou base64; também aceita multipart (campo file). Vai para os contatos salvos na agenda do celular, conforme a privacidade do Status; recipients diz para quantos foi endereçado. Para apagar: /message/delete com chat status@broadcast.",
        "type: text (with backgroundColor, textColor and font), image, video (caption) or audio (backgroundColor). url: http(s) address, data URI or base64; also accepts multipart (file field). Goes to the contacts saved in the phone's address book, following the Status privacy; recipients says how many it was addressed to. To delete: /message/delete with chat status@broadcast."),
      body: { type: "text", text: L("Novidades hoje!", "New arrivals today!"), backgroundColor: "#6D28D9", textColor: "#FFFFFF", font: "bold" }, send: true },
    { tag: T.send, m: "post", p: "/send/list", auth: "conexao", s: L("Lista (não suportada)", "List (not supported)"),
      d: L("Responde 501: nenhum formato de lista aparece no iPhone. Use botões ou menu numerado.", "Answers 501: no list format shows on iPhone. Use buttons or a numbered menu."), code: 501 },

    // ---------- Mensagens ----------
    { tag: T.msg, m: "post", p: "/message/react", auth: "conexao", s: L("Reagir", "React"), body: { number: N + "@s.whatsapp.net", id: "3EB0...", reaction: "👍", fromMe: false }, send: true },
    { tag: T.msg, m: "post", p: "/message/edit", auth: "conexao", s: L("Editar", "Edit"), body: { chat: N + "@s.whatsapp.net", messageId: "3EB0...", message: L("Texto novo", "New text") }, res: { message: "success", data: { messageId: "3EB0...", timestamp: "..." } } },
    { tag: T.msg, m: "post", p: "/message/delete", auth: "conexao", s: L("Apagar para todos", "Delete for everyone"), body: { chat: N + "@s.whatsapp.net", messageId: "3EB0..." }, res: { message: "success", data: { messageId: "3EB0...", timestamp: "..." } } },
    { tag: T.msg, m: "post", p: "/message/markread", auth: "conexao", s: L("Marcar como lida", "Mark as read"), body: { number: N + "@s.whatsapp.net", id: ["3EB0..."] }, res: { message: "success", data: { timestamp: "..." } } },
    { tag: T.msg, m: "post", p: "/message/presence", auth: "conexao", s: L("Digitando / gravando", "Typing / recording"), body: { number: N, state: "composing", isAudio: false }, res: { message: "success", data: { timestamp: "..." } } },
    { tag: T.msg, m: "post", p: "/message/status", auth: "conexao", s: L("Status de uma mensagem enviada", "Status of a sent message"), body: { id: "3EB0..." },
      res: { message: "success", data: { result: { message_id: "3EB0...", status: "Delivered", timestamp: "...", source: "api" } } } },

    // ---------- Usuário ----------
    { tag: T.user, m: "post", p: "/user/check", auth: "conexao", s: L("Conferir números", "Check numbers"), body: { number: [N], formatJid: true },
      res: { message: "success", data: { Users: [{ Query: N, IsInWhatsapp: true, JID: N + "@s.whatsapp.net", RemoteJID: N + "@s.whatsapp.net", LID: "123@lid", PhoneNumber: "", VerifiedName: "" }] } } },
    { tag: T.user, m: "post", p: "/user/avatar", auth: "conexao", s: L("Foto de perfil", "Profile picture"), body: { number: N, preview: false }, res: { message: "success", data: { url: "https://...", id: "1", type: "image" } } },
    { tag: T.user, m: "get", p: "/user/contacts", auth: "conexao", s: L("Contatos", "Contacts"), res: { message: "success", data: [{ Jid: N + "@s.whatsapp.net", Found: true, FullName: "Maria", PushName: "Maria", BusinessName: "" }] } },
    { tag: T.user, m: "post", p: "/user/profileName", auth: "conexao", s: L("Mudar o nome do perfil", "Change the profile name"),
      d: L("Muda o perfil real da conta conectada.", "Changes the real profile of the connected account."), body: { name: store }, res: { message: "success", data: { success: true } } },
    { tag: T.user, m: "post", p: "/user/profilePicture", auth: "conexao", s: L("Mudar a foto do perfil", "Change the profile picture"),
      d: L("Muda a foto real da conta conectada. image: URL, data URI ou base64 (até 10 MB).", "Changes the real picture of the connected account. image: URL, data URI or base64 (up to 10 MB)."),
      body: { image: "https://picsum.photos/640" }, res: { message: "success", data: { success: true } } },
  ];
  return { R, T };
}

const sendResponse = { message: "success", data: { Info: { ID: "3EB0B624E97D99B205EB8D", Chat: N + "@s.whatsapp.net", IsFromMe: true, Timestamp: "2026-12-14T09:10:00-03:00" }, Message: {} } };

const security = {
  global: [{ chaveGlobal: [] }],
  conexao: [{ chaveConexao: [] }],
  ambas: [{ chaveGlobal: [] }, { chaveConexao: [] }],
  nenhuma: [],
};

function build(lang) {
  const L = (pt, en) => (lang === "en" ? en : pt);
  const { R, T } = routes(L);
  const paths = {};
  for (const r of R) {
    const op = {
      tags: [r.tag],
      summary: r.s,
      ...(r.d ? { description: r.d } : {}),
      "x-auth": r.auth,
      security: security[r.auth],
      parameters: [...r.p.matchAll(/\{(\w+)\}/g)].map((m) => ({ name: m[1], in: "path", required: true, schema: { type: "string" },
        description: m[1] === "name" ? L("Nome da fila", "Queue name") : m[1] === "ip" ? L("IP bloqueado", "Blocked IP") : L("ID da conexão", "Connection ID") }))
        .concat(Object.entries(r.q || {}).map(([name, description]) => ({ name, in: "query", required: false, schema: { type: "string" }, description }))),
      responses: {},
    };
    if (r.body) op.requestBody = { required: true, content: { "application/json": { schema: { type: "object" }, example: r.body } } };
    const code = String(r.code || 200);
    if (r.png) op.responses["200"] = { description: L("Imagem PNG", "PNG image"), content: { "image/png": { schema: { type: "string", format: "binary" } } } };
    else if (code === "204") op.responses["204"] = { description: L("Sem conteúdo", "No content") };
    else {
      const example = r.res ?? (r.send ? sendResponse : r.evo ? { message: "success" } : undefined);
      op.responses[code] = { description: code === "501" ? L("Não suportado", "Not supported") : L("Sucesso", "Success"), ...(example !== undefined ? { content: { "application/json": { example } } } : {}) };
    }
    // Falha de envio de mensagem (API compatível): 500 com o texto real do erro.
    if ((r.send || r.p === "/message/delete" || r.p === "/message/edit") && r.code !== 501) {
      op.responses["500"] = { description: L("Falha no envio: o texto real do erro da biblioteca de mensagens (ex.: número sem conta, servidor recusou). Sem sessão ativa: no active session found.", "Send failure: the real error text of the messaging library (e.g. number without an account, server refused). No active session: no active session found."),
        content: { "application/json": { example: { error: "server returned error 479" } } } };
    }
    if (r.auth !== "nenhuma") {
      op.responses["429"] = { description: L("IP bloqueado por chaves erradas demais (cabeçalho Retry-After com os segundos que faltam). Desbloqueie na aba Segurança.", "IP blocked for too many wrong keys (Retry-After header with the seconds left). Unblock it in the Security tab."),
        content: { "application/json": { example: { error: L("muitas tentativas com chave inválida: este IP (203.0.113.9) está bloqueado por mais 15 min. Desbloqueie no painel, aba Segurança", "too many attempts with an invalid key: this IP (203.0.113.9) is blocked for another 15 min. Unblock it in the panel, Security tab") } } } };
    }
    op.responses["4XX"] = { description: L("Erro", "Error"), content: { "application/json": { example: { error: L("mensagem", "message") } } } };
    (paths[r.p] ||= {})[r.m] = op;
  }
  const spec = {
    openapi: "3.1.0",
    info: {
      title: "Inova Conecta Go",
      version: VERSION,
      description: L("API de conexões de mensagens (aparelho conectado). Duas APIs no mesmo servidor: a própria (/instances) e a compatível com o formato da Evolution Go (/instance, /send, /message, /user). Chave no cabeçalho apikey: a global abre tudo (menos o MCP, que usa a chave do MCP), a da conexão só ela. Chaves erradas demais bloqueiam o IP por um tempo (429 com Retry-After). Erro interno inesperado responde 500 com mensagem genérica; falha de envio de mensagem (rotas /send, reagir, apagar, editar) responde 500 com o texto real do erro. Guia completo: docs/pt-BR/api.md; segurança: docs/pt-BR/seguranca.md.",
        "Messaging connections API (linked device). Two APIs on the same server: the native one (/instances) and the one compatible with the Evolution Go format (/instance, /send, /message, /user). Key in the apikey header: the global key opens everything (except MCP, which uses the MCP key), a connection key only that connection. Too many wrong keys block the IP for a while (429 with Retry-After). Unexpected internal errors answer 500 with a generic message; a message send failure (/send routes, react, delete, edit) answers 500 with the real error text. Full guide: docs/api.md; security: docs/security.md."),
      license: { name: "GPL-3.0-only", url: "https://www.gnu.org/licenses/gpl-3.0.html" },
    },
    servers: [{ url: "/", description: L("Este servidor", "This server") }],
    components: {
      securitySchemes: {
        chaveGlobal: { type: "apiKey", in: "header", name: "apikey", description: L("GLOBAL_API_KEY do servidor (acesso total).", "The server's GLOBAL_API_KEY (full access).") },
        chaveConexao: { type: "apiKey", in: "header", name: "apikey", description: L("Chave de uma conexão (acesso só a ela).", "A connection key (access to that connection only).") },
      },
    },
    tags: [
      { name: T.sys },
      { name: T.conn, description: L("API própria: criar, conectar e configurar conexões.", "Native API: create, connect and configure connections.") },
      { name: T.diag, description: L("Logs, histórico, fila de saída, status do servidor e testes.", "Logs, history, outbox, server status and tests.") },
      { name: T.evo, description: L("Mesmos caminhos e respostas da Evolution Go.", "Same paths and responses as Evolution Go.") },
      { name: T.send, description: L("Rotas /send no formato da Evolution Go (chave da conexão).", "/send routes in the Evolution Go format (connection key).") },
      { name: T.msg },
      { name: T.user },
    ],
    paths,
  };
  return { spec, count: R.length };
}

const dir = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "public");
for (const [lang, file] of [["en", "openapi.json"], ["pt-BR", "openapi.pt-BR.json"]]) {
  const { spec, count } = build(lang);
  writeFileSync(path.join(dir, file), JSON.stringify(spec, null, 2) + "\n");
  console.log(`${file}: ${count} ${lang === "en" ? "routes" : "rotas"}`);
}
