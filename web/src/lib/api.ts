// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Cliente da API. A chave global fica só na aba (sessionStorage) e vai no
// cabeçalho "apikey" de cada chamada.

import { getLang, tr } from "@/lib/i18n";

export type Proxy = {
  protocol: string;
  host: string;
  port: string;
  username?: string;
  password?: string;
  hasPassword?: boolean;
};

export type Settings = {
  webhookUrl: string;
  events: string[];
  rabbitmq: boolean;
  alwaysOnline: boolean;
  rejectCall: boolean;
  readMessages: boolean;
  ignoreGroups: boolean;
  ignoreStatus: boolean;
  msgRejectCall: string;
};

export type Instance = {
  id: string;
  name: string;
  tenant: string;
  jid?: string;
  status: string;
  statusReason?: string;
  autoConnect: boolean;
  qrCount: number;
  settings: Settings;
  proxy?: Proxy;
  createdAt: string;
  updatedAt: string;
  connected: boolean;
  loggedIn: boolean;
  profileName?: string;
  health?: HealthLevel;
};

const STORE = "inova-conecta-painel";

type Session = { url: string; key: string };

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

let session: Session | null = (() => {
  try {
    return JSON.parse(sessionStorage.getItem(STORE) || "null");
  } catch {
    return null;
  }
})();

// Última resposta das consultas que abrem as páginas. Fica só na memória da aba
// (some ao sair): a página abre com ela na hora e se atualiza em seguida.
const REMEMBER = new Set(["/instances", "/server/status", "/server/settings", "/server/security", "/server/backups", "/server/alerts"]);
const last = new Map<string, unknown>();
export const peek = <T,>(path: string): T | null => (last.get(path) as T) ?? null;

export const auth = {
  get: () => session,
  set(s: Session) {
    last.clear();
    session = s;
    sessionStorage.setItem(STORE, JSON.stringify(s));
  },
  clear() {
    last.clear();
    session = null;
    sessionStorage.removeItem(STORE);
  },
};

/** request chama a API com a chave global (ou a chave informada). */
export async function request<T = unknown>(method: string, path: string, body?: unknown, key?: string): Promise<T> {
  if (!session) throw new ApiError(tr("sem sessão", "no session"), 401);
  const from = session;
  // Accept-Language: o servidor responde o diagnóstico e os erros no idioma do painel.
  const headers: Record<string, string> = { apikey: key ?? session.key, "Accept-Language": getLang() };
  const isForm = body instanceof FormData;
  if (body !== undefined && !isForm) headers["Content-Type"] = "application/json";
  const res = await fetch(session.url + path, {
    cache: "no-store",
    method,
    headers,
    body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
  });
  if (res.status === 204) return null as T;
  const text = await res.text();
  let data: any = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  if (!res.ok) throw new ApiError((data && data.error) || tr(`erro ${res.status}`, `error ${res.status}`), res.status);
  // Resposta de uma sessão que já saiu não é guardada.
  if (method === "GET" && key === undefined && from === session && REMEMBER.has(path)) last.set(path, data);
  return data as T;
}

/** raw faz a chamada e devolve tudo (para o testador da API). */
export async function raw(method: string, path: string, key: string, body?: string) {
  if (!session) throw new ApiError(tr("sem sessão", "no session"), 401);
  const started = performance.now();
  const res = await fetch(session.url + path, {
    cache: "no-store",
    method,
    headers: { apikey: key, ...(body ? { "Content-Type": "application/json" } : {}) },
    body: body || undefined,
  });
  const text = await res.text();
  return { status: res.status, ok: res.ok, ms: Math.round(performance.now() - started), text, contentType: res.headers.get("content-type") || "" };
}

export async function blobURL(path: string): Promise<string> {
  if (!session) throw new ApiError(tr("sem sessão", "no session"), 401);
  const res = await fetch(session.url + path, {
    cache: "no-store", headers: { apikey: session.key, "Accept-Language": getLang() } });
  if (!res.ok) throw new ApiError(tr(`erro ${res.status}`, `error ${res.status}`), res.status);
  return URL.createObjectURL(await res.blob());
}

