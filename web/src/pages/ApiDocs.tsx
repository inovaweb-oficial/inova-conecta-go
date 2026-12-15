import { useEffect, useMemo, useRef, useState } from "react";
import { Check, Copy, Download, FileCode2, KeyRound, LibraryBig, Search, ShieldCheck, Webhook } from "lucide-react";
import { auth, EVENTS } from "@/lib/api";
import { AUTH_LABEL, loadEndpoints, METHOD_CLASS, type Endpoint } from "@/lib/openapi";
import { cn } from "@/lib/utils";
import { Badge, Button, Input, Tabs } from "@/components/ui";
import { BlurFade } from "@/components/magicui/blur-fade";

type Lang = "curl" | "js" | "py";
const anchor = (e: Endpoint) => (e.method + e.path).toLowerCase().replace(/[^a-z0-9]+/g, "-");

// Nome dos eventos que cada assinatura libera (igual a eventCategory em internal/session/publish.go).
const EVENT_NAMES: Record<string, string[]> = {
  MESSAGE: ["Message"],
  SEND_MESSAGE: ["SendMessage"],
  READ_RECEIPT: ["Receipt"],
  CONNECTION: ["Connected", "PairSuccess", "Disconnected", "LoggedOut", "ConnectFailure", "TemporaryBan", "OfflineSyncCompleted", "KeepAliveTimeout", "KeepAliveRestored"],
  QRCODE: ["QRCode", "QRTimeout", "QRSuccess"],
  PICTURE: ["Picture"],
  CONTACT: ["Contact", "PushName"],
  PRESENCE: ["Presence"],
  CHAT_PRESENCE: ["ChatPresence", "Archive"],
  CALL: ["CallOffer", "CallOfferNotice", "CallAccept", "CallTerminate", "CallRelayLatency"],
  GROUP: ["GroupInfo", "JoinedGroup"],
  LABEL: ["LabelEdit", "LabelAssociationChat", "LabelAssociationMessage"],
  NEWSLETTER: ["NewsletterJoin", "NewsletterLeave"],
  BUTTON_CLICK: ["ButtonClick"],
};

