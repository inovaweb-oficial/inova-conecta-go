// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useState } from "react";
import { BellRing, CheckCircle2, Loader2, Search, Send, XCircle } from "lucide-react";
import { api, numberOf, peek, type AlertChannel, type AlertSettings, type AlertStatus, type Instance, type TelegramChat } from "@/lib/api";
import { fmtDateTime, getLang, tr } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { Button, Field, Input, Panel, Select, Switch, useToast } from "@/components/ui";

export default function Alerts() {
  const [st, setSt] = useState<AlertStatus | null>(() => peek("/server/alerts"));
  const toast = useToast();
  const load = useCallback(() => api.alerts().then(setSt).catch((e) => toast(e.message, "error")), [toast]);
  useEffect(() => { load(); }, [load]);
  return (
    <div className="mx-auto max-w-6xl space-y-5 p-4 md:p-6">
      <div>
        <h1 className="flex items-center gap-2 text-2xl font-extrabold tracking-tight"><BellRing className="size-6 text-primary" />{tr("Alertas", "Alerts")}</h1>
        <p className="text-muted-foreground">{tr("Receba um aviso quando uma conexão cair e não voltar, quando a saúde de um número piorar ou quando um backup falhar.", "Get a message when a connection drops and does not come back, when a number's health gets worse or when a backup fails.")}</p>
      </div>
      {!st ? <div className="grid place-items-center py-16"><Loader2 className="size-6 animate-spin text-primary" /></div>
        : <Form key={JSON.stringify(st.settings)} st={st} onSaved={setSt} />}
    </div>
  );
}

