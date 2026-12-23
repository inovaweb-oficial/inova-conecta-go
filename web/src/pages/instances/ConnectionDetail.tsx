// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useState } from "react";
import { useLive } from "@/lib/live";
import {
  AlertTriangle, ArrowLeft, Building2, CalendarClock, FlaskConical, Gauge, HeartPulse, KeyRound, Loader2, LogOut, Pencil, Phone, Plug, QrCode, Radio,
  Save, Shield, SlidersHorizontal, Smartphone, Stethoscope, Trash2, Unplug, UserRound, Webhook,
} from "lucide-react";
import { api, EVENTS, healthOf, isOnline, numberOf, statusOf, type Instance, type Settings } from "@/lib/api";
import { cn } from "@/lib/utils";
import { fmtDateTime, tr } from "@/lib/i18n";
import { Badge, Button, Field, Input, SecretField, Select, Switch, Tabs, Textarea, useConfirm, useToast } from "@/components/ui";
import { BorderBeam } from "@/components/magicui/border-beam";
import ProxyFields, { emptyProxy, type ProxyForm } from "./ProxyFields";
import { CodePane, QRPane } from "./ConnectDialog";
import { TestPane } from "./TestPane";
import DiagnosticsSection from "./DiagnosticsSection";
import HealthSection from "./HealthSection";
import RenameDialog from "./RenameDialog";

type Section = "geral" | "saude" | "diagnostico" | "conectar" | "eventos" | "opcoes" | "proxy" | "testar" | "perigo";

