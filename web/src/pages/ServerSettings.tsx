import { useEffect, useState } from "react";
import { AlertTriangle, Bot, Check, Copy, Eye, Layers, Loader2, Lock, ShieldAlert, Wrench } from "lucide-react";
import { api, auth, request, type QueueLimit, type ServerStatus } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Badge, Button, Input, Panel, Switch, useConfirm, useToast } from "@/components/ui";
import { BlurFade } from "@/components/magicui/blur-fade";
import { BorderBeam } from "@/components/magicui/border-beam";

type Settings = { mcpEnabled: boolean; mcpReadOnly: boolean; queueMaxLength: number };

const TOOLS: { name: string; kind: "leitura" | "alteração" | "destrutiva"; text: string }[] = [
  { name: "status_servidor", kind: "leitura", text: "Versão, conexões, RabbitMQ e eventos parados" },
  { name: "listar_conexoes", kind: "leitura", text: "Conexões com status e configurações" },
  { name: "ver_conexao", kind: "leitura", text: "Dados de uma conexão" },
  { name: "diagnosticar_conexao", kind: "leitura", text: "Checklist com o que fazer em cada problema" },
  { name: "ver_historico", kind: "leitura", text: "Mudanças de status dos últimos 7 dias" },
  { name: "ver_logs", kind: "leitura", text: "Logs filtrados, sem segredos" },
  { name: "ver_fila_saida", kind: "leitura", text: "Eventos que não chegaram ao destino" },
  { name: "ver_qr", kind: "leitura", text: "QR atual e contagem" },
  { name: "conferir_numeros", kind: "leitura", text: "Se números têm conta (9º dígito, LID)" },
  { name: "ver_recursos", kind: "leitura", text: "CPU, memória e disco (serviço, contêiner e máquina)" },
  { name: "ver_filas_rabbitmq", kind: "leitura", text: "Filas: tamanho, consumidores e mensagens paradas" },
  { name: "ver_configuracoes_servidor", kind: "leitura", text: "MCP e limite das filas" },
  { name: "ver_auditoria_mcp", kind: "leitura", text: "Tudo o que a IA fez (90 dias)" },
  { name: "criar_conexao", kind: "alteração", text: "Cria uma conexão" },
  { name: "alterar_configuracoes", kind: "alteração", text: "Webhook, eventos, RabbitMQ e opções" },
  { name: "alterar_proxy", kind: "alteração", text: "Grava ou remove o proxy" },
  { name: "conectar", kind: "alteração", text: "QR ou código de pareamento" },
  { name: "desconectar", kind: "alteração", text: "Desliga mantendo a sessão" },
  { name: "reconectar", kind: "alteração", text: "Derruba e abre de novo" },
  { name: "testar_webhook", kind: "alteração", text: "Evento de teste no webhook" },
  { name: "enviar_mensagem_teste", kind: "alteração", text: "Texto de teste" },
  { name: "limpar_diagnostico", kind: "alteração", text: "Apaga histórico de status e logs da conexão" },
  { name: "alterar_configuracoes_servidor", kind: "alteração", text: "Limite das filas (não liga/desliga o MCP)" },
  { name: "gerar_nova_chave", kind: "destrutiva", text: "Troca a chave (com confirmação)" },
  { name: "sair_do_aparelho", kind: "destrutiva", text: "Apaga a sessão (com confirmação)" },
  { name: "apagar_conexao", kind: "destrutiva", text: "Apaga tudo (com confirmação)" },
  { name: "esvaziar_fila", kind: "destrutiva", text: "Apaga as mensagens de uma fila (com confirmação)" },
  { name: "reiniciar_servico", kind: "destrutiva", text: "Reinicia o serviço (com confirmação)" },
];