function Form({ st, onSaved }: { st: AlertStatus; onSaved: (s: AlertStatus) => void }) {
  const [c, setC] = useState<AlertSettings>(st.settings);
  const [token, setToken] = useState("");
  const [password, setPassword] = useState("");
  const [to, setTo] = useState(st.settings.email.to.join(", "));
  const [chats, setChats] = useState<TelegramChat[] | null>(null);
  const [busy, setBusy] = useState("");
  const toast = useToast();
  const set = (p: Partial<AlertSettings>) => setC({ ...c, ...p });
  const tg = (p: Partial<AlertSettings["telegram"]>) => set({ telegram: { ...c.telegram, ...p } });
  const mail = (p: Partial<AlertSettings["email"]>) => set({ email: { ...c.email, ...p } });
  // As mensagens saem no idioma em que o painel está ao salvar.
  const body = () => ({ ...c, lang: getLang(), email: { ...c.email, to: to.split(/[\s,;]+/).filter(Boolean) }, telegramToken: token, emailPassword: password });

  const run = async (id: string, fn: () => Promise<void>) => {
    setBusy(id);
    try { await fn(); } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };
  const save = () => run("save", async () => { onSaved(await api.saveAlerts(body())); setToken(""); setPassword(""); toast(tr("Alertas salvos.", "Alerts saved.")); });
  const test = (channel: AlertChannel) => run(channel, async () => { await api.testAlert({ ...body(), channel }); toast(tr("Teste enviado. Confira se chegou.", "Test sent. Check that it arrived.")); });
  const find = () => run("chats", async () => {
    const l = await api.telegramChats(token);
    setChats(l);
    if (l.length === 1) tg({ chatId: l[0].id });
  });
  const testButton = (channel: AlertChannel) => (
    <Button size="sm" variant="outline" loading={busy === channel} onClick={() => test(channel)}><Send className="size-3.5" />{tr("Enviar teste", "Send test")}</Button>
  );

  return (
    <>
      <Panel className="p-2">
        <p className="px-3 pt-3 font-bold">{tr("Quando avisar", "When to alert")}</p>
        <p className="px-3 pb-2 text-xs text-muted-foreground">{tr("Saída do aparelho, bloqueio e sessão aberta em outro lugar avisam na hora. Desconectar por aqui ou pela API não avisa.", "Logged out, banned and session opened elsewhere alert immediately. Disconnecting here or through the API does not alert.")}</p>
        <div className="grid gap-3 px-3 py-2 sm:grid-cols-2">
          <Field label={tr("Minutos fora do ar até avisar", "Minutes offline before alerting")}><Input type="number" min={1} max={1440} value={c.waitMinutes} onChange={(e) => set({ waitMinutes: Number(e.target.value) })} /></Field>
          <Field label={tr("Nome deste servidor nas mensagens", "This server's name in the messages")}><Input maxLength={60} value={c.serverName} onChange={(e) => set({ serverName: e.target.value })} /></Field>
        </div>
        <Switch checked={c.recovered} onChange={(recovered) => set({ recovered })} label={tr("Avisar quando voltar", "Alert when it comes back")} hint={tr("Com o tempo que ficou fora.", "With how long it was offline.")} />
        <Switch checked={c.backups} onChange={(backups) => set({ backups })} label={tr("Avisar quando o backup falhar", "Alert when a backup fails")} />
        <Switch checked={c.health} onChange={(health) => set({ health })} label={tr("Avisar sobre a saúde do número", "Alert about number health")} hint={tr("Quando ficar amarela ou vermelha, e quando voltar ao normal.", "When it turns yellow or red, and when it is back to normal.")} />
      </Panel>

      <div className="grid items-start gap-5 lg:grid-cols-3">
        <Panel className="p-2">
          <Switch checked={c.telegram.enabled} onChange={(enabled) => tg({ enabled })} label="Telegram" hint={tr("Mensagem de um bot seu.", "Message from your own bot.")} />
          {c.telegram.enabled && (
            <div className="space-y-3 px-3 py-2">
              <ol className="list-decimal space-y-0.5 pl-4 text-xs text-muted-foreground">
                <li>{tr("No Telegram, fale com @BotFather e mande /newbot.", "On Telegram, talk to @BotFather and send /newbot.")}</li>
                <li>{tr("Cole aqui o token que ele entregar.", "Paste here the token it gives you.")}</li>
                <li>{tr("Mande um oi para o bot (ou ponha ele no grupo) e clique em Achar chat.", "Say hi to the bot (or add it to the group) and click Find chat.")}</li>
              </ol>
              <Field label={tr("Token do bot", "Bot token")}><Input type="password" autoComplete="new-password" placeholder={c.telegram.hasToken ? tr("Salvo. Digite só para trocar.", "Saved. Type only to replace.") : ""} value={token} onChange={(e) => setToken(e.target.value)} /></Field>
              <Field label={tr("ID do chat", "Chat ID")}>
                <div className="flex gap-2">
                  <Input value={c.telegram.chatId} onChange={(e) => tg({ chatId: e.target.value })} />
                  <Button type="button" variant="outline" className="flex-none whitespace-nowrap" loading={busy === "chats"} onClick={find}><Search className="size-3.5" />{tr("Achar chat", "Find chat")}</Button>
                </div>
              </Field>
              {chats && (chats.length === 0
                ? <p className="text-xs text-warning">{tr("Ninguém falou com o bot ainda. Mande uma mensagem para ele e tente de novo.", "Nobody talked to the bot yet. Send it a message and try again.")}</p>
                : <div className="flex flex-wrap gap-1.5">{chats.map((x) => (
                    <button key={x.id} type="button" onClick={() => tg({ chatId: x.id })} className={cn("rounded-full px-3 py-1 text-xs font-bold", x.id === c.telegram.chatId ? "bg-primary text-primary-foreground" : "bg-muted hover:bg-border")}>{x.title || x.id}</button>
                  ))}</div>)}
              {testButton("telegram")}
            </div>
          )}
          <LastSend on={st.settings.telegram.enabled} last={st.last.telegram} />
        </Panel>

        <Panel className="p-2">
          <Switch checked={c.email.enabled} onChange={(enabled) => mail({ enabled })} label={tr("E-mail", "E-mail")} hint={tr("Pelo seu servidor SMTP.", "Through your SMTP server.")} />
          {c.email.enabled && (
            <div className="space-y-3 px-3 py-2">
              <Field label={tr("Servidor SMTP", "SMTP server")}><Input placeholder="smtp.exemplo.com" value={c.email.host} onChange={(e) => mail({ host: e.target.value })} /></Field>
              <div className="grid grid-cols-2 gap-2">
                <Field label={tr("Segurança", "Security")}>
                  <Select value={c.email.security} onChange={(e) => { const security = e.target.value as AlertSettings["email"]["security"]; mail({ security, port: security === "tls" ? 465 : security === "starttls" ? 587 : 25 }); }}>
                    <option value="tls">SSL/TLS</option>
                    <option value="starttls">STARTTLS</option>
                    <option value="none">{tr("Nenhuma", "None")}</option>
                  </Select>
                </Field>
                <Field label={tr("Porta", "Port")}><Input type="number" value={c.email.port} onChange={(e) => mail({ port: Number(e.target.value) })} /></Field>
              </div>
              <Field label={tr("Usuário", "User")}><Input autoComplete="off" value={c.email.user} onChange={(e) => mail({ user: e.target.value, from: !c.email.from || c.email.from === c.email.user ? e.target.value : c.email.from })} /></Field>
              <Field label={tr("Senha", "Password")}><Input type="password" autoComplete="new-password" placeholder={c.email.hasPassword ? tr("Salva. Digite só para trocar.", "Saved. Type only to replace.") : ""} value={password} onChange={(e) => setPassword(e.target.value)} /></Field>
              <Field label={tr("Remetente", "Sender")}><Input placeholder="avisos@exemplo.com" value={c.email.from} onChange={(e) => mail({ from: e.target.value })} /></Field>
              <Field label={tr("Quem recebe (separe por vírgula)", "Recipients (comma-separated)")}><Input value={to} onChange={(e) => setTo(e.target.value)} /></Field>
              {testButton("email")}
            </div>
          )}
          <LastSend on={st.settings.email.enabled} last={st.last.email} />
        </Panel>

        <Panel className="p-2">
          <Switch checked={c.webhook.enabled} onChange={(enabled) => set({ webhook: { ...c.webhook, enabled } })} label="Webhook" hint={tr("Um POST em JSON. Aceita o link do Discord ou do Slack.", "A JSON POST. Accepts a Discord or Slack link.")} />
          {c.webhook.enabled && (
            <div className="space-y-3 px-3 py-2">
              <Field label={tr("Endereço", "Address")}><Input placeholder="https://" value={c.webhook.url} onChange={(e) => set({ webhook: { ...c.webhook, url: e.target.value } })} /></Field>
              {testButton("webhook")}
            </div>
          )}
          <LastSend on={st.settings.webhook.enabled} last={st.last.webhook} />
        </Panel>
      </div>

      <Muted value={c.muted} onChange={(muted) => set({ muted })} />

      {st.pending > 0 && <p className="text-sm text-warning">{tr(`${st.pending} aviso(s) esperando para sair. Tento de novo sozinho por 24 horas.`, `${st.pending} alert(s) waiting to be sent. Retried automatically for 24 hours.`)}</p>}
      <div className="sticky bottom-3 z-10 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border bg-card px-4 py-3 shadow-lg">
        <p className="min-w-0 flex-1 basis-64 text-xs text-muted-foreground">{tr("Se o servidor inteiro cair, ele não consegue avisar. Para isso, use um monitor externo no endereço /health.", "If the whole server goes down, it cannot alert. For that, use an external monitor on the /health address.")}</p>
        <Button variant="primary" loading={busy === "save"} onClick={save}>{tr("Salvar", "Save")}</Button>
      </div>
    </>
  );
}