// O que vem em "data" em cada evento (resumo; detalhes em docs/eventos.md).
const EVENT_DATA: Record<string, string> = {
  Message: "{ Info: { ID, Chat, Sender, SenderAlt, IsFromMe, IsGroup, PushName, Timestamp, Type, MediaType, Edit }, Message: { conversation | imageMessage | audioMessage | ... }, identity, groupData? (grupo), quoted? }",
  SendMessage: "Mesmo formato do Message, para a mensagem enviada por esta API (Info.ID = id da mensagem enviada).",
  Receipt: "{ Chat, Sender, IsFromMe, IsGroup, MessageIDs[], Timestamp, Type, identity }; o envelope traz state: Delivered | Read | ReadSelf | Played",
  Connected: "{ status: \"open\", jid, pushName }",
  PairSuccess: "{ ID, LID, BusinessName, Platform }",
  Disconnected: "{ } (ou { reason: \"api\" } quando parada pela API). A conexão volta sozinha.",
  LoggedOut: "{ OnConnect, Reason } (Reason \"api\" quando a saída foi pedida pela API). Precisa ler o QR de novo.",
  ConnectFailure: "{ Reason, Message }",
  TemporaryBan: "{ Code, Expire }: o WhatsApp bloqueou a conta por um tempo.",
  OfflineSyncCompleted: "{ Count }: terminou de receber o que chegou com a conexão fora.",
  KeepAliveTimeout: "{ ErrorCount, LastSuccess }: o servidor parou de responder (a conexão se refaz sozinha).",
  KeepAliveRestored: "{ }",
  QRCode: "{ qrcode: \"data:image/png;base64,...\", code, count, maxCount }",
  QRTimeout: "{ count, reason }: acabaram os QRs sem leitura.",
  QRSuccess: "{ }: o QR foi lido.",
  Picture: "{ JID, Author, Timestamp, Remove, PictureID, identity }",
  Contact: "{ JID, Timestamp, Action: { fullName, firstName, ... }, FromFullSync }",
  PushName: "{ JID, JIDAlt, OldPushName, NewPushName, Message }",
  Presence: "{ From, Unavailable, LastSeen }",
  ChatPresence: "{ Chat, Sender, IsFromMe, IsGroup, State: composing | paused, Media: \"\" | audio }",
  Archive: "{ JID, Timestamp, Action: { archived } }",
  CallOffer: "{ From, Timestamp, CallCreator, CallCreatorAlt, CallID, GroupJID, identity: { from, creator } }",
  CallOfferNotice: "Igual ao CallOffer (aviso de ligação, ex.: de grupo).",
  CallAccept: "Igual ao CallOffer: atendida em algum aparelho da conta.",
  CallTerminate: "Igual ao CallOffer + Reason: desligada, recusada ou perdida.",
  CallRelayLatency: "Igual ao CallOffer + dados técnicos da chamada.",
  GroupInfo: "{ JID, Notify, Sender, SenderPN, Timestamp, Name?, Topic?, Join[], Leave[], Promote[], Demote[], identity }",
  JoinedGroup: "{ Reason, Type, Sender, SenderPN, Notify, GroupInfo (nome, participantes...) }",
  LabelEdit: "{ Timestamp, LabelID, Action: { name, color, deleted } }",
  LabelAssociationChat: "{ JID, Timestamp, LabelID, Action: { labeled } }",
  LabelAssociationMessage: "{ JID, Timestamp, LabelID, MessageID, Action: { labeled } }",
  NewsletterJoin: "{ ID, State, ThreadMeta: { name, description, ... } }",
  NewsletterLeave: "{ ID, Role }",
  ButtonClick: "{ buttonId, buttonText, type: buttons_response | list_response | template_button_reply | native_flow_response, paramsJSON, phone, jid, pushName, messageId, chat, fromMe, identity }",
};

// Eventos que vão sempre pelo webhook, sem assinatura (importação de conversas e configuração).
const IMPORT_EVENTS: [string, string][] = [
  ["InstanceUpdated", "A configuração da conexão mudou (painel, API ou MCP): source (inova | evolution), changed[] com os campos que mudaram, settings e proxy já atualizados. Troca de chave: assinado com a chave antiga e a nova em data.token."],
  ["HistoryImport", "Início (status started, período e grupos), fim (done, mensagens e pacotes) ou cancelada (cancelled)."],
  ["HistoryMessages", "Lote de até 50 mensagens antigas do período, cada uma no mesmo formato do evento Message."],
  ["HistoryContacts", "No fim: número, LID e nome da agenda de cada conversa importada (de novo 2 min depois)."],
];

const EVENTS_ANCHOR = "eventos";
const ENVELOPE = `{
  "event": "Message",
  "instanceId": "9ce35207-...",
  "instanceName": "comercial",
  "tenant": "Minha Empresa",
  "instanceToken": "chave-da-conexao",
  "data": { ... }
}`;

