// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useState } from "react";
import { AlertTriangle, Bot, Check, Copy, Eye, KeyRound, Layers, Loader2, Lock, ShieldAlert, Wrench } from "lucide-react";
import { api, auth, peek, request, type QueueLimit, type ServerStatus } from "@/lib/api";
import { cn } from "@/lib/utils";
import { fmtDateTime, fmtNumber, tr } from "@/lib/i18n";
import { Badge, Button, Input, Panel, SecretField, Switch, useConfirm, useToast } from "@/components/ui";
import { BlurFade } from "@/components/magicui/blur-fade";
import { BorderBeam } from "@/components/magicui/border-beam";

type McpKeyInfo = { configured: boolean; createdAt?: string; hint?: string };
type Settings = { mcpEnabled: boolean; mcpReadOnly: boolean; queueMaxLength: number; mcpKey?: McpKeyInfo };

const TOOLS = (): { name: string; kind: "leitura" | "alteração" | "destrutiva"; text: string }[] => [
  { name: "status_servidor", kind: "leitura", text: tr("Versão, conexões, RabbitMQ e eventos parados", "Version, connections, RabbitMQ and pending events") },
  { name: "listar_conexoes", kind: "leitura", text: tr("Conexões com status e configurações", "Connections with status and settings") },
  { name: "ver_conexao", kind: "leitura", text: tr("Dados de uma conexão", "Data of one connection") },
  { name: "diagnosticar_conexao", kind: "leitura", text: tr("Checklist com o que fazer em cada problema", "Checklist with what to do for each problem") },
  { name: "ver_historico", kind: "leitura", text: tr("Mudanças de status dos últimos 7 dias", "Status changes in the last 7 days") },
  { name: "ver_logs", kind: "leitura", text: tr("Logs filtrados, sem segredos", "Filtered logs, without secrets") },
  { name: "ver_fila_saida", kind: "leitura", text: tr("Eventos que não chegaram ao destino", "Events that did not reach their destination") },
  { name: "ver_qr", kind: "leitura", text: tr("QR atual e contagem", "Current QR and count") },
  { name: "conferir_numeros", kind: "leitura", text: tr("Se números têm conta (9º dígito, LID)", "Whether numbers have an account (9th digit, LID)") },
  { name: "ver_recursos", kind: "leitura", text: tr("CPU, memória e disco (serviço, contêiner e máquina)", "CPU, memory and disk (service, container and machine)") },
  { name: "ver_filas_rabbitmq", kind: "leitura", text: tr("Filas: tamanho, consumidores e mensagens paradas", "Queues: size, consumers and waiting messages") },
  { name: "ver_configuracoes_servidor", kind: "leitura", text: tr("MCP e limite das filas", "MCP and queue limit") },
  { name: "ver_auditoria_mcp", kind: "leitura", text: tr("Tudo o que a IA fez (90 dias)", "Everything the AI did (90 days)") },
  { name: "ver_saude_numero", kind: "leitura", text: tr("Saúde do número, com o que fazer", "Number health, with what to do") },
  { name: "ver_catalogo", kind: "leitura", text: tr("Produtos do catálogo do WhatsApp Business", "WhatsApp Business catalog products") },
  { name: "ver_alertas", kind: "leitura", text: tr("Configuração e últimos envios dos alertas", "Alert settings and last deliveries") },
  { name: "listar_backups", kind: "leitura", text: tr("Backups guardados e último resultado", "Stored backups and last result") },
  { name: "criar_conexao", kind: "alteração", text: tr("Cria uma conexão", "Creates a connection") },
  { name: "alterar_configuracoes", kind: "alteração", text: tr("Webhook, eventos, RabbitMQ e opções", "Webhook, events, RabbitMQ and options") },
  { name: "renomear_conexao", kind: "alteração", text: tr("Troca o nome, sem desconectar", "Changes the name, without disconnecting") },
  { name: "alterar_proxy", kind: "alteração", text: tr("Grava ou remove o proxy", "Saves or removes the proxy") },
  { name: "conectar", kind: "alteração", text: tr("QR ou código de pareamento", "QR or pairing code") },
  { name: "desconectar", kind: "alteração", text: tr("Desliga mantendo a sessão", "Turns off keeping the session") },
  { name: "reconectar", kind: "alteração", text: tr("Derruba e abre de novo", "Drops and reopens") },
  { name: "testar_webhook", kind: "alteração", text: tr("Evento de teste no webhook", "Test event to the webhook") },
  { name: "enviar_mensagem_teste", kind: "alteração", text: tr("Texto de teste", "Test text") },
  { name: "limpar_diagnostico", kind: "alteração", text: tr("Apaga histórico de status e logs da conexão", "Deletes the connection's status history and logs") },
  { name: "alterar_configuracoes_servidor", kind: "alteração", text: tr("Limite das filas (não liga/desliga o MCP)", "Queue limit (does not turn MCP on/off)") },
  { name: "alterar_alertas", kind: "alteração", text: tr("O que avisar, canais e conexões silenciadas", "What to alert, channels and muted connections") },
  { name: "testar_alerta", kind: "alteração", text: tr("Aviso de teste por um canal", "Test alert through a channel") },
  { name: "fazer_backup", kind: "alteração", text: tr("Backup agora, sem parar as conexões", "Backup now, without stopping the connections") },
  { name: "alterar_backup", kind: "alteração", text: tr("Horário, quantos guardar e S3 ligado", "Time, how many to keep and S3 on") },
  { name: "gerar_nova_chave", kind: "destrutiva", text: tr("Troca a chave (com confirmação)", "Replaces the key (with confirmation)") },
  { name: "sair_do_aparelho", kind: "destrutiva", text: tr("Apaga a sessão (com confirmação)", "Deletes the session (with confirmation)") },
  { name: "apagar_conexao", kind: "destrutiva", text: tr("Apaga tudo (com confirmação)", "Deletes everything (with confirmation)") },
  { name: "esvaziar_fila", kind: "destrutiva", text: tr("Apaga as mensagens de uma fila (com confirmação)", "Deletes the messages of a queue (with confirmation)") },
  { name: "reiniciar_servico", kind: "destrutiva", text: tr("Reinicia o serviço (com confirmação)", "Restarts the service (with confirmation)") },
  { name: "postar_story", kind: "destrutiva", text: tr("Posta um story para os contatos (com confirmação)", "Posts a story to the contacts (with confirmation)") },
  { name: "apagar_story", kind: "destrutiva", text: tr("Apaga um story para todos (com confirmação)", "Deletes a story for everyone (with confirmation)") },
  { name: "apagar_backup", kind: "destrutiva", text: tr("Apaga um backup (com confirmação)", "Deletes a backup (with confirmation)") },
  { name: "retomar_conexoes", kind: "destrutiva", text: tr("Reabre as conexões pausadas (com confirmação)", "Reopens the paused connections (with confirmation)") },
];