export default function ConnectionDetail({ id, initial, onBack, onChanged, startConnect }: { id: string; initial?: Instance; onBack: () => void; onChanged: () => void; startConnect?: boolean }) {
  const [inst, setInst] = useState<Instance | null>(initial ?? null);
  const [section, setSection] = useState<Section>(startConnect ? "conectar" : "geral");
  const [renaming, setRenaming] = useState(false);
  const toast = useToast();

  const load = useCallback(async () => {
    try { setInst(await api.get(id)); } catch (e) { toast((e as Error).message, "error"); onBack(); }
  }, [id, onBack, toast]);

  // Abre com o que a lista já tem e confere no servidor em seguida (a tela é recriada a cada conexão: key={id}).
  useEffect(() => { load(); }, [id]); // eslint-disable-line react-hooks/exhaustive-deps
  // Tempo real: mudança nesta conexão (status, configuração) atualiza na hora.
  useLive(() => { api.get(id).then(setInst).catch(() => undefined); }, id);
  useEffect(() => {
    const t = setInterval(() => !document.hidden && api.get(id).then(setInst).catch(() => undefined), 15000);
    return () => clearInterval(t);
  }, [id]);

  // Conectou enquanto o QR estava aberto: volta para a visão geral.
  useEffect(() => {
    if (inst && isOnline(inst) && section === "conectar") {
      toast(tr(`"${inst.name}" conectada${numberOf(inst) ? ` (+${numberOf(inst)})` : ""}.`, `"${inst.name}" connected${numberOf(inst) ? ` (+${numberOf(inst)})` : ""}.`));
      setSection("geral");
      onChanged();
    }
  }, [inst, section, toast, onChanged]);

  if (!inst) return <div className="grid h-full place-items-center"><Loader2 className="size-6 animate-spin text-primary" /></div>;

  const online = isOnline(inst);
  const st = statusOf(inst);
  const sections: { value: Section; label: string; icon: React.ReactNode }[] = [
    { value: "geral", label: tr("Visão geral", "Overview"), icon: <Gauge className="size-4" /> },
    { value: "saude", label: tr("Saúde do número", "Number health"), icon: <HeartPulse className={cn("size-4", inst.health && healthOf(inst.health).icon)} /> },
    { value: "diagnostico", label: tr("Diagnóstico", "Diagnostics"), icon: <Stethoscope className="size-4" /> },
    ...(!online ? [{ value: "conectar" as Section, label: tr("Conectar", "Connect"), icon: <QrCode className="size-4" /> }] : []),
    { value: "eventos", label: tr("Eventos", "Events"), icon: <Webhook className="size-4" /> },
    { value: "opcoes", label: tr("Opções", "Options"), icon: <SlidersHorizontal className="size-4" /> },
    { value: "proxy", label: "Proxy", icon: <Shield className="size-4" /> },
    ...(online ? [{ value: "testar" as Section, label: tr("Testar", "Test"), icon: <FlaskConical className="size-4" /> }] : []),
    { value: "perigo", label: tr("Zona de perigo", "Danger zone"), icon: <AlertTriangle className="size-4" /> },
  ];
  const refreshAll = (i?: Instance) => { if (i) setInst(i); else load(); onChanged(); };

  return (
    <div className="flex h-full flex-col">
      {/* cabeçalho da conexão */}
      <div className="relative overflow-hidden border-b border-border bg-gradient-to-br from-primary/10 via-card to-accent/10 px-4 pb-3 pt-4 md:px-6">
        {online && <BorderBeam size={160} duration={12} colorFrom="#10b981" colorTo="#8b5cf6" />}
        <button onClick={onBack} className="mb-3 flex items-center gap-1 text-sm font-semibold text-muted-foreground hover:text-foreground lg:hidden">
          <ArrowLeft className="size-4" />{tr("Conexões", "Connections")}
        </button>
        <div className="flex flex-wrap items-center gap-4">
          <div className="relative">
            <div className={cn("grid size-12 place-items-center rounded-2xl text-lg font-extrabold text-white shadow-xl",
              online ? "bg-gradient-to-br from-emerald-500 to-teal-500" : "bg-gradient-to-br from-primary to-accent")}>
              {inst.name.slice(0, 2).toUpperCase()}
            </div>
            <span className={cn("absolute -bottom-1 -right-1 size-5 rounded-full border-4 border-card",
              online ? "bg-success" : st.tone === "warning" ? "bg-warning" : st.tone === "danger" ? "bg-danger" : "bg-muted-foreground")} />
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="truncate text-xl font-extrabold">{inst.name}</h2>
              <button type="button" onClick={() => setRenaming(true)} title={tr("Renomear conexão", "Rename connection")} aria-label={tr("Renomear conexão", "Rename connection")}
                className="grid size-7 place-items-center rounded-lg text-muted-foreground transition hover:bg-muted hover:text-foreground">
                <Pencil className="size-3.5" />
              </button>
              <Badge tone={st.tone} pulse={online}>{st.label}</Badge>
            </div>
            <p className="text-sm text-muted-foreground">
              {[numberOf(inst) && "+" + numberOf(inst), inst.profileName, inst.tenant].filter(Boolean).join("  ·  ") || tr("ainda não pareada", "not paired yet")}
            </p>
          </div>
          <PrimaryAction inst={inst} onConnect={() => setSection("conectar")} onChanged={refreshAll} />
        </div>
        <div className="mt-4">
          <Tabs value={section} onChange={setSection} items={sections} />
        </div>
      </div>
      <RenameDialog inst={inst} open={renaming} onClose={() => setRenaming(false)} onSaved={refreshAll} />

      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-5 md:px-6">
          <div key={section} className="enter max-w-5xl">
            {section === "geral" && <Overview inst={inst} onChanged={refreshAll} />}
            {section === "saude" && <HealthSection inst={inst} />}
            {section === "diagnostico" && <DiagnosticsSection inst={inst} onChanged={() => refreshAll()} />}
            {section === "conectar" && <ConnectSection inst={inst} />}
            {section === "eventos" && <EventsSection inst={inst} onSaved={refreshAll} />}
            {section === "opcoes" && <OptionsSection inst={inst} onSaved={refreshAll} />}
            {section === "proxy" && <ProxySection inst={inst} onSaved={refreshAll} />}
            {section === "testar" && <TestPane inst={inst} />}
            {section === "perigo" && <DangerSection inst={inst} onChanged={refreshAll} onDeleted={() => { onChanged(); onBack(); }} />}
          </div>
      </div>
    </div>
  );
}