export default function ServerSettings() {
  const [s, setS] = useState<Settings | null>(null);
  const [server, setServer] = useState<ServerStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const confirm = useConfirm();
  const url = (auth.get()?.url || location.origin) + "/mcp";

  useEffect(() => {
    request<Settings>("GET", "/server/settings").then(setS).catch((e) => toast(e.message, "error"));
    api.serverStatus().then(setServer).catch(() => undefined);
  }, [toast]);

  const save = async (next: Settings) => {
    if (next.mcpEnabled && !s?.mcpEnabled) {
      const ok = await confirm({
        title: "Ligar o MCP",
        message: "Uma IA com a chave global poderá ver e operar todas as conexões (as ações destrutivas sempre pedem código de confirmação). Com a chave de uma conexão, só aquela conexão.",
        confirmText: "Ligar o MCP", danger: false,
      });
      if (!ok) return;
    }
    setBusy(true);
    try {
      setS(await request<Settings>("PUT", "/server/settings", next));
      toast(next.mcpEnabled ? (next.mcpReadOnly ? "MCP ligado (só leitura)." : "MCP ligado.") : "MCP desligado.");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const command = `claude mcp add --transport http inova-conecta ${url} --header "Authorization: Bearer <SUA_CHAVE>"`;
  const json = JSON.stringify({ mcpServers: { "inova-conecta": { type: "http", url, headers: { Authorization: "Bearer ${INOVA_CONECTA_CHAVE}" } } } }, null, 2);

  return (
    <div className="mx-auto max-w-6xl space-y-5 p-4 md:p-6">
      <BlurFade inView>
        <h1 className="flex items-center gap-2 text-2xl font-extrabold tracking-tight"><Bot className="size-6 text-primary" />Servidor</h1>
        <p className="text-muted-foreground">MCP (IA operando o servidor) e limite das filas do RabbitMQ. Muda na hora, sem reiniciar.</p>
      </BlurFade>

      {!s ? <div className="grid place-items-center py-16"><Loader2 className="size-6 animate-spin text-primary" /></div> : (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_320px]">
          <div className="min-w-0 space-y-5">
            <Panel className="relative overflow-hidden p-2">
              {s.mcpEnabled && <BorderBeam size={140} duration={10} colorFrom="#8b5cf6" colorTo="#10b981" />}
              <div className="flex flex-wrap items-center gap-3 px-3 pb-1 pt-3">
                <div className={cn("grid size-11 place-items-center rounded-2xl text-white", s.mcpEnabled ? "bg-gradient-to-br from-emerald-500 to-teal-500" : "bg-muted text-muted-foreground")}><Bot className="size-5" /></div>
                <div className="min-w-0 flex-1 basis-56">
                  <p className="font-bold">MCP — IA operando o servidor</p>
                  <p className="text-sm text-muted-foreground">Deixa o Claude (ou outro cliente MCP) ver, diagnosticar e operar as conexões.</p>
                </div>
                <Badge tone={s.mcpEnabled ? "success" : "muted"} pulse={s.mcpEnabled}>{s.mcpEnabled ? (s.mcpReadOnly ? "Ligado · só leitura" : "Ligado") : "Desligado"}</Badge>
              </div>
              <div className={cn(busy && "pointer-events-none opacity-60")}>
                <Switch checked={s.mcpEnabled} onChange={(v) => save({ ...s, mcpEnabled: v })}
                  label="Ligar o MCP" hint={`Publica ${url}. Desligado, o endereço responde "MCP desligado".`} />
                <Switch checked={s.mcpReadOnly} onChange={(v) => save({ ...s, mcpReadOnly: v })}
                  label="Só leitura" hint="A IA só vê: status, conexões, diagnóstico, logs, histórico e fila. Nada de alterar, conectar ou apagar." />
              </div>
            </Panel>

            <QueueLimitPanel
              current={s.queueMaxLength}
              status={server?.queueLimit}
              rabbit={server?.rabbitmq.configured ?? false}
              onSaved={(next) => { setS(next); api.serverStatus().then(setServer).catch(() => undefined); }}
            />

            <McpAuditPanel />

            <Panel className="space-y-4 p-5">
              <p className="flex items-center gap-2 font-bold"><Wrench className="size-4 text-primary" />Conectar o Claude</p>
              <CopyBlock label="Endereço do MCP" value={url} />
              <CopyBlock label="Claude Code (terminal)" value={command} />
              <CopyBlock label="Ou no .mcp.json do projeto (a chave numa variável de ambiente)" value={json} multiline />
              <div className="flex gap-3 rounded-xl bg-muted/60 p-3 text-sm">
                <Lock className="mt-0.5 size-4 flex-none text-primary" />
                <p className="text-muted-foreground">
                  Use a <b className="text-foreground">chave global</b> para operar tudo, ou a <b className="text-foreground">chave de uma conexão</b> para a IA ver e operar só ela.
                  As chaves nunca aparecem nas respostas para a IA, e toda ação dela fica registrada (veja <b className="text-foreground">Ações da IA</b> abaixo).
                  Ações destrutivas pedem um código que a IA mostra a você <b className="text-foreground">na própria conversa</b>: não há passo no painel.
                </p>
              </div>
            </Panel>
          </div>

          <div className="min-w-0 space-y-5">
            <Panel className="p-5">
              <p className="mb-3 font-bold">Ferramentas ({s.mcpReadOnly ? TOOLS.filter((t) => t.kind === "leitura").length : TOOLS.length})</p>
              <ul className="space-y-1.5">
                {TOOLS.filter((t) => !s.mcpReadOnly || t.kind === "leitura").map((t) => (
                  <li key={t.name} className="flex items-start gap-2 text-sm">
                    {t.kind === "leitura" ? <Eye className="mt-0.5 size-3.5 flex-none text-accent" /> : t.kind === "destrutiva" ? <ShieldAlert className="mt-0.5 size-3.5 flex-none text-danger" /> : <Wrench className="mt-0.5 size-3.5 flex-none text-warning" />}
                    <span><code className="font-mono text-xs font-semibold">{t.name}</code> <span className="text-muted-foreground">— {t.text}</span></span>
                  </li>
                ))}
              </ul>
            </Panel>
            {server && (
              <Panel className="space-y-1.5 p-5 text-sm">
                <p className="mb-2 font-bold">Este servidor</p>
                <p><span className="text-muted-foreground">Versão:</span> {server.version}</p>
                <p><span className="text-muted-foreground">No ar há:</span> {server.uptime}</p>
                <p><span className="text-muted-foreground">Limite de QR:</span> {server.settings.qrMaxCodes}</p>
                <p><span className="text-muted-foreground">Nome das filas:</span> {server.settings.queueNaming}</p>
                <p className="pt-2 text-xs text-muted-foreground">As variáveis MCP_ENABLED e MCP_READONLY só valem até alguém mudar aqui; depois vale o que foi salvo.</p>
              </Panel>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

type AuditEntry = { id: number; at: string; tool: string; instance?: string; caller: string; outcome: string };

// Ações da IA pelo MCP (auditoria gravada no banco por 90 dias).
function McpAuditPanel() {
  const [list, setList] = useState<AuditEntry[] | null>(null);
  const [q, setQ] = useState("");
  const load = () =>
    request<{ entries: AuditEntry[] }>("GET", "/server/mcp-audit?limit=100" + (q.trim() ? "&q=" + encodeURIComponent(q.trim()) : ""))
      .then((r) => setList(r.entries)).catch(() => setList([]));
  useEffect(() => { load(); const t = setInterval(() => !document.hidden && load(), 15000); return () => clearInterval(t); }, [q]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <Panel className="space-y-3 p-5">
      <div className="flex flex-wrap items-center gap-2">
        <p className="flex flex-1 items-center gap-2 font-bold"><ShieldAlert className="size-4 text-primary" />Ações da IA (MCP)</p>
        <div className="w-56"><Input placeholder="Filtrar ferramenta ou conexão" value={q} onChange={(e) => setQ(e.target.value)} /></div>
      </div>
      <p className="text-sm text-muted-foreground">Tudo o que uma IA fez pelo MCP, mais recentes primeiro. Fica 90 dias.</p>
      {!list ? <Loader2 className="size-5 animate-spin text-primary" /> : list.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nenhuma ação registrada.</p>
      ) : (
        <div className="max-h-80 overflow-auto rounded-xl border border-border">
          <table className="w-full text-xs">
            <thead className="sticky top-0 bg-muted text-left text-muted-foreground">
              <tr><th className="px-3 py-1.5">Quando</th><th className="px-3 py-1.5">Ferramenta</th><th className="px-3 py-1.5">Alvo</th><th className="px-3 py-1.5">Quem</th><th className="px-3 py-1.5">Resultado</th></tr>
            </thead>
            <tbody>
              {list.map((e) => (
                <tr key={e.id} className="border-t border-border">
                  <td className="whitespace-nowrap px-3 py-1.5 tabular-nums">{new Date(e.at).toLocaleString("pt-BR")}</td>
                  <td className="px-3 py-1.5 font-mono">{e.tool}</td>
                  <td className="px-3 py-1.5">{e.instance || "—"}</td>
                  <td className="px-3 py-1.5">{e.caller}</td>
                  <td className={cn("px-3 py-1.5", e.outcome.startsWith("erro") ? "text-danger" : e.outcome === "ok" ? "text-success" : "text-warning")}>{e.outcome}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  );
}

// Limite de mensagens por fila do RabbitMQ: política max-length + drop-head
// (passou do limite, o RabbitMQ descarta só as mais antigas; vale para todas as filas).
function QueueLimitPanel({ current, status, rabbit, onSaved }: {
  current: number; status?: QueueLimit; rabbit: boolean; onSaved: (s: Settings) => void;
}) {
  const [value, setValue] = useState(String(current || ""));
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  useEffect(() => setValue(String(current || "")), [current]);
  const parsed = value.trim() === "" ? 0 : Number(value);
  const valid = Number.isInteger(parsed) && parsed >= 0 && parsed <= 10_000_000;
  const save = async (n: number) => {
    setBusy(true);
    try {
      onSaved(await request<Settings>("PUT", "/server/settings", { queueMaxLength: n }));
      toast(n > 0 ? `Limite de ${n.toLocaleString("pt-BR")} mensagens por fila aplicado.` : "Limite das filas retirado.");
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };
  const full = status?.atLimit || [];
  return (
    <Panel className="space-y-4 p-5">
      <div className="flex flex-wrap items-center gap-3">
        <p className="flex flex-1 items-center gap-2 font-bold"><Layers className="size-4 text-primary" />Limite das filas do RabbitMQ</p>
        <Badge tone={!rabbit ? "muted" : current > 0 ? (status?.applied ? "success" : "warning") : "muted"}>
          {!rabbit ? "RabbitMQ não configurado" : current > 0 ? (status?.applied ? `${current.toLocaleString("pt-BR")} por fila` : "pendente") : "sem limite"}
        </Badge>
      </div>
      <p className="text-sm text-muted-foreground">
        Máximo de mensagens que cada fila guarda esperando quem consome. Passou do limite, o RabbitMQ <b className="text-foreground">descarta só as mais antigas</b>
        (a fila nunca é zerada). Vale para todas as filas e pode ser trocado a qualquer hora, sem recriar fila. Vazio ou 0: sem limite.
      </p>
      <div className={cn("flex flex-wrap items-end gap-2", (!rabbit || busy) && "pointer-events-none opacity-60")}>
        <div className="w-48">
          <Input type="number" min={0} step={1000} inputMode="numeric" placeholder="ex.: 15000" value={value} onChange={(e) => setValue(e.target.value)} />
        </div>
        <Button variant="primary" loading={busy} disabled={!valid || parsed === current} onClick={() => save(parsed)}>Salvar limite</Button>
        {current > 0 && <Button variant="outline" disabled={busy} onClick={() => save(0)}>Tirar o limite</Button>}
      </div>
      {!valid && <p className="text-sm text-danger">Use um número inteiro de 0 a 10.000.000.</p>}
      {status?.error && <p className="text-sm text-warning">{status.error}</p>}
      {full.length > 0 && (
        <div className="space-y-2 rounded-xl border border-warning/40 bg-warning/10 p-3 text-sm">
          <p className="flex items-center gap-2 font-semibold text-warning"><AlertTriangle className="size-4" />
            {full.length === 1 ? "1 fila no limite" : `${full.length} filas no limite`}: as mensagens mais antigas estão sendo descartadas
          </p>
          <ul className="space-y-0.5 font-mono text-xs">
            {full.slice(0, 10).map((q) => <li key={q.name}>{q.name} — {q.messages.toLocaleString("pt-BR")} mensagens</li>)}
          </ul>
          <p className="text-xs text-muted-foreground">Quem consome essas filas está parado ou lento. Confira o consumidor (ex.: o braço do InovaWeb) antes de aumentar o limite.</p>
        </div>
      )}
    </Panel>
  );
}

function CopyBlock({ label, value, multiline }: { label: string; value: string; multiline?: boolean }) {
  const [copied, setCopied] = useState(false);
  return (
    <div>
      <p className="mb-1 text-xs font-semibold text-muted-foreground">{label}</p>
      <div className="flex items-start gap-2">
        <pre className={cn("min-w-0 flex-1 overflow-x-auto rounded-xl bg-muted px-3 py-2 font-mono text-xs", !multiline && "whitespace-pre-wrap break-all")}>{value}</pre>
        <Button size="icon" variant="outline" title="Copiar" onClick={async () => {
          await navigator.clipboard.writeText(value).catch(() => undefined);
          setCopied(true); setTimeout(() => setCopied(false), 1500);
        }}>{copied ? <Check className="size-4 text-success" /> : <Copy className="size-4" />}</Button>
      </div>
    </div>
  );
}