export default function ServerSettings() {
  const [s, setS] = useState<Settings | null>(() => peek("/server/settings"));
  const [server, setServer] = useState<ServerStatus | null>(() => peek("/server/status"));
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
        title: tr("Ligar o MCP", "Enable MCP"),
        message: tr("Uma IA com a chave do MCP poderá ver e operar todas as conexões (as ações destrutivas sempre pedem código de confirmação). Com a chave de uma conexão, só aquela conexão. A chave global não vale no MCP.", "An AI with the MCP key will be able to see and operate all connections (destructive actions always ask for a confirmation code). With a connection key, only that connection. The global key does not work on MCP."),
        confirmText: tr("Ligar o MCP", "Enable MCP"), danger: false,
      });
      if (!ok) return;
    }
    setBusy(true);
    try {
      setS(await request<Settings>("PUT", "/server/settings", next));
      toast(next.mcpEnabled ? (next.mcpReadOnly ? tr("MCP ligado (só leitura).", "MCP on (read-only).") : tr("MCP ligado.", "MCP on.")) : tr("MCP desligado.", "MCP off."));
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  const command = `claude mcp add --transport http inova-conecta ${url} --header "Authorization: Bearer ${tr("<CHAVE_DO_MCP>", "<MCP_KEY>")}"`;
  const json = JSON.stringify({ mcpServers: { "inova-conecta": { type: "http", url, headers: { Authorization: tr("Bearer ${INOVA_CONECTA_MCP_CHAVE}", "Bearer ${INOVA_CONECTA_MCP_KEY}") } } } }, null, 2);
  const tools = TOOLS();

  return (
    <div className="mx-auto max-w-6xl space-y-5 p-4 md:p-6">
      <BlurFade inView>
        <h1 className="flex items-center gap-2 text-2xl font-extrabold tracking-tight"><Bot className="size-6 text-primary" />{tr("Servidor", "Server")}</h1>
        <p className="text-muted-foreground">{tr("MCP (IA operando o servidor) e limite das filas do RabbitMQ. Muda na hora, sem reiniciar.", "MCP (AI operating the server) and RabbitMQ queue limit. Takes effect immediately, without a restart.")}</p>
      </BlurFade>

      {!s ? <div className="grid place-items-center py-16"><Loader2 className="size-6 animate-spin text-primary" /></div> : (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_320px]">
          <div className="min-w-0 space-y-5">
            <Panel className="relative overflow-hidden p-2">
              {s.mcpEnabled && <BorderBeam size={140} duration={10} colorFrom="#8b5cf6" colorTo="#10b981" />}
              <div className="flex flex-wrap items-center gap-3 px-3 pb-1 pt-3">
                <div className={cn("grid size-11 place-items-center rounded-2xl text-white", s.mcpEnabled ? "bg-gradient-to-br from-emerald-500 to-teal-500" : "bg-muted text-muted-foreground")}><Bot className="size-5" /></div>
                <div className="min-w-0 flex-1 basis-56">
                  <p className="font-bold">{tr("MCP — IA operando o servidor", "MCP — AI operating the server")}</p>
                  <p className="text-sm text-muted-foreground">{tr("Deixa o Claude (ou outro cliente MCP) ver, diagnosticar e operar as conexões.", "Lets Claude (or another MCP client) view, diagnose and operate the connections.")}</p>
                </div>
                <Badge tone={s.mcpEnabled ? "success" : "muted"} pulse={s.mcpEnabled}>{s.mcpEnabled ? (s.mcpReadOnly ? tr("Ligado · só leitura", "On · read-only") : tr("Ligado", "On")) : tr("Desligado", "Off")}</Badge>
              </div>
              <div className={cn(busy && "pointer-events-none opacity-60")}>
                <Switch checked={s.mcpEnabled} onChange={(v) => save({ ...s, mcpEnabled: v })}
                  label={tr("Ligar o MCP", "Enable MCP")} hint={tr(`Publica ${url}. Desligado, o endereço responde "MCP desligado".`, `Publishes ${url}. When off, the address answers "MCP off".`)} />
                <Switch checked={s.mcpReadOnly} onChange={(v) => save({ ...s, mcpReadOnly: v })}
                  label={tr("Só leitura", "Read-only")} hint={tr("A IA só vê: status, conexões, diagnóstico, logs, histórico e fila. Nada de alterar, conectar ou apagar.", "The AI only sees: status, connections, diagnostics, logs, history and outbox. No changing, connecting or deleting.")} />
              </div>
            </Panel>

            <McpKeyPanel info={s.mcpKey} enabled={s.mcpEnabled}
              onChanged={() => request<Settings>("GET", "/server/settings").then(setS).catch((e) => toast(e.message, "error"))} />

            <QueueLimitPanel
              current={s.queueMaxLength}
              status={server?.queueLimit}
              rabbit={server?.rabbitmq.configured ?? false}
              onSaved={(next) => { setS(next); api.serverStatus().then(setServer).catch(() => undefined); }}
            />

            <McpAuditPanel />

            <Panel className="space-y-4 p-5">
              <p className="flex items-center gap-2 font-bold"><Wrench className="size-4 text-primary" />{tr("Conectar o Claude", "Connect Claude")}</p>
              <CopyBlock label={tr("Endereço do MCP", "MCP address")} value={url} />
              <CopyBlock label="Claude Code (terminal)" value={command} />
              <CopyBlock label={tr("Ou no .mcp.json do projeto (a chave numa variável de ambiente)", "Or in the project's .mcp.json (the key in an environment variable)")} value={json} multiline />
              <div className="flex gap-3 rounded-xl bg-muted/60 p-3 text-sm">
                <Lock className="mt-0.5 size-4 flex-none text-primary" />
                <p className="text-muted-foreground">
                  {tr(<>Use a <b className="text-foreground">chave do MCP</b> (acima) para operar tudo, ou a <b className="text-foreground">chave de uma conexão</b> para a IA ver e operar só ela. A chave global não vale no MCP.
                  As chaves nunca aparecem nas respostas para a IA, e toda ação dela fica registrada (veja <b className="text-foreground">Ações da IA</b> abaixo).
                  Ações destrutivas pedem um código que a IA mostra a você <b className="text-foreground">na própria conversa</b>: não há passo no painel.</>, <>Use the <b className="text-foreground">MCP key</b> (above) to operate everything, or a <b className="text-foreground">connection key</b> so the AI sees and operates only that connection. The global key does not work on MCP.
                  Keys never appear in the answers to the AI, and every action it takes is logged (see <b className="text-foreground">AI actions</b> below).
                  Destructive actions ask for a code that the AI shows you <b className="text-foreground">in the conversation itself</b>: there is no step in the panel.</>)}
                </p>
              </div>
            </Panel>
          </div>

          <div className="min-w-0 space-y-5">
            <Panel className="p-5">
              <p className="mb-3 font-bold">{tr("Ferramentas", "Tools")} ({s.mcpReadOnly ? tools.filter((t) => t.kind === "leitura").length : tools.length})</p>
              <ul className="space-y-1.5">
                {tools.filter((t) => !s.mcpReadOnly || t.kind === "leitura").map((t) => (
                  <li key={t.name} className="flex items-start gap-2 text-sm">
                    {t.kind === "leitura" ? <Eye className="mt-0.5 size-3.5 flex-none text-accent" /> : t.kind === "destrutiva" ? <ShieldAlert className="mt-0.5 size-3.5 flex-none text-danger" /> : <Wrench className="mt-0.5 size-3.5 flex-none text-warning" />}
                    <span><code className="font-mono text-xs font-semibold">{t.name}</code> <span className="text-muted-foreground">— {t.text}</span></span>
                  </li>
                ))}
              </ul>
            </Panel>
            {server && (
              <Panel className="space-y-1.5 p-5 text-sm">
                <p className="mb-2 font-bold">{tr("Este servidor", "This server")}</p>
                <p><span className="text-muted-foreground">{tr("Versão:", "Version:")}</span> {server.version}</p>
                <p><span className="text-muted-foreground">{tr("No ar há:", "Uptime:")}</span> {server.uptime}</p>
                <p><span className="text-muted-foreground">{tr("Limite de QR:", "QR limit:")}</span> {server.settings.qrMaxCodes}</p>
                <p><span className="text-muted-foreground">{tr("Nome das filas:", "Queue naming:")}</span> {server.settings.queueNaming}</p>
                <p className="pt-2 text-xs text-muted-foreground">{tr("As variáveis MCP_ENABLED e MCP_READONLY só valem até alguém mudar aqui; depois vale o que foi salvo.", "The MCP_ENABLED and MCP_READONLY variables only apply until someone changes this here; after that, the saved value wins.")}</p>
              </Panel>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

// Chave própria do MCP: separada da chave global, revogável sem mexer na API.
// Aparece uma única vez, ao gerar (no banco fica só o hash).
function McpKeyPanel({ info, enabled, onChanged }: { info?: McpKeyInfo; enabled: boolean; onChanged: () => void }) {
  const [fresh, setFresh] = useState("");
  const [busy, setBusy] = useState("");
  const toast = useToast();
  const confirm = useConfirm();
  const configured = !!info?.configured;
  const generate = async () => {
    if (configured && !(await confirm({
      title: tr("Gerar nova chave do MCP", "Generate a new MCP key"),
      message: tr("A chave atual deixa de valer na hora: a IA que usa a chave antiga perde o acesso até receber a nova. A API e o painel não são afetados.", "The current key stops working right away: the AI using the old key loses access until it gets the new one. The API and the panel are not affected."),
      confirmText: tr("Gerar nova", "Generate"),
    }))) return;
    setBusy("gen");
    try {
      const r = await request<{ key: string }>("POST", "/server/mcp-key");
      setFresh(r.key);
      await navigator.clipboard.writeText(r.key).catch(() => undefined);
      toast(tr("Chave do MCP gerada e copiada.", "MCP key generated and copied."));
      onChanged();
    } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };
  const revoke = async () => {
    if (!(await confirm({
      title: tr("Revogar a chave do MCP", "Revoke the MCP key"),
      message: tr("A chave do MCP para de valer na hora. Só chaves de conexão continuam funcionando no MCP. Use isto se a chave vazou. A API e o painel não são afetados.", "The MCP key stops working right away. Only connection keys keep working on MCP. Use this if the key leaked. The API and the panel are not affected."),
      confirmText: tr("Revogar", "Revoke"), danger: true,
    }))) return;
    setBusy("rev");
    try {
      await request("DELETE", "/server/mcp-key");
      setFresh("");
      toast(tr("Chave do MCP revogada.", "MCP key revoked."));
      onChanged();
    } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };
  return (
    <Panel className="space-y-3 p-5">
      <div className="flex flex-wrap items-center gap-3">
        <p className="flex flex-1 items-center gap-2 font-bold"><KeyRound className="size-4 text-primary" />{tr("Chave do MCP", "MCP key")}</p>
        <Badge tone={configured ? "success" : enabled ? "warning" : "muted"}>
          {configured ? tr(`ativa · termina em ${info?.hint}`, `active · ends in ${info?.hint}`) : tr("nenhuma", "none")}
        </Badge>
      </div>
      <p className="text-sm text-muted-foreground">
        {tr(<>Chave própria do MCP, <b className="text-foreground">separada da chave global</b> (que não vale no MCP). Dá acesso total pelo MCP. Se vazar (ex.: colada numa conversa), revogue ou gere outra aqui: <b className="text-foreground">sem reiniciar e sem afetar a API</b>.</>,
          <>The MCP's own key, <b className="text-foreground">separate from the global key</b> (which does not work on MCP). It gives full access through MCP. If it leaks (e.g. pasted into a chat), revoke it or generate another one here: <b className="text-foreground">no restart and no effect on the API</b>.</>)}
      </p>
      {configured && info?.createdAt && <p className="text-xs text-muted-foreground">{tr("Gerada em", "Generated at")} {fmtDateTime(info.createdAt)}</p>}
      {!configured && enabled && <p className="text-sm text-warning">{tr("O MCP está ligado mas sem chave própria: só chaves de conexão funcionam.", "MCP is on but has no key of its own: only connection keys work.")}</p>}
      {fresh && (
        <div className="space-y-2 rounded-xl border border-primary/40 bg-primary/5 p-3">
          <p className="text-sm font-semibold">{tr("Guarde agora: esta chave não aparece de novo.", "Save it now: this key will not be shown again.")}</p>
          <SecretField value={fresh} alwaysVisible />
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <Button variant="primary" loading={busy === "gen"} disabled={!!busy} onClick={generate}>
          <KeyRound className="size-4" />{configured ? tr("Gerar nova chave", "Generate new key") : tr("Gerar chave do MCP", "Generate MCP key")}
        </Button>
        {configured && <Button variant="outline" loading={busy === "rev"} disabled={!!busy} onClick={revoke}>{tr("Revogar", "Revoke")}</Button>}
      </div>
    </Panel>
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
        <p className="flex flex-1 items-center gap-2 font-bold"><ShieldAlert className="size-4 text-primary" />{tr("Ações da IA (MCP)", "AI actions (MCP)")}</p>
        <div className="w-56"><Input placeholder={tr("Filtrar ferramenta ou conexão", "Filter by tool or connection")} value={q} onChange={(e) => setQ(e.target.value)} /></div>
      </div>
      <p className="text-sm text-muted-foreground">{tr("Tudo o que uma IA fez pelo MCP, mais recentes primeiro. Fica 90 dias.", "Everything an AI did through MCP, newest first. Kept for 90 days.")}</p>
      {!list ? <Loader2 className="size-5 animate-spin text-primary" /> : list.length === 0 ? (
        <p className="text-sm text-muted-foreground">{tr("Nenhuma ação registrada.", "No actions recorded.")}</p>
      ) : (
        <div className="max-h-80 overflow-auto rounded-xl border border-border">
          <table className="w-full text-xs">
            <thead className="sticky top-0 bg-muted text-left text-muted-foreground">
              <tr><th className="px-3 py-1.5">{tr("Quando", "When")}</th><th className="px-3 py-1.5">{tr("Ferramenta", "Tool")}</th><th className="px-3 py-1.5">{tr("Alvo", "Target")}</th><th className="px-3 py-1.5">{tr("Quem", "Who")}</th><th className="px-3 py-1.5">{tr("Resultado", "Result")}</th></tr>
            </thead>
            <tbody>
              {list.map((e) => (
                <tr key={e.id} className="border-t border-border">
                  <td className="whitespace-nowrap px-3 py-1.5 tabular-nums">{fmtDateTime(e.at)}</td>
                  <td className="px-3 py-1.5 font-mono">{e.tool}</td>
                  <td className="px-3 py-1.5">{e.instance || "—"}</td>
                  <td className="px-3 py-1.5">{tr(e.caller, e.caller.replace(/^chave global$/, "global key").replace(/^chave do MCP$/, "MCP key").replace(/^chave da conexão /, "connection key "))}</td>
                  <td className={cn("px-3 py-1.5", e.outcome.startsWith("erro") ? "text-danger" : e.outcome === "ok" ? "text-success" : "text-warning")}>{tr(e.outcome, e.outcome.replace(/^confirmação pedida$/, "confirmation requested").replace(/^erro/, "error"))}</td>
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
      toast(n > 0 ? tr(`Limite de ${fmtNumber(n)} mensagens por fila aplicado.`, `Limit of ${fmtNumber(n)} messages per queue applied.`) : tr("Limite das filas retirado.", "Queue limit removed."));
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
        <p className="flex flex-1 items-center gap-2 font-bold"><Layers className="size-4 text-primary" />{tr("Limite das filas do RabbitMQ", "RabbitMQ queue limit")}</p>
        <Badge tone={!rabbit ? "muted" : current > 0 ? (status?.applied ? "success" : "warning") : "muted"}>
          {!rabbit ? tr("RabbitMQ não configurado", "RabbitMQ not configured") : current > 0 ? (status?.applied ? tr(`${fmtNumber(current)} por fila`, `${fmtNumber(current)} per queue`) : tr("pendente", "pending")) : tr("sem limite", "no limit")}
        </Badge>
      </div>
      <p className="text-sm text-muted-foreground">
        {tr(<>Máximo de mensagens que cada fila guarda esperando quem consome. Passou do limite, o RabbitMQ <b className="text-foreground">descarta só as mais antigas</b>
        (a fila nunca é zerada). Vale para todas as filas e pode ser trocado a qualquer hora, sem recriar fila. Vazio ou 0: sem limite.</>, <>Maximum number of messages each queue keeps waiting for its consumer. Beyond the limit, RabbitMQ <b className="text-foreground">drops only the oldest ones</b>
        (the queue is never emptied). Applies to all queues and can be changed at any time, without recreating queues. Empty or 0: no limit.</>)}
      </p>
      <div className={cn("flex flex-wrap items-end gap-2", (!rabbit || busy) && "pointer-events-none opacity-60")}>
        <div className="w-48">
          <Input type="number" min={0} step={1000} inputMode="numeric" placeholder={tr("ex.: 15000", "e.g.: 15000")} value={value} onChange={(e) => setValue(e.target.value)} />
        </div>
        <Button variant="primary" loading={busy} disabled={!valid || parsed === current} onClick={() => save(parsed)}>{tr("Salvar limite", "Save limit")}</Button>
        {current > 0 && <Button variant="outline" disabled={busy} onClick={() => save(0)}>{tr("Tirar o limite", "Remove the limit")}</Button>}
      </div>
      {!valid && <p className="text-sm text-danger">{tr("Use um número inteiro de 0 a 10.000.000.", "Use a whole number from 0 to 10,000,000.")}</p>}
      {status?.error && <p className="text-sm text-warning">{status.error}</p>}
      {full.length > 0 && (
        <div className="space-y-2 rounded-xl border border-warning/40 bg-warning/10 p-3 text-sm">
          <p className="flex items-center gap-2 font-semibold text-warning"><AlertTriangle className="size-4" />
            {full.length === 1 ? tr("1 fila no limite", "1 queue at the limit") : tr(`${full.length} filas no limite`, `${full.length} queues at the limit`)}: {tr("as mensagens mais antigas estão sendo descartadas", "the oldest messages are being dropped")}
          </p>
          <ul className="space-y-0.5 font-mono text-xs">
            {full.slice(0, 10).map((q) => <li key={q.name}>{q.name} — {fmtNumber(q.messages)} {tr("mensagens", "messages")}</li>)}
          </ul>
          <p className="text-xs text-muted-foreground">{tr("Quem consome essas filas está parado ou lento. Confira o consumidor antes de aumentar o limite.", "The consumer of these queues is stopped or slow. Check the consumer before raising the limit.")}</p>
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
        <Button size="icon" variant="outline" title={tr("Copiar", "Copy")} onClick={async () => {
          await navigator.clipboard.writeText(value).catch(() => undefined);
          setCopied(true); setTimeout(() => setCopied(false), 1500);
        }}>{copied ? <Check className="size-4 text-success" /> : <Copy className="size-4" />}</Button>
      </div>
    </div>
  );
}