function PrimaryAction({ inst, onConnect, onChanged }: { inst: Instance; onConnect: () => void; onChanged: (i?: Instance) => void }) {
  const confirm = useConfirm();
  const toast = useToast();
  if (isOnline(inst)) {
    return (
      <Button variant="outline" onClick={async () => {
        if (!(await confirm({ title: tr("Desconectar", "Disconnect"), message: tr("A sessão fica guardada e dá para conectar de novo sem QR.", "The session is kept and you can connect again without a QR."), confirmText: tr("Desconectar", "Disconnect"), danger: false }))) return;
        try { await api.disconnect(inst.id); toast(tr("Desconectada.", "Disconnected.")); onChanged(); } catch (e) { toast((e as Error).message, "error"); }
      }}><Unplug className="size-4" />{tr("Desconectar", "Disconnect")}</Button>
    );
  }
  return <Button variant="primary" onClick={onConnect}><Plug className="size-4" />{tr("Conectar", "Connect")}</Button>;
}

function Tile({ icon, label, children }: { icon: React.ReactNode; label: string; children: React.ReactNode }) {
  return (
    <div className="rounded-2xl border border-border bg-card p-4">
      <p className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">{icon}{label}</p>
      <div className="mt-1.5 truncate font-semibold">{children}</div>
    </div>
  );
}

function Overview({ inst, onChanged }: { inst: Instance; onChanged: (i?: Instance) => void }) {
  const confirm = useConfirm();
  const toast = useToast();
  const s = inst.settings;
  const events = s.events?.includes("ALL") ? tr("todos", "all") : s.events?.length ? tr(`${s.events.length} tipos`, `${s.events.length} types`) : tr("padrão", "default");
  return (
    <div className="space-y-6">
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        <Tile icon={<Phone className="size-3.5" />} label={tr("Número", "Number")}>{numberOf(inst) ? "+" + numberOf(inst) : "—"}</Tile>
        <Tile icon={<UserRound className="size-3.5" />} label={tr("Perfil", "Profile")}>{inst.profileName || "—"}</Tile>
        <Tile icon={<Building2 className="size-3.5" />} label={tr("Empresa", "Tenant")}>{inst.tenant || "—"}</Tile>
        <Tile icon={<Webhook className="size-3.5" />} label="Webhook">{s.webhookUrl ? <span className="text-sm">{s.webhookUrl}</span> : tr("desligado", "off")}</Tile>
        <Tile icon={<Radio className="size-3.5" />} label={tr("RabbitMQ · eventos", "RabbitMQ · events")}>{s.rabbitmq ? tr("ligado", "on") : tr("desligado", "off")} · {events}</Tile>
        <Tile icon={<CalendarClock className="size-3.5" />} label={tr("Criada em", "Created at")}>{fmtDateTime(inst.createdAt)}</Tile>
      </div>
      <div className="rounded-2xl border border-border bg-card p-5">
        <p className="mb-3 flex items-center gap-2 font-bold"><KeyRound className="size-4 text-primary" />{tr("Chave da conexão", "Connection key")}</p>
        <SecretField load={() => api.token(inst.id)} />
        <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
          <p className="text-xs text-muted-foreground">{tr(<>Vai no cabeçalho <code>apikey</code> e dá acesso só a esta conexão.</>, <>Goes in the <code>apikey</code> header and gives access to this connection only.</>)}</p>
          <Button size="sm" variant="outline" onClick={async () => {
            if (!(await confirm({ title: tr("Gerar nova chave", "Generate new key"), message: tr("A chave atual deixa de valer na hora. Quem usa a chave antiga precisa receber a nova.", "The current key stops working right away. Whoever uses the old key needs the new one."), confirmText: tr("Gerar nova", "Generate") }))) return;
            try { const t = await api.rotateToken(inst.id); await navigator.clipboard.writeText(t).catch(() => undefined); toast(tr("Nova chave gerada e copiada.", "New key generated and copied.")); onChanged(); }
            catch (e) { toast((e as Error).message, "error"); }
          }}>{tr("Gerar nova chave", "Generate new key")}</Button>
        </div>
      </div>
      <p className="font-mono text-xs text-muted-foreground">ID {inst.id}</p>
    </div>
  );
}