export async function login(url: string, key: string) {
  const clean = url.trim().replace(/\/+$/, "");
  const res = await fetch(clean + "/instances", { headers: { apikey: key } });
  if (res.status === 401) throw new ApiError(tr("Chave inválida. Use a GLOBAL_API_KEY do servidor.", "Invalid key. Use the server's GLOBAL_API_KEY."), 401);
  if (!res.ok) throw new ApiError(tr(`A API respondeu ${res.status}.`, `The API answered ${res.status}.`), res.status);
  auth.set({ url: clean, key });
}

export async function health(): Promise<{ status: string; version: string; panel?: string }> {
  const res = await fetch((session?.url || "") + "/health", { cache: "no-store" });
  return res.json();
}

// E-mail de contato opcional. A tela de boas-vindas usa as rotas abertas
// /setup/email do próprio servidor (antes do login, sem chave).
export type EmailState = "pending" | "skipped" | "saved";

async function setupCall(method: string, body?: unknown): Promise<EmailState> {
  const res = await fetch(location.origin + "/setup/email", {
    cache: "no-store", method,
    headers: { "Accept-Language": getLang(), ...(body ? { "Content-Type": "application/json" } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new ApiError((data && data.error) || tr(`erro ${res.status}`, `error ${res.status}`), res.status);
  return data.state;
}

export const setupEmail = {
  state: () => setupCall("GET"),
  save: (email: string) => setupCall("POST", { email }),
  skip: () => setupCall("POST", { skip: true }),
};

export type ContactStatus = { state: EmailState; email?: string; sent: boolean; installId: string; heartbeatEnabled: boolean };

export type LogEntry = { time: string; level: string; message: string; instance?: string; attrs?: Record<string, string> };
export type Check = { id: string; label: string; status: "ok" | "warn" | "fail" | "info"; detail: string; hint?: string };
export type HistoryEvent = { status: string; reason?: string; at: string };
export type PendingDest = { instanceId: string; target: string; destination: string; count: number; oldest: string; attempts: number; lastError?: string };
export type Diagnostics = {
  instance: Instance; status: "ok" | "warn" | "fail"; summary: string; checks: Check[]; history: HistoryEvent[];
  pending: PendingDest[]; recentLogs: LogEntry[]; generatedAt: string;
};
export type ServerStatus = {
  version: string; startedAt: string; uptime: string; go: string; memoryMB: number;
  instances: Record<string, number>; rabbitmq: { configured: boolean; connected: boolean }; outboxPending: number;
  queueLimit: QueueLimit;
  settings: { ffmpeg: string; queueNaming: string; qrMaxCodes: number; panel: boolean; mcp: boolean; mcpReadOnly: boolean };
};
// Limite de mensagens por fila do RabbitMQ (política max-length + drop-head).
export type QueueLimit = {
  limit: number; applied: boolean; error?: string; checkedAt?: string;
  atLimit: { name: string; messages: number }[];
};
export type WebhookResult = { ok: boolean; status?: number; ms: number; error?: string; response?: string };

// Backups do banco (aba Backup).
export type BackupItem = { name: string; kind: "auto" | "manual" | "mudanca" | "antes-restaurar"; createdAt: string; size: number; local: boolean; remote: boolean };
export type BackupSettings = {
  enabled: boolean; time: string; daily: number; weekly: number;
  s3: { enabled: boolean; endpoint: string; region: string; bucket: string; folder: string; accessKey: string; hasSecret: boolean };
};
type BackupManifest = { createdAt: string; version: string; connections: number; paired: number };
export type BackupStatus = {
  settings: BackupSettings; items: BackupItem[]; s3Error?: string; persistent: boolean; timezone: string; paused: boolean;
  last?: { at: string; name?: string; ok: boolean; error?: string; s3Error?: string };
  restored?: { at: string; ok: boolean; error?: string; backup: BackupManifest };
};
export type BackupPreview = { backup: BackupManifest; currentConnections: number };

// Saúde do número (internal/health).
export type HealthLevel = "" | "learning" | "green" | "yellow" | "red";
export type NumberHealth = {
  level: HealthLevel; since?: string; learningUntil?: string; checkedAt?: string; newConnection: boolean;
  signals: { id: string; level: HealthLevel; value: number; normal?: number; text: string; hint: string }[];
  numbers: { sent: number; undelivered: number; normalUndelivered: number; newContacts: number; normalNewContacts: number; called: number; replied: number; sameText: number; perMinute: number };
  days: { day: string; sent: number; undelivered: number; newContacts: number; replied: number }[];
};
export function healthOf(level?: string) {
  switch (level) {
    case "green": return { label: tr("Saúde do número: boa", "Number health: good"), dot: "bg-success", icon: "text-success", box: "border-success/30 bg-success/10 text-success" };
    case "yellow": return { label: tr("Saúde do número: atenção", "Number health: attention"), dot: "bg-warning", icon: "text-warning", box: "border-warning/30 bg-warning/10 text-warning" };
    case "red": return { label: tr("Saúde do número: risco alto", "Number health: high risk"), dot: "bg-danger", icon: "text-danger", box: "border-danger/30 bg-danger/10 text-danger" };
  }
  return { label: tr("Conhecendo o número", "Getting to know the number"), dot: "bg-muted-foreground", icon: "text-muted-foreground/60", box: "border-border bg-muted text-muted-foreground" };
}

// Alertas (aba Alertas).
export type AlertChannel = "telegram" | "webhook" | "email";
export type AlertSettings = {
  serverName: string; waitMinutes: number; recovered: boolean; backups: boolean; health: boolean; lang: string; muted: string[];
  telegram: { enabled: boolean; chatId: string; hasToken: boolean };
  webhook: { enabled: boolean; url: string };
  email: { enabled: boolean; host: string; port: number; security: "tls" | "starttls" | "none"; user: string; from: string; to: string[]; hasPassword: boolean };
};
export type AlertStatus = { settings: AlertSettings; last: Partial<Record<AlertChannel, { at: string; ok: boolean; error?: string }>>; pending: number };
export type TelegramChat = { id: string; title: string; type: string };
type AlertBody = AlertSettings & { telegramToken: string; emailPassword: string };

async function stageRestore(source: File | string, key: string): Promise<BackupPreview> {
  if (!session) throw new ApiError(tr("sem sessão", "no session"), 401);
  const saved = typeof source === "string";
  const res = await fetch(session.url + "/server/backups/restore", {
    method: "POST", cache: "no-store",
    headers: { apikey: session.key, "Accept-Language": getLang(), "Content-Type": saved ? "application/json" : "application/octet-stream", ...(key ? { "X-Backup-Key": key } : {}) },
    body: saved ? JSON.stringify({ name: source }) : source,
  });
  const data = await res.json().catch(() => null);
  if (res.status === 413 && !data) throw new ApiError(tr("O proxy (nginx) recusou o tamanho do arquivo: aumente o client_max_body_size.", "The proxy (nginx) refused the file size: raise client_max_body_size."), 413);
  if (!res.ok) throw new ApiError((data && data.error) || tr(`erro ${res.status}`, `error ${res.status}`), res.status);
  return data;
}

async function downloadBackup(name: string) {
  const url = await blobURL("/server/backups/" + encodeURIComponent(name));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

const qs = (o: Record<string, string | number | undefined>) =>
  Object.entries(o).filter(([, v]) => v !== undefined && v !== "").map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`).join("&");

export const api = {
  contactEmail: () => request<ContactStatus>("GET", "/server/email"),
  saveContactEmail: (email: string) => request<ContactStatus>("PUT", "/server/email", { email }),
  list: () => request<Instance[]>("GET", "/instances"),
  clearDiagnostics: (id: string) => request<{ history: number; logs: number }>("DELETE", `/instances/${id}/diagnostics`),
  get: (id: string) => request<Instance>("GET", `/instances/${id}`),
  create: (body: Record<string, unknown>) => request<{ instance: Instance; token: string }>("POST", "/instances", body),
  remove: (id: string) => request("DELETE", `/instances/${id}`),
  rename: (id: string, name: string) => request<Instance>("PUT", `/instances/${id}/name`, { name }),
  settings: (id: string, body: Record<string, unknown>) => request<Instance>("PUT", `/instances/${id}/settings`, body),
  proxy: (id: string, body: Partial<Proxy>) => request<Instance>("PUT", `/instances/${id}/proxy`, body),
  token: (id: string) => request<{ token: string }>("GET", `/instances/${id}/token`).then((r) => r.token),
  rotateToken: (id: string) => request<{ token: string }>("POST", `/instances/${id}/token`).then((r) => r.token),
  connect: (id: string, phone?: string) =>
    request<{ instance: Instance; pairingCode?: string }>("POST", `/instances/${id}/connect`, phone ? { phone } : {}),
  qr: (id: string) => request<{ code: string; count: number; maxCount: number }>("GET", `/instances/${id}/qr`),
  disconnect: (id: string) => request("POST", `/instances/${id}/disconnect`),
  logout: (id: string) => request("POST", `/instances/${id}/logout`),
  reconnect: (id: string) => request<Instance>("POST", `/instances/${id}/reconnect`),
  webhookTest: (id: string) => request<WebhookResult>("POST", `/instances/${id}/webhook/test`),
  diagnostics: (id: string) => request<Diagnostics>("GET", `/instances/${id}/diagnostics`),
  health: (id: string) => request<NumberHealth>("GET", `/instances/${id}/health`),
  history: (id: string, limit = 50) => request<HistoryEvent[]>("GET", `/instances/${id}/history?limit=${limit}`),
  logs: (f: { instance?: string; level?: string; q?: string; since?: string; limit?: number }) => request<LogEntry[]>("GET", "/logs?" + qs(f)),
  serverStatus: () => request<ServerStatus>("GET", "/server/status"),
  backups: (withS3 = false) => request<BackupStatus>("GET", "/server/backups" + (withS3 ? "?s3=1" : "")),
  createBackup: (move: boolean) => request<BackupItem>("POST", "/server/backups", { move }),
  saveBackupSettings: (body: BackupSettings & { s3SecretKey: string }) => request<BackupStatus>("PUT", "/server/backups/settings", body),
  deleteBackup: (name: string) => request("DELETE", `/server/backups/${encodeURIComponent(name)}`),
  downloadBackup,
  stageRestore,
  cancelRestore: () => request("DELETE", "/server/backups/restore"),
  confirmRestore: () => request("POST", "/server/backups/restore/confirm"),
  resumeConnections: () => request("POST", "/server/connections/resume"),
  alerts: () => request<AlertStatus>("GET", "/server/alerts"),
  saveAlerts: (body: AlertBody) => request<AlertStatus>("PUT", "/server/alerts", body),
  testAlert: (body: AlertBody & { channel: AlertChannel }) => request("POST", "/server/alerts/test", body),
  telegramChats: (telegramToken: string) => request<TelegramChat[]>("POST", "/server/alerts/telegram/chats", { telegramToken }),
  outbox: () => request<PendingDest[]>("GET", "/outbox"),
};

export function numberOf(i: Pick<Instance, "jid">) {
  return i.jid ? i.jid.split("@")[0].split(":")[0] : "";
}

export function isOnline(i: Instance) {
  return i.connected && i.loggedIn;
}

export const STATUS = (): Record<string, { label: string; tone: "success" | "warning" | "danger" | "muted" }> => ({
  connected: { label: tr("Conectado", "Connected"), tone: "success" },
  qr: { label: tr("Aguardando QR", "Waiting for QR"), tone: "warning" },
  connecting: { label: tr("Conectando", "Connecting"), tone: "warning" },
  reconnecting: { label: tr("Reconectando", "Reconnecting"), tone: "warning" },
  created: { label: tr("Nova", "New"), tone: "muted" },
  disconnected: { label: tr("Desconectado", "Disconnected"), tone: "muted" },
  logged_out: { label: tr("Saiu do aparelho", "Logged out"), tone: "danger" },
  qr_expired: { label: tr("QR expirado", "QR expired"), tone: "danger" },
  banned: { label: tr("Bloqueio temporário", "Temporary ban"), tone: "danger" },
  replaced: { label: tr("Aberta em outro lugar", "Opened elsewhere"), tone: "danger" },
});

export function statusOf(i: Instance) {
  const s = STATUS();
  if (isOnline(i)) return s.connected;
  if (i.status === "connected") return s.disconnected;
  return s[i.status] || { label: i.status, tone: "muted" as const };
}

// Eventos que a conexão pode mandar: código, nome e o que ele avisa.
export const EVENTS = (): [string, string, string][] => [
  ["MESSAGE", tr("Mensagens recebidas", "Received messages"), tr("Toda mensagem que chega (texto, foto, áudio...) e as que você manda pelo celular ou pelo WhatsApp Web. Também avisa edição, apagada e reação.", "Every incoming message (text, photo, audio...) and the ones you send from the phone or the web app. Also reports edits, deletes and reactions.")],
  ["SEND_MESSAGE", tr("Enviadas pela API", "Sent by the API"), tr("Cópia de cada mensagem enviada por esta API, com o código dela.", "A copy of every message sent through this API, with its ID.")],
  ["READ_RECEIPT", tr("Recibos", "Receipts"), tr("Os tiques: entregue (✓✓) e lida (✓✓ azul).", "The ticks: delivered (✓✓) and read (blue ✓✓).")],
  ["CONNECTION", tr("Conexão", "Connection"), tr("Conectou, caiu, reconectando, saiu pelo celular ou foi bloqueada pelo WhatsApp.", "Connected, dropped, reconnecting, logged out from the phone or banned by the server.")],
  ["QRCODE", "QR code", tr("Cada QR novo para ler no celular, QR expirado e pareamento feito.", "Each new QR to scan on the phone, QR expired and pairing done.")],
  ["PICTURE", tr("Foto de perfil", "Profile picture"), tr("Um contato ou grupo trocou ou tirou a foto.", "A contact or group changed or removed its picture.")],
  ["CONTACT", tr("Contatos", "Contacts"), tr("Contato salvo ou alterado na agenda do celular, e o nome que a pessoa usa no WhatsApp.", "A contact saved or changed in the phone's address book, and the name the person uses on their profile.")],
  ["PRESENCE", "Online/offline", tr("Um contato ficou online ou offline (\"visto por último\").", "A contact went online or offline (\"last seen\").")],
  ["CHAT_PRESENCE", tr("Digitando", "Typing"), tr("Um contato está digitando ou gravando áudio na conversa, e conversa arquivada.", "A contact is typing or recording audio in the chat, and archived chats.")],
  ["CALL", tr("Chamadas", "Calls"), tr("Ligação recebida, atendida ou encerrada (voz e vídeo).", "Call received, answered or ended (voice and video).")],
  ["GROUP", tr("Grupos", "Groups"), tr("Mudanças nos grupos: nome, descrição, entrou ou saiu gente, novo admin, e quando a conta entra num grupo.", "Group changes: name, description, people joining or leaving, new admin, and when the account joins a group.")],
  ["LABEL", tr("Etiquetas", "Labels"), tr("Etiquetas do WhatsApp Business criadas, editadas ou postas numa conversa.", "Business labels created, edited or applied to a chat.")],
  ["NEWSLETTER", tr("Canais", "Channels"), tr("A conta entrou ou saiu de um canal do WhatsApp.", "The account joined or left a channel.")],
  ["BUTTON_CLICK", tr("Clique em botão", "Button click"), tr("O cliente tocou num botão ou escolheu um item de lista que você mandou.", "The customer tapped a button or picked a list item you sent.")],
  ["STORY", tr("Seus stories", "Your stories"), tr("Um story que você postou ou apagou pelo celular. Os dos contatos não entram aqui.", "A story you posted or deleted from the phone. Your contacts' stories are not included.")],
  ["VIEW_ONCE", tr("Visualização única", "View once"), tr("Aviso de que chegou uma mensagem de visualização única. O conteúdo não vem: só abre no celular.", "Notice that a view-once message arrived. The content is not included: it only opens on the phone.")],
];