export default function ApiDocs() {
  const [endpoints, setEndpoints] = useState<Endpoint[]>([]);
  const [filter, setFilter] = useState("");
  const [lang, setLang] = useState<Lang>("curl");
  const [current, setCurrent] = useState("");
  const scroller = useRef<HTMLDivElement>(null);

  useEffect(() => { loadEndpoints().then(setEndpoints).catch(() => undefined); }, []);

  const groups = useMemo(() => {
    const t = filter.trim().toLowerCase();
    const map = new Map<string, Endpoint[]>();
    for (const e of endpoints) {
      if (t && !`${e.method} ${e.path} ${e.tag} ${e.summary} ${e.description || ""}`.toLowerCase().includes(t)) continue;
      map.set(e.tag, [...(map.get(e.tag) || []), e]);
    }
    return [...map.entries()];
  }, [endpoints, filter]);

  // Marca no índice a rota que está na tela.
  useEffect(() => {
    const root = scroller.current;
    if (!root) return;
    const obs = new IntersectionObserver((entries) => {
      const v = entries.filter((x) => x.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0];
      if (v) setCurrent(v.target.id);
    }, { root, rootMargin: "0px 0px -70% 0px" });
    root.querySelectorAll("section[data-route]").forEach((s) => obs.observe(s));
    return () => obs.disconnect();
  }, [groups]);

  const goTo = (id: string) => scroller.current?.querySelector(`#${id}`)?.scrollIntoView({ behavior: "smooth", block: "start" });

  return (
    <div className="mx-auto flex h-full max-w-[1500px]">
      {/* índice */}
      <aside className="hidden w-72 flex-none flex-col border-r border-border xl:flex">
        <div className="border-b border-border p-4">
          <div className="relative">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input className="h-9 pl-9" placeholder="Filtrar referência" value={filter} onChange={(e) => setFilter(e.target.value)} />
          </div>
        </div>
        <nav className="flex-1 overflow-y-auto p-3 text-sm">
          {showEvents(filter) && (
            <div className="mb-4">
              <p className="px-2 pb-1 text-xs font-extrabold text-foreground">Eventos</p>
              <button onClick={() => goTo(EVENTS_ANCHOR)}
                className={cn("flex w-full items-center gap-2 rounded-lg border-l-2 px-2 py-1 text-left transition",
                  current === EVENTS_ANCHOR ? "border-primary bg-primary/5 text-primary" : "border-transparent text-muted-foreground hover:text-foreground")}>
                <span className="truncate">Webhook e RabbitMQ</span>
              </button>
            </div>
          )}
          {groups.map(([tag, list]) => (
            <div key={tag} className="mb-4">
              <p className="px-2 pb-1 text-xs font-extrabold text-foreground">{tag}</p>
              {list.map((e) => (
                <button key={anchor(e)} onClick={() => goTo(anchor(e))}
                  className={cn("flex w-full items-center gap-2 rounded-lg border-l-2 px-2 py-1 text-left transition",
                    current === anchor(e) ? "border-primary bg-primary/5 text-primary" : "border-transparent text-muted-foreground hover:text-foreground")}>
                  <span className="truncate">{e.summary}</span>
                </button>
              ))}
            </div>
          ))}
        </nav>
      </aside>

      {/* conteúdo */}
      <div ref={scroller} className="min-w-0 flex-1 overflow-y-auto">
        <div className="space-y-10 px-4 py-8 md:px-10">
          <BlurFade inView>
            <p className="flex items-center gap-2 text-sm font-bold text-primary"><LibraryBig className="size-4" />Referência da API · versão 1.0.0 · GPL-3.0</p>
            <h1 className="mt-1 text-3xl font-extrabold tracking-tight">Inova Conecta Go</h1>
            <p className="mt-2 max-w-2xl text-muted-foreground">
              Cada rota com quem pode chamar, o que faz e exemplos prontos em cURL, JavaScript e Python, e cada evento que a conexão
              manda (webhook e RabbitMQ). A instalação e os limites estão no guia <code className="rounded bg-muted px-1">docs/api.md</code>.
            </p>
            <div className="mt-6 grid gap-3 md:grid-cols-3">
              <Intro icon={<KeyRound className="size-5" />} title="Autenticação">
                Cabeçalho <code>apikey</code>: a <b>chave global</b> abre tudo; a <b>chave da conexão</b> abre só ela.
              </Intro>
              <Intro icon={<ShieldCheck className="size-5" />} title="Formato">
                API própria: JSON direto e <code>{"{error}"}</code>. Rotas no formato Evolution: <code>{"{message, data}"}</code>.
              </Intro>
              <Intro icon={<Webhook className="size-5" />} title="OpenAPI">
                <a href="/painel/openapi.json" download="inova-conecta-go-openapi.json" className="inline-flex items-center gap-1 font-semibold text-primary hover:underline">
                  <Download className="size-3.5" />Baixar openapi.json
                </a> para Swagger, Postman ou Insomnia.
              </Intro>
            </div>
            <div className="mt-4 xl:hidden">
              <Input placeholder="Filtrar referência" value={filter} onChange={(e) => setFilter(e.target.value)} />
            </div>
          </BlurFade>

          <div className="sticky top-0 z-10 -mx-4 flex items-center justify-end gap-3 border-b border-border bg-background/85 px-4 py-2 backdrop-blur md:-mx-10 md:px-10">
            <span className="text-xs font-semibold text-muted-foreground">Exemplos em</span>
            <Tabs value={lang} onChange={setLang} items={[{ value: "curl", label: "cURL" }, { value: "js", label: "JavaScript" }, { value: "py", label: "Python" }]} />
          </div>

          {showEvents(filter) && <EventsSection filter={filter} />}

          {groups.map(([tag, list]) => (
            <div key={tag} className="space-y-6">
              <h2 className="text-2xl font-extrabold">{tag}</h2>
              {list.map((e) => <Route key={anchor(e)} e={e} lang={lang} />)}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

const eventText = (code: string, label: string, desc: string) =>
  `${code} ${label} ${desc} ${(EVENT_NAMES[code] || []).map((n) => `${n} ${EVENT_DATA[n] || ""}`).join(" ")} eventos webhook rabbitmq`.toLowerCase();

function showEvents(filter: string) {
  const t = filter.trim().toLowerCase();
  if (!t) return true;
  return EVENTS.some(([c, l, d]) => eventText(c, l, d).includes(t)) ||
    IMPORT_EVENTS.some(([n, d]) => `${n} ${d} importação`.toLowerCase().includes(t));
}

function EventsSection({ filter }: { filter: string }) {
  const t = filter.trim().toLowerCase();
  const list = EVENTS.filter(([c, l, d]) => !t || eventText(c, l, d).includes(t));
  return (
    <section id={EVENTS_ANCHOR} data-route className="scroll-mt-16 space-y-5">
      <h2 className="text-2xl font-extrabold">Eventos (webhook e RabbitMQ)</h2>
      <div className="grid gap-5 xl:grid-cols-[1fr_minmax(0,1.1fr)]">
        <div className="space-y-2 text-sm text-muted-foreground [&_code]:rounded [&_code]:bg-muted [&_code]:px-1">
          <p>
            Cada conexão escolhe o que receber (aba <b>Eventos</b> da conexão, <code>events</code> em <code>PUT /instances/{"{id}"}</code>
            ou <code>subscribe</code> em <code>POST /instance/connect</code>). Sem nada escolhido vão os do padrão:
            <code>MESSAGE</code>, <code>READ_RECEIPT</code>, <code>CONNECTION</code>, <code>QRCODE</code> e <code>PICTURE</code>. <code>ALL</code> marca todos.
          </p>
          <p>
            <code>identity</code>: número e LID de cada pessoa do evento (<code>{"{ chat, sender: { lid, phone } }"}</code>), já
            resolvidos; campo vazio quando o WhatsApp não informou. Use o número para achar o contato e o LID para ligar os dois.
          </p>
          <p>
            O webhook recebe um <b>POST em JSON</b> por evento; no RabbitMQ cada evento vai para a fila da conexão. Evento que não chega
            (destino fora do ar) fica guardado e é reenviado na ordem.
          </p>
        </div>
        <CodeBlock title="Envelope de todo evento" code={ENVELOPE} />
      </div>
      <div className="overflow-hidden rounded-2xl border border-border">
        <table className="w-full text-sm">
          <thead className="bg-muted/50 text-left text-xs uppercase text-muted-foreground">
            <tr><th className="w-48 px-4 py-2">Assinatura</th><th className="px-4 py-2">O que avisa e o que chega em data</th></tr>
          </thead>
          <tbody>
            {list.map(([code, label, desc]) => (
              <tr key={code} className="border-t border-border align-top">
                <td className="px-4 py-2.5"><p className="font-semibold">{label}</p><code className="text-xs text-muted-foreground">{code}</code></td>
                <td className="px-4 py-2.5">
                  <p className="text-muted-foreground">{desc}</p>
                  <dl className="mt-2 space-y-1.5">
                    {(EVENT_NAMES[code] || []).map((n) => (
                      <div key={n} className="grid gap-1 sm:grid-cols-[11rem_1fr]">
                        <dt><Badge tone="muted">{n}</Badge></dt>
                        <dd className="break-words font-mono text-xs text-muted-foreground">{EVENT_DATA[n] || "{ }"}</dd>
                      </div>
                    ))}
                  </dl>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="rounded-2xl border border-border bg-card p-4 text-sm">
        <p className="mb-2 font-bold">Sempre pelo webhook, sem assinatura (configuração alterada e importação de conversas)</p>
        <ul className="space-y-1 text-muted-foreground">
          {IMPORT_EVENTS.map(([n, d]) => <li key={n}><code className="rounded bg-muted px-1 text-foreground">{n}</code> {d}</li>)}
        </ul>
      </div>
    </section>
  );
}

function Intro({ icon, title, children }: { icon: React.ReactNode; title: string; children: React.ReactNode }) {
  return (
    <div className="rounded-2xl border border-border bg-card p-4 text-sm">
      <p className="mb-1 flex items-center gap-2 font-bold"><span className="text-primary">{icon}</span>{title}</p>
      <p className="text-muted-foreground [&_code]:rounded [&_code]:bg-muted [&_code]:px-1">{children}</p>
    </div>
  );
}

function Route({ e, lang }: { e: Endpoint; lang: Lang }) {
  const ok = e.responses.find((r) => /^2/.test(r.code) || r.code === "501");
  return (
    <section id={anchor(e)} data-route className="scroll-mt-16 grid gap-5 border-t border-border pt-6 xl:grid-cols-[1fr_minmax(0,1.1fr)]">
      <div className="space-y-3">
        <h3 className="text-lg font-bold">{e.summary}</h3>
        <p className="flex flex-wrap items-center gap-2">
          <span className={cn("rounded-md px-2 py-0.5 text-[11px] font-extrabold ring-1", METHOD_CLASS[e.method])}>{e.method}</span>
          <code className="font-mono text-sm font-semibold">{e.path}</code>
        </p>
        <p className="flex items-center gap-2 text-sm">
          <span className="text-muted-foreground">Chave:</span>
          <Badge tone={e.auth === "global" ? "primary" : e.auth === "nenhuma" ? "muted" : "success"}>{AUTH_LABEL[e.auth]}</Badge>
        </p>
        {e.description && <p className="text-sm leading-relaxed text-muted-foreground">{e.description}</p>}
        {e.path.includes("{id}") && (
          <div className="rounded-xl border border-border text-sm">
            <p className="border-b border-border px-3 py-1.5 text-xs font-bold uppercase tracking-wide text-muted-foreground">Parâmetro</p>
            <p className="px-3 py-2"><code className="font-mono font-semibold">id</code> <span className="text-muted-foreground">— ID da conexão (veja GET /instances)</span></p>
          </div>
        )}
        {e.body !== undefined && <Fields body={e.body} />}
      </div>
      <div className="min-w-0 space-y-3">
        <CodeBlock title={lang === "curl" ? "cURL" : lang === "js" ? "JavaScript (fetch)" : "Python (requests)"} code={sample(e, lang)} />
        {ok && ok.example !== undefined && <CodeBlock title={`Resposta ${ok.code}`} code={JSON.stringify(ok.example, null, 2)} muted />}
      </div>
    </section>
  );
}

// Campos do corpo, a partir do exemplo.
function Fields({ body }: { body: unknown }) {
  if (!body || typeof body !== "object" || Array.isArray(body)) return null;
  const type = (v: unknown) => Array.isArray(v) ? "lista" : v === null ? "nulo" : typeof v === "object" ? "objeto" : typeof v === "boolean" ? "sim/não" : typeof v === "number" ? "número" : "texto";
  return (
    <div className="overflow-hidden rounded-xl border border-border text-sm">
      <p className="border-b border-border px-3 py-1.5 text-xs font-bold uppercase tracking-wide text-muted-foreground">Corpo</p>
      {Object.entries(body as Record<string, unknown>).map(([k, v]) => (
        <div key={k} className="flex items-center justify-between gap-3 border-b border-border px-3 py-1.5 last:border-b-0">
          <code className="font-mono font-semibold">{k}</code>
          <span className="text-xs text-muted-foreground">{type(v)}</span>
        </div>
      ))}
    </div>
  );
}

function CodeBlock({ title, code, muted }: { title: string; code: string; muted?: boolean }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className={cn("overflow-hidden rounded-2xl border", muted ? "border-border bg-muted/50" : "border-[#2a2440] bg-[#120f1f] text-[#e9e6ff]")}>
      <div className={cn("flex items-center justify-between px-4 py-2 text-xs font-bold", muted ? "border-b border-border text-muted-foreground" : "border-b border-white/10 text-[#b9b2e6]")}>
        <span className="flex items-center gap-1.5"><FileCode2 className="size-3.5" />{title}</span>
        <Button size="sm" variant="ghost" className={cn("h-7 px-2", !muted && "text-[#b9b2e6] hover:bg-white/10 hover:text-white")}
          onClick={async () => { await navigator.clipboard.writeText(code).catch(() => undefined); setCopied(true); setTimeout(() => setCopied(false), 1200); }}>
          {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        </Button>
      </div>
      <pre className="max-h-96 overflow-auto p-4 font-mono text-xs leading-relaxed">{code}</pre>
    </div>
  );
}

function sample(e: Endpoint, lang: Lang): string {
  const base = auth.get()?.url || "https://api.seudominio.com";
  const path = e.path.replace("{id}", "<ID_DA_CONEXAO>");
  const key = e.auth === "global" ? "SUA_CHAVE_GLOBAL" : e.auth === "nenhuma" ? "" : "CHAVE_DA_CONEXAO";
  const body = e.body !== undefined ? JSON.stringify(e.body, null, 2) : "";
  if (lang === "curl") {
    let c = `curl -X ${e.method} "${base}${path}"`;
    if (key) c += ` \\\n  -H "apikey: ${key}"`;
    if (body) c += ` \\\n  -H "Content-Type: application/json" \\\n  -d '${body}'`;
    return c;
  }
  if (lang === "js") {
    const headers = [key && `"apikey": "${key}"`, body && `"Content-Type": "application/json"`].filter(Boolean).join(", ");
    return `const res = await fetch("${base}${path}", {\n  method: "${e.method}",\n  headers: { ${headers} },${body ? `\n  body: JSON.stringify(${body.replace(/\n/g, "\n  ")}),` : ""}\n});\nconsole.log(res.status, await res.json());`;
  }
  const headers = [key && `"apikey": "${key}"`].filter(Boolean).join(", ");
  const py = body.replace(/\btrue\b/g, "True").replace(/\bfalse\b/g, "False").replace(/\bnull\b/g, "None");
  return `import requests\n\nres = requests.request(\n    "${e.method}",\n    "${base}${path}",\n    headers={${headers}},${body ? `\n    json=${py.replace(/\n/g, "\n    ")},` : ""}\n)\nprint(res.status_code, res.json())`;
}