function ConnectSection({ inst }: { inst: Instance }) {
  const [mode, setMode] = useState<"qr" | "code">("qr");
  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1fr)_260px]">
      <div className="space-y-4">
        <Tabs value={mode} onChange={setMode} items={[
          { value: "qr", label: "QR code", icon: <QrCode className="size-4" /> },
          { value: "code", label: tr("Código de pareamento", "Pairing code"), icon: <Smartphone className="size-4" /> },
        ]} />
        {mode === "qr" ? <QRPane inst={inst} /> : <CodePane inst={inst} />}
      </div>
      <div className="h-fit rounded-2xl border border-border bg-muted/40 p-4 text-sm">
        <p className="font-bold">{tr("Como funciona", "How it works")}</p>
        <ul className="mt-2 list-disc space-y-1.5 pl-4 text-muted-foreground">
          <li>{tr(<>São gerados no máximo <b>4 QR codes</b>; se nenhum for lido, a conexão para e é só pedir de novo.</>, <>At most <b>4 QR codes</b> are generated; if none is scanned, the connection stops and you just ask again.</>)}</li>
          <li>{tr("Esta tela volta sozinha para a visão geral quando a conexão abre.", "This screen goes back to the overview on its own when the connection opens.")}</li>
          <li>{tr("O código de pareamento serve quando a câmera não lê o QR.", "Use the pairing code when the camera cannot read the QR.")}</li>
        </ul>
      </div>
    </div>
  );
}

function SaveBar({ busy, onSave, label }: { busy: boolean; onSave: () => void; label: string }) {
  return (
    <div className="sticky bottom-0 -mx-1 mt-6 flex justify-end bg-gradient-to-t from-background via-background/90 to-transparent px-1 pb-1 pt-6">
      <Button variant="primary" loading={busy} onClick={onSave}><Save className="size-4" />{label}</Button>
    </div>
  );
}

function EventsSection({ inst, onSaved }: { inst: Instance; onSaved: (i: Instance) => void }) {
  const [tenant, setTenant] = useState(inst.tenant || "");
  const [webhookUrl, setWebhookUrl] = useState(inst.settings.webhookUrl || "");
  const [events, setEvents] = useState<string[]>(inst.settings.events || []);
  const [rabbitmq, setRabbitmq] = useState(!!inst.settings.rabbitmq);
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const all = events.includes("ALL");
  const toggle = (c: string) => setEvents(events.includes(c) ? events.filter((e) => e !== c) : [...events, c]);
  const save = async () => {
    setBusy(true);
    try { onSaved(await api.settings(inst.id, { ...inst.settings, tenant, webhookUrl, events, rabbitmq })); toast(tr("Eventos salvos.", "Events saved.")); }
    catch (e) { toast((e as Error).message, "error"); } finally { setBusy(false); }
  };
  return (
    <div className="space-y-6">
      <div className="grid gap-4 md:grid-cols-2">
        <Field label={tr("URL do webhook", "Webhook URL")} hint={tr("POST em JSON a cada evento. Vazio: sem webhook.", "JSON POST on every event. Empty: no webhook.")}>
          <Input type="url" value={webhookUrl} onChange={(e) => setWebhookUrl(e.target.value)} placeholder={tr("https://meu-sistema.exemplo/webhook", "https://my-system.example/webhook")} />
        </Field>
        <Field label="RabbitMQ" hint={tr("Os mesmos eventos em filas (exige AMQP_URL).", "The same events in queues (requires AMQP_URL).")}>
          <Select value={rabbitmq ? "on" : "off"} onChange={(e) => setRabbitmq(e.target.value === "on")}>
            <option value="on">{tr("Ligado", "On")}</option>
            <option value="off">{tr("Desligado", "Off")}</option>
          </Select>
        </Field>
        <Field label={tr("Empresa", "Tenant")} hint={tr("Vai em todo evento (tenant).", "Sent in every event (tenant).")} className="md:col-span-2">
          <Input maxLength={64} value={tenant} onChange={(e) => setTenant(e.target.value)} />
        </Field>
      </div>
      <div>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <p className="font-bold">{tr("O que enviar", "What to send")} <span className="text-sm font-normal text-muted-foreground">— {tr("nada marcado = padrão", "nothing selected = default")}</span></p>
          <Button size="sm" variant={all ? "primary" : "outline"} onClick={() => setEvents(all ? [] : ["ALL"])}>{all ? tr("Todos os eventos ✓", "All events ✓") : tr("Marcar todos", "Select all")}</Button>
        </div>
        <p className="mb-3 text-sm text-muted-foreground">
          {tr("Sem nada marcado, vão os do padrão: mensagens recebidas, recibos, conexão, QR code e foto de perfil.", "With nothing selected, the default set is sent: received messages, receipts, connection, QR code and profile picture.")}
        </p>
        <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
          {EVENTS().map(([code, label, desc]) => {
            const on = all || events.includes(code);
            return (
              <button key={code} type="button" disabled={all} onClick={() => toggle(code)} title={code} aria-pressed={on}
                className={cn("rounded-xl border p-3 text-left transition disabled:cursor-default",
                  on ? "border-primary bg-primary/10" : "border-border hover:border-primary/40")}>
                <span className={cn("block text-sm font-semibold", on ? "text-primary" : "text-foreground")}>{on ? "✓ " : ""}{label}</span>
                <span className="mt-1 block text-xs leading-snug text-muted-foreground">{desc}</span>
              </button>
            );
          })}
        </div>
      </div>
      <SaveBar busy={busy} onSave={save} label={tr("Salvar eventos", "Save events")} />
    </div>
  );
}

