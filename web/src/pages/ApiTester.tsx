// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useMemo, useRef, useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import { Clock3, Command, Copy, CornerDownLeft, FileJson, History, KeyRound, Loader2, Search, Send, Sparkles, Wand2 } from "lucide-react";
import { api, auth, raw, type Instance } from "@/lib/api";
import { AUTH_LABEL, loadEndpoints, METHOD_CLASS, type Endpoint } from "@/lib/openapi";
import { cn } from "@/lib/utils";
import { fmtTime, tr } from "@/lib/i18n";
import { Badge, Button, Select, useToast } from "@/components/ui";

type Result = { status: number; ok: boolean; ms: number; text: string; contentType: string };
type Call = { at: Date; method: string; path: string; status: number; ms: number; ep: Endpoint; body: string; keyFrom: string; pathId: string };

const SUGGESTED = ["/instances", "/send/text", "/send/button", "/instance/status", "/user/check"];

export default function ApiTester() {
  const [endpoints, setEndpoints] = useState<Endpoint[]>([]);
  const [instances, setInstances] = useState<Instance[]>([]);
  const [sel, setSel] = useState<Endpoint | null>(null);
  const [keyFrom, setKeyFrom] = useState("global");
  const [pathId, setPathId] = useState("");
  const [body, setBody] = useState("");
  const [result, setResult] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [palette, setPalette] = useState(false);
  const [history, setHistory] = useState<Call[]>([]);
  const toast = useToast();

  useEffect(() => {
    loadEndpoints().then(setEndpoints).catch(() => toast(tr("Não foi possível ler a referência da API.", "Could not read the API reference."), "error"));
    api.list().then((l) => { setInstances(l); if (l[0]) setPathId(l[0].id); }).catch(() => undefined);
  }, [toast]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") { e.preventDefault(); setPalette(true); }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const choose = (e: Endpoint) => {
    setSel(e);
    setResult(null);
    setPalette(false);
    setBody(e.body !== undefined ? JSON.stringify(e.body, null, 2) : "");
    if (e.auth === "global" || e.auth === "nenhuma") setKeyFrom("global");
    else if (e.auth === "conexao" && instances[0]) setKeyFrom(instances[0].id);
  };

  const finalPath = sel ? sel.path.replace("{id}", encodeURIComponent(pathId || "{id}")) : "";

  const send = async () => {
    if (!sel) return setPalette(true);
    if (sel.path.includes("{id}") && !pathId) return toast(tr("Escolha a conexão do {id}.", "Choose the connection for {id}."), "error");
    if (body.trim()) { try { JSON.parse(body); } catch { return toast(tr("O corpo não é um JSON válido.", "The body is not valid JSON."), "error"); } }
    setBusy(true);
    try {
      const key = keyFrom === "global" ? auth.get()!.key : await api.token(keyFrom);
      const r = await raw(sel.method, finalPath, key, body.trim() || undefined);
      setResult(r);
      setHistory((h) => [{ at: new Date(), method: sel.method, path: finalPath, status: r.status, ms: r.ms, ep: sel, body, keyFrom, pathId }, ...h].slice(0, 8));
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const curl = () => {
    if (!sel) return "";
    const keyName = keyFrom === "global" ? "$GLOBAL_API_KEY" : tr("$CHAVE_DA_CONEXAO", "$CONNECTION_KEY");
    let c = `curl -X ${sel.method} "${auth.get()?.url}${finalPath}" \\\n  -H "apikey: ${keyName}"`;
    if (body.trim()) c += ` \\\n  -H "Content-Type: application/json" \\\n  -d '${body.trim().replace(/'/g, "'\\''")}'`;
    return c;
  };

  const pretty = (r: Result) => {
    if (!r.contentType.includes("json")) return r.text || tr("(sem corpo)", "(no body)");
    try { return JSON.stringify(JSON.parse(r.text), null, 2); } catch { return r.text; }
  };

  const pathParts = sel ? sel.path.split(/(\{id\})/) : [];

  return (
    <div className="flex h-full flex-col">
      {/* barra de requisição */}
      <div className="flex-none border-b border-border bg-card/60 px-4 py-4 md:px-6">
        <div className="mx-auto flex max-w-6xl flex-col gap-3">
          <div className="flex items-center gap-2">
            <Sparkles className="size-5 text-primary" />
            <h1 className="text-lg font-extrabold">{tr("Explorar API", "Explore API")}</h1>
            <span className="text-sm text-muted-foreground">— {tr("monte a chamada, envie e veja a resposta", "build the call, send it and see the response")}</span>
          </div>
          <div className="flex flex-col gap-2 rounded-2xl border border-border bg-background p-2 shadow-sm lg:flex-row lg:items-center">
            <button onClick={() => setPalette(true)} className="flex min-w-0 flex-1 items-center gap-2 rounded-xl px-2 py-1.5 text-left hover:bg-muted">
              {sel ? (
                <>
                  <span className={cn("rounded-md px-2 py-0.5 text-xs font-extrabold ring-1", METHOD_CLASS[sel.method])}>{sel.method}</span>
                  <span className="flex min-w-0 items-center truncate font-mono text-sm">
                    <span className="text-muted-foreground">{auth.get()?.url.replace(/^https?:\/\//, "")}</span>
                    {pathParts.map((p, i) => p === "{id}" ? (
                      <span key={i} className="mx-0.5 rounded bg-primary/15 px-1 text-primary">{instances.find((x) => x.id === pathId)?.name || "{id}"}</span>
                    ) : <span key={i}>{p}</span>)}
                  </span>
                </>
              ) : (
                <span className="flex items-center gap-2 text-sm text-muted-foreground"><Search className="size-4" />{tr("Escolha uma rota…", "Choose a route…")}</span>
              )}
              <kbd className="ml-auto hidden rounded-md border border-border px-1.5 py-0.5 text-[10px] font-semibold text-muted-foreground sm:flex sm:items-center sm:gap-1">{/Mac/.test(navigator.platform) ? <Command className="size-3" /> : "Ctrl"} K</kbd>
            </button>
            {sel?.path.includes("{id}") && (
              <Select className="h-9 lg:w-52" value={pathId} onChange={(e) => setPathId(e.target.value)} title={tr("Conexão do {id}", "Connection for {id}")}>
                {instances.map((i) => <option key={i.id} value={i.id}>{`{id} = ${i.name}`}</option>)}
              </Select>
            )}
            {sel && sel.auth !== "nenhuma" && (
              <Select className="h-9 lg:w-60" value={keyFrom} onChange={(e) => setKeyFrom(e.target.value)} title={tr("Chave (apikey)", "Key (apikey)")}>
                {sel.auth !== "conexao" && <option value="global">🔑 {tr("Chave global", "Global key")}</option>}
                {sel.auth !== "global" && instances.map((i) => <option key={i.id} value={i.id}>🔑 {tr(`Chave de ${i.name}`, `${i.name} key`)}</option>)}
              </Select>
            )}
            <Button variant="primary" loading={busy} onClick={send} className="lg:w-32"><Send className="size-4" />{tr("Enviar", "Send")}</Button>
          </div>
          {sel && (
            <p className="flex flex-wrap items-center gap-2 text-sm">
              <b>{sel.summary}</b>
              <Badge tone={sel.auth === "global" ? "primary" : sel.auth === "nenhuma" ? "muted" : "success"}>{AUTH_LABEL()[sel.auth]}</Badge>
              {sel.description && <span className="text-muted-foreground">{sel.description}</span>}
            </p>
          )}
        </div>
      </div>

      {/* corpo | resposta */}
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4 md:px-6">
        <div className="mx-auto grid max-w-6xl gap-4 lg:grid-cols-2">
          <Pane title={tr("Corpo da requisição", "Request body")} icon={<Wand2 className="size-4" />}
            actions={sel && <Button size="sm" variant="ghost" onClick={async () => { await navigator.clipboard.writeText(curl()).catch(() => undefined); toast(tr("cURL copiado.", "cURL copied.")); }}><Copy className="size-3.5" />cURL</Button>}>
            {!sel ? (
              <div className="space-y-3 p-4 text-sm">
                <p className="text-muted-foreground">{tr("Comece por uma destas:", "Start with one of these:")}</p>
                <div className="flex flex-wrap gap-2">
                  {SUGGESTED.map((p) => {
                    const e = endpoints.find((x) => x.path === p);
                    return e && <button key={p} onClick={() => choose(e)} className="rounded-full border border-border px-3 py-1 font-mono text-xs hover:border-primary/50 hover:text-primary">{e.method} {p}</button>;
                  })}
                </div>
              </div>
            ) : sel.body === undefined ? (
              <p className="p-4 text-sm text-muted-foreground">{tr("Esta rota não tem corpo.", "This route has no body.")}</p>
            ) : (
              <textarea spellCheck={false} value={body} onChange={(e) => setBody(e.target.value)}
                className="h-[26rem] w-full resize-none bg-transparent p-4 font-mono text-xs leading-relaxed focus:outline-none" />
            )}
          </Pane>

          <Pane title={tr("Resposta", "Response")} icon={<FileJson className="size-4" />}
            actions={result && <span className="flex items-center gap-2 text-xs"><Badge tone={result.ok ? "success" : "danger"}>{result.status}</Badge><span className="text-muted-foreground">{result.ms} ms</span></span>}>
            {busy ? <div className="flex items-center gap-2 p-4 text-sm text-muted-foreground"><Loader2 className="size-4 animate-spin" />{tr("Chamando…", "Calling…")}</div>
              : result ? <pre className="h-[26rem] overflow-auto p-4 font-mono text-xs leading-relaxed">{pretty(result)}</pre>
              : <p className="p-4 text-sm text-muted-foreground">{tr("A resposta aparece aqui, com o código e o tempo.", "The response shows up here, with the status code and the time.")}</p>}
          </Pane>
        </div>

        {history.length > 0 && (
          <div className="mx-auto mt-5 max-w-6xl">
            <p className="mb-2 flex items-center gap-2 text-sm font-bold"><History className="size-4" />{tr("Últimas chamadas", "Latest calls")}</p>
            <div className="flex flex-wrap gap-2">
              {history.map((h, i) => (
                <button key={i} onClick={() => { setSel(h.ep); setBody(h.body); setKeyFrom(h.keyFrom); setPathId(h.pathId); setResult(null); }}
                  className="flex items-center gap-2 rounded-xl border border-border bg-card px-3 py-1.5 text-xs hover:border-primary/50">
                  <span className={cn("rounded px-1 font-extrabold", h.status < 400 ? "text-success" : "text-danger")}>{h.status}</span>
                  <span className="font-mono">{h.method} {h.path.length > 32 ? h.path.slice(0, 32) + "…" : h.path}</span>
                  <span className="flex items-center gap-0.5 text-muted-foreground"><Clock3 className="size-3" />{fmtTime(h.at)}</span>
                </button>
              ))}
            </div>
          </div>
        )}
      </div>

      <RoutePalette open={palette} endpoints={endpoints} onClose={() => setPalette(false)} onPick={choose} />
    </div>
  );
}

function Pane({ title, icon, actions, children }: { title: string; icon: React.ReactNode; actions?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="overflow-hidden rounded-2xl border border-border bg-card">
      <div className="flex h-11 items-center justify-between border-b border-border px-4">
        <p className="flex items-center gap-2 text-sm font-bold">{icon}{title}</p>
        {actions}
      </div>
      {children}
    </div>
  );
}

// Paleta de rotas (Ctrl+K): busca e escolha pelo teclado.
function RoutePalette({ open, endpoints, onClose, onPick }: { open: boolean; endpoints: Endpoint[]; onClose: () => void; onPick: (e: Endpoint) => void }) {
  const [q, setQ] = useState("");
  const [idx, setIdx] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const list = useMemo(() => {
    const t = q.trim().toLowerCase();
    return endpoints.filter((e) => !t || `${e.method} ${e.path} ${e.summary} ${e.tag}`.toLowerCase().includes(t));
  }, [q, endpoints]);
  useEffect(() => { if (open) { setQ(""); setIdx(0); setTimeout(() => input.current?.focus(), 30); } }, [open]);
  useEffect(() => setIdx(0), [q]);

  return (
    <AnimatePresence>
      {open && (
        <motion.div className="fixed inset-0 z-50 flex justify-center bg-black/60 px-4 pt-[12vh]" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.1 }}
          onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
          <motion.div initial={{ y: -8 }} animate={{ y: 0 }} exit={{ y: -4 }} transition={{ duration: 0.12, ease: "easeOut" }}
            className="flex h-fit max-h-[70vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-2xl">
            <div className="flex items-center gap-3 border-b border-border px-4">
              <Search className="size-5 text-muted-foreground" />
              <input ref={input} value={q} onChange={(e) => setQ(e.target.value)} placeholder={tr("Buscar rota: enviar texto, /send/button, conectar…", "Search route: send text, /send/button, connect…")}
                className="h-14 flex-1 bg-transparent text-sm focus:outline-none"
                onKeyDown={(e) => {
                  if (e.key === "ArrowDown") { e.preventDefault(); setIdx((i) => Math.min(i + 1, list.length - 1)); }
                  if (e.key === "ArrowUp") { e.preventDefault(); setIdx((i) => Math.max(i - 1, 0)); }
                  if (e.key === "Enter" && list[idx]) onPick(list[idx]);
                  if (e.key === "Escape") onClose();
                }} />
              <kbd className="rounded-md border border-border px-1.5 text-[10px] text-muted-foreground">Esc</kbd>
            </div>
            <div className="overflow-y-auto p-2">
              {list.length === 0 && <p className="p-6 text-center text-sm text-muted-foreground">{tr("Nenhuma rota encontrada.", "No route found.")}</p>}
              {list.map((e, i) => (
                <button key={e.method + e.path} onMouseEnter={() => setIdx(i)} onClick={() => onPick(e)}
                  className={cn("flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left", i === idx ? "bg-primary/10" : "")}>
                  <span className={cn("w-16 flex-none rounded-md py-0.5 text-center text-[10px] font-extrabold ring-1", METHOD_CLASS[e.method])}>{e.method}</span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-mono text-sm">{e.path}</span>
                    <span className="block truncate text-xs text-muted-foreground">{e.summary} · {e.tag}</span>
                  </span>
                  {i === idx && <CornerDownLeft className="size-4 text-primary" />}
                  <KeyRound className={cn("size-3.5 flex-none", e.auth === "global" ? "text-primary" : "text-success")} />
                </button>
              ))}
            </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