function LastSend({ on, last }: { on: boolean; last?: { at: string; ok: boolean; error?: string } }) {
  if (!on || !last) return null;
  return (
    <p className={cn("flex items-start gap-1.5 px-3 pb-2 pt-1 text-xs", last.ok ? "text-success" : "text-danger")}>
      {last.ok ? <CheckCircle2 className="size-3.5 flex-none" /> : <XCircle className="size-3.5 flex-none" />}
      <span className="min-w-0 break-words">{last.ok ? tr("Último aviso saiu em", "Last alert sent on") : tr("Último aviso falhou em", "Last alert failed on")} {fmtDateTime(last.at)}{last.error ? `: ${last.error}` : ""}</span>
    </p>
  );
}

// Conexões que não avisam (número de teste, por exemplo).
function Muted({ value, onChange }: { value: string[]; onChange: (ids: string[]) => void }) {
  const [list, setList] = useState<Instance[]>(() => peek("/instances") || []);
  const [q, setQ] = useState("");
  useEffect(() => { api.list().then(setList).catch(() => undefined); }, []);
  const t = q.trim().toLowerCase();
  const shown = list.filter((i) => !t || `${i.name} ${i.tenant} ${numberOf(i)}`.toLowerCase().includes(t));
  const off = list.filter((i) => value.includes(i.id)).length;
  return (
    <Panel className="p-2">
      <div className="flex flex-wrap items-center justify-between gap-3 px-3 py-2">
        <div>
          <p className="font-bold">{tr("Conexões avisadas", "Connections with alerts")}</p>
          <p className="text-xs text-muted-foreground">{off ? tr(`${list.length - off} de ${list.length} avisam`, `${list.length - off} of ${list.length} alert`) : tr("Todas avisam, inclusive as novas. Desligue as que não quiser.", "All of them alert, including new ones. Turn off the ones you do not want.")}</p>
        </div>
        {list.length > 8 && <Input className="h-9 w-full sm:w-64" placeholder={tr("Buscar conexão", "Search connection")} value={q} onChange={(e) => setQ(e.target.value)} />}
      </div>
      <div className="grid max-h-72 overflow-y-auto sm:grid-cols-2">
        {shown.map((i) => (
          <div key={i.id} className="row-lazy">
            <Switch checked={!value.includes(i.id)} onChange={(on) => onChange(on ? value.filter((x) => x !== i.id) : [...value, i.id])} label={i.name} hint={numberOf(i) ? "+" + numberOf(i) : i.tenant || tr("sem número", "no number")} />
          </div>
        ))}
      </div>
    </Panel>
  );
}
