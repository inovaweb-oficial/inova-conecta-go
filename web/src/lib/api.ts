// Cliente da API. A chave global fica só na aba (sessionStorage) e vai no
// cabeçalho "apikey" de cada chamada.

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

export const auth = {
  get: () => session,
  set(s: Session) {
    session = s;
    sessionStorage.setItem(STORE, JSON.stringify(s));
  },
  clear() {
    session = null;
    sessionStorage.removeItem(STORE);
  },
};

/** request chama a API com a chave global (ou a chave informada). */
export async function request<T = unknown>(method: string, path: string, body?: unknown, key?: string): Promise<T> {
  if (!session) throw new ApiError("sem sessão", 401);
  const headers: Record<string, string> = { apikey: key ?? session.key };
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
  if (!res.ok) throw new ApiError((data && data.error) || `erro ${res.status}`, res.status);
  return data as T;
}

/** raw faz a chamada e devolve tudo (para o testador da API). */
export async function raw(method: string, path: string, key: string, body?: string) {
  if (!session) throw new ApiError("sem sessão", 401);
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
  if (!session) throw new ApiError("sem sessão", 401);
  const res = await fetch(session.url + path, {
    cache: "no-store", headers: { apikey: session.key } });
  if (!res.ok) throw new ApiError(`erro ${res.status}`, res.status);
  return URL.createObjectURL(await res.blob());
}

export async function login(url: string, key: string) {
  const clean = url.trim().replace(/\/+$/, "");
  const res = await fetch(clean + "/instances", { headers: { apikey: key } });
  if (res.status === 401) throw new ApiError("Chave inválida. Use a GLOBAL_API_KEY do servidor.", 401);
  if (!res.ok) throw new ApiError(`A API respondeu ${res.status}.`, res.status);
  auth.set({ url: clean, key });
}

export async function health(): Promise<{ status: string; version: string; panel?: string }> {
  const res = await fetch((session?.url || "") + "/health", { cache: "no-store" });
  return res.json();
}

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

const qs = (o: Record<string, string | number | undefined>) =>
  Object.entries(o).filter(([, v]) => v !== undefined && v !== "").map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`).join("&");

export const api = {
  list: () => request<Instance[]>("GET", "/instances"),
  clearDiagnostics: (id: string) => request<{ history: number; logs: number }>("DELETE", `/instances/${id}/diagnostics`),
  get: (id: string) => request<Instance>("GET", `/instances/${id}`),
  create: (body: Record<string, unknown>) => request<{ instance: Instance; token: string }>("POST", "/instances", body),
  remove: (id: string) => request("DELETE", `/instances/${id}`),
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
  history: (id: string, limit = 50) => request<HistoryEvent[]>("GET", `/instances/${id}/history?limit=${limit}`),
  logs: (f: { instance?: string; level?: string; q?: string; since?: string; limit?: number }) => request<LogEntry[]>("GET", "/logs?" + qs(f)),
  serverStatus: () => request<ServerStatus>("GET", "/server/status"),
  outbox: () => request<PendingDest[]>("GET", "/outbox"),
};

export function numberOf(i: Pick<Instance, "jid">) {
  return i.jid ? i.jid.split("@")[0].split(":")[0] : "";
}

export function isOnline(i: Instance) {
  return i.connected && i.loggedIn;
}

export const STATUS: Record<string, { label: string; tone: "success" | "warning" | "danger" | "muted" }> = {
  connected: { label: "Conectado", tone: "success" },
  qr: { label: "Aguardando QR", tone: "warning" },
  connecting: { label: "Conectando", tone: "warning" },
  reconnecting: { label: "Reconectando", tone: "warning" },
  created: { label: "Nova", tone: "muted" },
  disconnected: { label: "Desconectado", tone: "muted" },
  logged_out: { label: "Saiu do aparelho", tone: "danger" },
  qr_expired: { label: "QR expirado", tone: "danger" },
  banned: { label: "Bloqueio temporário", tone: "danger" },
  replaced: { label: "Aberta em outro lugar", tone: "danger" },
};

export function statusOf(i: Instance) {
  if (isOnline(i)) return STATUS.connected;
  if (i.status === "connected") return STATUS.disconnected;
  return STATUS[i.status] || { label: i.status, tone: "muted" as const };
}

// Eventos que a conexão pode mandar: código, nome e o que ele avisa.
export const EVENTS: [string, string, string][] = [
  ["MESSAGE", "Mensagens recebidas", "Toda mensagem que chega (texto, foto, áudio...) e as que você manda pelo celular ou pelo WhatsApp Web. Também avisa edição, apagada e reação."],
  ["SEND_MESSAGE", "Enviadas pela API", "Cópia de cada mensagem enviada por esta API, com o código dela."],
  ["READ_RECEIPT", "Recibos", "Os tiques: entregue (✓✓) e lida (✓✓ azul), e áudio ouvido."],
  ["CONNECTION", "Conexão", "Conectou, caiu, reconectando, saiu pelo celular ou foi bloqueada pelo WhatsApp."],
  ["QRCODE", "QR code", "Cada QR novo para ler no celular, QR expirado e pareamento feito."],
  ["PICTURE", "Foto de perfil", "Um contato ou grupo trocou ou tirou a foto."],
  ["CONTACT", "Contatos", "Contato salvo ou alterado na agenda do celular, e o nome que a pessoa usa no WhatsApp."],
  ["PRESENCE", "Online/offline", "Um contato ficou online ou offline (\"visto por último\")."],
  ["CHAT_PRESENCE", "Digitando", "Um contato está digitando ou gravando áudio na conversa, e conversa arquivada."],
  ["CALL", "Chamadas", "Ligação recebida, atendida ou encerrada (voz e vídeo)."],
  ["GROUP", "Grupos", "Mudanças nos grupos: nome, descrição, entrou ou saiu gente, novo admin, e quando a conta entra num grupo."],
  ["LABEL", "Etiquetas", "Etiquetas do WhatsApp Business criadas, editadas ou postas numa conversa."],
  ["NEWSLETTER", "Canais", "A conta entrou ou saiu de um canal do WhatsApp."],
  ["BUTTON_CLICK", "Clique em botão", "O cliente tocou num botão ou escolheu um item de lista que você mandou."],
];