function OptionsSection({ inst, onSaved }: { inst: Instance; onSaved: (i: Instance) => void }) {
  const [s, setS] = useState<Settings>({ ...inst.settings });
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const set = <K extends keyof Settings>(k: K, v: Settings[K]) => setS({ ...s, [k]: v });
  const save = async () => {
    setBusy(true);
    try { onSaved(await api.settings(inst.id, { ...s, tenant: inst.tenant })); toast(tr("Opções salvas.", "Options saved.")); }
    catch (e) { toast((e as Error).message, "error"); } finally { setBusy(false); }
  };
  return (
    <div className="space-y-1 rounded-2xl border border-border bg-card p-2">
      <Switch checked={s.alwaysOnline} onChange={(v) => set("alwaysOnline", v)} label={tr("Sempre online", "Always online")} hint={tr("Aparece como online ao conectar.", "Shows as online when connected.")} />
      <Switch checked={s.rejectCall} onChange={(v) => set("rejectCall", v)} label={tr("Rejeitar chamadas", "Reject calls")} hint={tr("Recusa ligações de voz e vídeo.", "Rejects voice and video calls.")} />
      {s.rejectCall && (
        <div className="px-3 pb-2">
          <Field label={tr("Mensagem para quem ligou (opcional)", "Message to the caller (optional)")}>
            <Textarea value={s.msgRejectCall} onChange={(e) => set("msgRejectCall", e.target.value)} placeholder={tr("Ex.: Não atendemos ligações por aqui.", "E.g.: We do not take calls here.")} />
          </Field>
        </div>
      )}
      <Switch checked={s.readMessages} onChange={(v) => set("readMessages", v)} label={tr("Marcar como lidas", "Mark as read")} hint={tr("Marca como lidas as mensagens recebidas.", "Marks received messages as read.")} />
      <Switch checked={s.ignoreGroups} onChange={(v) => set("ignoreGroups", v)} label={tr("Ignorar grupos", "Ignore groups")} hint={tr("Não envia eventos de grupos.", "Does not send group events.")} />
      <Switch checked={s.ignoreStatus} onChange={(v) => set("ignoreStatus", v)} label={tr("Ignorar status", "Ignore status")} hint={tr("Não envia os stories dos contatos. As visualizações dos seus continuam chegando.", "Does not send your contacts' stories. Views of your own still arrive.")} />
      <div className="px-2"><SaveBar busy={busy} onSave={save} label={tr("Salvar opções", "Save options")} /></div>
    </div>
  );
}

function ProxySection({ inst, onSaved }: { inst: Instance; onSaved: (i: Instance) => void }) {
  const [proxy, setProxy] = useState<ProxyForm>(emptyProxy(inst.proxy));
  const [busy, setBusy] = useState("");
  const toast = useToast();
  const run = async (what: string, body: Partial<ProxyForm>) => {
    setBusy(what);
    try { const i = await api.proxy(inst.id, body); onSaved(i); setProxy(emptyProxy(i.proxy)); toast(what === "rm" ? tr("Proxy removido.", "Proxy removed.") : tr("Proxy salvo.", "Proxy saved.")); }
    catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };
  return (
    <div className="space-y-4">
      <div className="rounded-2xl bg-muted/50 px-4 py-3 text-sm">
        {inst.proxy ? <>{tr("Em uso:", "In use:")} <span className="font-mono">{inst.proxy.protocol}://{inst.proxy.host}:{inst.proxy.port}</span></> : tr("Sem proxy: a conexão sai direto pela rede do servidor.", "No proxy: the connection goes straight through the server's network.")}
        <span className="block text-xs text-muted-foreground">{tr("Vale a partir da próxima conexão.", "Takes effect from the next connection.")}</span>
      </div>
      <ProxyFields value={proxy} onChange={setProxy} hasPassword={inst.proxy?.hasPassword} />
      <div className="flex justify-end gap-2">
        {inst.proxy && <Button loading={busy === "rm"} onClick={() => run("rm", { host: "" })}>{tr("Remover proxy", "Remove proxy")}</Button>}
        <Button variant="primary" loading={busy === "save"} onClick={() => run("save", proxy)}><Save className="size-4" />{tr("Salvar proxy", "Save proxy")}</Button>
      </div>
    </div>
  );
}

function DangerSection({ inst, onChanged, onDeleted }: { inst: Instance; onChanged: () => void; onDeleted: () => void }) {
  const confirm = useConfirm();
  const toast = useToast();
  const items = [
    { icon: <Unplug className="size-5" />, title: tr("Desconectar", "Disconnect"), text: tr("A sessão fica guardada e dá para conectar de novo sem QR.", "The session is kept and you can connect again without a QR."), danger: false,
      run: async () => { await api.disconnect(inst.id); toast(tr("Desconectada.", "Disconnected.")); onChanged(); } },
    { icon: <LogOut className="size-5" />, title: tr("Sair do aparelho", "Log out of the device"), text: tr("Desconecta este aparelho do celular e apaga a sessão. Para voltar, é preciso parear de novo.", "Unlinks this device from the phone and deletes the session. To come back, you must pair again."), danger: true,
      run: async () => { await api.logout(inst.id); toast(tr("Saiu do aparelho.", "Logged out of the device.")); onChanged(); } },
    { icon: <Trash2 className="size-5" />, title: tr("Apagar conexão", "Delete connection"), text: tr("Sai do aparelho e apaga a conexão, a chave e as filas dela no RabbitMQ (com o que estiver nelas). Não dá para desfazer.", "Logs out of the device and deletes the connection, its key and its RabbitMQ queues (with whatever is in them). This cannot be undone."), danger: true,
      run: async () => { await api.remove(inst.id); toast(tr("Conexão apagada.", "Connection deleted.")); onDeleted(); } },
  ];
  return (
    <div className="divide-y divide-danger/20 overflow-hidden rounded-2xl border border-danger/30">
      {items.map((a) => (
        <div key={a.title} className="flex flex-wrap items-center gap-4 bg-danger/[0.03] p-4">
          <div className="grid size-10 flex-none place-items-center rounded-xl bg-danger/10 text-danger">{a.icon}</div>
          <div className="min-w-0 flex-1">
            <p className="font-semibold">{a.title}</p>
            <p className="text-xs text-muted-foreground">{a.text}</p>
          </div>
          <Button variant={a.danger ? "danger" : "outline"} onClick={async () => {
            if (!(await confirm({ title: a.title, message: a.text, confirmText: a.title, danger: a.danger }))) return;
            try { await a.run(); } catch (e) { toast((e as Error).message, "error"); }
          }}>{a.title}</Button>
        </div>
      ))}
    </div>
  );
}
