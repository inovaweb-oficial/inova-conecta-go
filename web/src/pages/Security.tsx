// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Segurança: limite de tentativas com chave errada. Regras (quantas tentativas
// e por quanto tempo bloqueia), IPs que nunca são bloqueados e a lista de IPs
// bloqueados agora, com o botão de desbloquear (ex.: o próprio sistema errou a chave).
import { useCallback, useEffect, useState } from "react";
import { Ban, Loader2, LockOpen, Plus, RefreshCw, ShieldCheck, ShieldOff } from "lucide-react";
import { peek, request } from "@/lib/api";
import { fmtDateTime, tr } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { Badge, Button, Field, Input, Panel, Textarea, useConfirm, useToast } from "@/components/ui";
import { BlurFade } from "@/components/magicui/blur-fade";

type Settings = { maxFailures: number; blockSeconds: number; allowIPs: string[] };
type Block = { ip: string; since: string; until: string; failures: number; lastPath: string };
type Outbound = { enabled: boolean; allowNetworks: string[] };
type View = { settings: Settings; blocked: Block[]; clientIp: string; trustedProxies: boolean; windowSeconds: number; outbound: Outbound };

const PRESETS = [2, 10, 15, 60]; // minutos

export default function Security() {
  const [v, setV] = useState<View | null>(() => peek("/server/security"));
  const [max, setMax] = useState("10");
  const [minutes, setMinutes] = useState("15");
  const [allow, setAllow] = useState("");
  const [outAllow, setOutAllow] = useState("");
  const [busy, setBusy] = useState("");
  const toast = useToast();
  const confirm = useConfirm();

  const fill = (view: View) => {
    setV(view);
    setMax(String(view.settings.maxFailures));
    setMinutes(String(Math.round(view.settings.blockSeconds / 60)));
    setAllow(view.settings.allowIPs.join("\n"));
    setOutAllow((view.outbound?.allowNetworks || []).join("\n"));
  };
  const reload = useCallback(() => request<View>("GET", "/server/security").then(setV).catch((e) => toast(e.message, "error")), [toast]);
  useEffect(() => {
    const known = peek<View>("/server/security");
    if (known) fill(known);
    request<View>("GET", "/server/security").then(fill).catch((e) => toast(e.message, "error"));
    const t = setInterval(() => !document.hidden && reload(), 10000);
    return () => clearInterval(t);
  }, [reload, toast]);

  const ips = () => allow.split(/[\s,;]+/).map((s) => s.trim()).filter(Boolean);
  const save = async (extraIPs?: string[]) => {
    const body = { maxFailures: Number(max), blockSeconds: Math.round(Number(minutes) * 60), allowIPs: extraIPs ?? ips() };
    setBusy("save");
    try {
      fill(await request<View>("PUT", "/server/security", body));
      toast(tr("Regras de segurança salvas.", "Security rules saved."));
    } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };
  // Bloqueio de endereços internos (SSRF): ligar/desligar e redes liberadas.
  const saveOutbound = async (enabled: boolean) => {
    if (!enabled && v?.outbound.enabled && !(await confirm({
      title: tr("Desligar a proteção", "Turn protection off"),
      message: tr("Sem a proteção, quem tem uma chave pode fazer o servidor buscar endereços da rede interna (ex.: dados da nuvem, painéis internos) e mandar o conteúdo como mensagem. Em produção, o recomendado é deixar ligada.", "Without protection, anyone with a key can make the server fetch internal network addresses (e.g. cloud metadata, internal dashboards) and send the content as a message. In production, keeping it on is recommended."),
      confirmText: tr("Desligar", "Turn off"), danger: true,
    }))) return;
    setBusy("out");
    try {
      fill(await request<View>("PUT", "/server/security", { outboundEnabled: enabled, outboundAllow: outAllow.split(/[\s,;]+/).map((s) => s.trim()).filter(Boolean) }));
      toast(tr("Proteção de endereços internos salva.", "Internal address protection saved."));
    } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };

  const unblock = async (ip: string) => {
    if (!(await confirm({ title: tr("Desbloquear IP", "Unblock IP"), message: tr(`O IP ${ip} volta a poder chamar a API na hora.`, `IP ${ip} can call the API again right away.`), confirmText: tr("Desbloquear", "Unblock"), danger: false }))) return;
    setBusy("ub-" + ip);
    try {
      await request("DELETE", `/server/security/blocked/${encodeURIComponent(ip)}`);
      toast(tr(`IP ${ip} desbloqueado.`, `IP ${ip} unblocked.`));
      await reload();
    } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  };

  if (!v) return <div className="grid h-full place-items-center"><Loader2 className="size-6 animate-spin text-primary" /></div>;

  const maxN = Number(max);
  const minN = Number(minutes);
  const valid = Number.isInteger(maxN) && maxN >= 0 && maxN <= 1000 && Number.isFinite(minN) && minN >= 1 && minN <= 10080;
  const off = v.settings.maxFailures === 0;
  const myIPAllowed = v.settings.allowIPs.includes(v.clientIp);

  return (
    <div className="mx-auto max-w-6xl space-y-5 p-4 md:p-6">
      <BlurFade inView>
        <h1 className="flex items-center gap-2 text-2xl font-extrabold tracking-tight"><ShieldCheck className="size-6 text-primary" />{tr("Segurança", "Security")}</h1>
        <p className="text-muted-foreground">{tr("Limite de tentativas com chave errada: depois de muitas chaves inválidas seguidas, o IP fica bloqueado por um tempo. Muda na hora, sem reiniciar.", "Failed-attempt limit: after too many invalid keys in a row, the IP is blocked for a while. Takes effect immediately, without a restart.")}</p>
      </BlurFade>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="min-w-0 space-y-5">
          <Panel className="space-y-4 p-5">
            <div className="flex flex-wrap items-center gap-3">
              <p className="flex flex-1 items-center gap-2 font-bold"><Ban className="size-4 text-primary" />{tr("IPs bloqueados agora", "IPs blocked now")}</p>
              <Badge tone={v.blocked.length ? "danger" : "success"}>{v.blocked.length ? tr(`${v.blocked.length} bloqueado(s)`, `${v.blocked.length} blocked`) : tr("nenhum", "none")}</Badge>
              <Button size="sm" variant="ghost" onClick={reload}><RefreshCw className="size-3.5" />{tr("Atualizar", "Refresh")}</Button>
            </div>
            {v.blocked.length === 0 ? (
              <p className="text-sm text-muted-foreground">{tr("Nenhum IP bloqueado. Se o seu sistema errar a chave várias vezes, ele aparece aqui e dá para desbloquear.", "No blocked IPs. If your system gets the key wrong several times, it shows up here and you can unblock it.")}</p>
            ) : (
              <div className="overflow-auto rounded-xl border border-border">
                <table className="w-full text-sm">
                  <thead className="bg-muted text-left text-xs text-muted-foreground">
                    <tr><th className="px-3 py-2">IP</th><th className="px-3 py-2">{tr("Motivo", "Reason")}</th><th className="px-3 py-2">{tr("Bloqueado", "Blocked")}</th><th className="px-3 py-2" /></tr>
                  </thead>
                  <tbody>
                    {v.blocked.map((b) => (
                      <tr key={b.ip} className="border-t border-border align-middle">
                        <td className="px-3 py-2 font-mono font-semibold">{b.ip}{b.ip === v.clientIp && <span className="ml-2 rounded bg-warning/15 px-1.5 text-[10px] font-bold text-warning">{tr("seu IP", "your IP")}</span>}</td>
                        <td className="min-w-[11rem] px-3 py-2 text-muted-foreground">{tr(`${b.failures} chaves erradas em 1 min`, `${b.failures} wrong keys in 1 min`)}<span className="block font-mono text-[11px]">{b.lastPath}</span></td>
                        <td className="whitespace-nowrap px-3 py-2 text-xs tabular-nums">
                          <span className="block text-muted-foreground">{tr("desde", "since")} {fmtDateTime(b.since)}</span>
                          <span className="block font-semibold">{tr("até", "until")} {fmtDateTime(b.until)}</span>
                        </td>
                        <td className="px-3 py-2 text-right">
                          <Button size="sm" variant="outline" loading={busy === "ub-" + b.ip} onClick={() => unblock(b.ip)}><LockOpen className="size-3.5" />{tr("Desbloquear", "Unblock")}</Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            <p className="text-xs text-muted-foreground">{tr("Os bloqueios ficam em memória: reiniciar o serviço também desbloqueia todos.", "Blocks are kept in memory: restarting the service also unblocks everyone.")}</p>
          </Panel>

          <Panel className="space-y-4 p-5">
            <div className="flex flex-wrap items-center gap-3">
              <p className="flex flex-1 items-center gap-2 font-bold"><ShieldCheck className="size-4 text-primary" />{tr("Regra de bloqueio", "Blocking rule")}</p>
              <Badge tone={off ? "muted" : "success"}>{off ? tr("desligado", "off") : tr(`${v.settings.maxFailures} erros → ${Math.round(v.settings.blockSeconds / 60)} min`, `${v.settings.maxFailures} errors → ${Math.round(v.settings.blockSeconds / 60)} min`)}</Badge>
            </div>
            <div className="grid gap-4 md:grid-cols-2">
              <Field label={tr("Tentativas erradas em 1 minuto", "Wrong attempts in 1 minute")} hint={tr("Ao chegar nesse número, o IP é bloqueado. 0 desliga o bloqueio.", "When it reaches this number, the IP is blocked. 0 turns blocking off.")}>
                <Input type="number" min={0} max={1000} value={max} onChange={(e) => setMax(e.target.value)} />
              </Field>
              <Field label={tr("Tempo de bloqueio (minutos)", "Block time (minutes)")} hint={tr("De 1 minuto a 7 dias (10080).", "From 1 minute to 7 days (10080).")}>
                <Input type="number" min={1} max={10080} value={minutes} onChange={(e) => setMinutes(e.target.value)} />
              </Field>
            </div>
            <div className="flex flex-wrap gap-2">
              {PRESETS.map((m) => (
                <button key={m} type="button" onClick={() => setMinutes(String(m))}
                  className={cn("rounded-full px-3 py-1 text-xs font-bold transition", Number(minutes) === m ? "bg-foreground text-background" : "bg-muted text-muted-foreground hover:text-foreground")}>
                  {m === 60 ? tr("1 hora", "1 hour") : `${m} min`}
                </button>
              ))}
            </div>
            <Field label={tr("IPs que nunca são bloqueados", "IPs that are never blocked")} hint={tr("Um por linha: IP ou rede (CIDR), ex.: o servidor do seu sistema. Liberar um IP bloqueado solta ele na hora.", "One per line: IP or network (CIDR), e.g. your system's server. Allowing a blocked IP releases it right away.")}>
              <Textarea value={allow} onChange={(e) => setAllow(e.target.value)} placeholder={"10.0.0.12\n203.0.113.0/24"} className="font-mono text-xs" />
            </Field>
            {!valid && <p className="text-sm text-danger">{tr("Tentativas: 0 a 1000. Tempo: 1 a 10080 minutos.", "Attempts: 0 to 1000. Time: 1 to 10080 minutes.")}</p>}
            <div className="flex justify-end">
              <Button variant="primary" loading={busy === "save"} disabled={!valid} onClick={() => save()}>{tr("Salvar regras", "Save rules")}</Button>
            </div>
          </Panel>

          <Panel className={cn("space-y-4 p-5", !v.outbound.enabled && "border-warning/50")}>
            <div className="flex flex-wrap items-center gap-3">
              <p className="flex flex-1 items-center gap-2 font-bold"><ShieldOff className="size-4 text-primary" />{tr("Endereços internos (SSRF)", "Internal addresses (SSRF)")}</p>
              <Badge tone={v.outbound.enabled ? "success" : "warning"}>{v.outbound.enabled ? tr("protegido", "protected") : tr("desligada", "off")}</Badge>
            </div>
            <p className="text-sm text-muted-foreground">
              {tr("Ligada, a proteção impede que mídia por URL, prévia de link, foto de perfil e webhook cheguem à rede interna (localhost, redes privadas, dados da nuvem). Libere abaixo só o que for de confiança, como o sistema que recebe o webhook.", "When on, the protection keeps media by URL, link preview, profile picture and webhook from reaching the internal network (localhost, private networks, cloud metadata). Allow below only what is trusted, like the system that receives the webhook.")}
            </p>
            {!v.outbound.enabled && (
              <p className="rounded-xl bg-warning/10 px-3 py-2 text-sm font-semibold text-warning">
                {tr("Proteção desligada (o padrão de uma instalação nova): o serviço chama qualquer endereço, inclusive da rede interna. Em produção, libere os IPs de confiança abaixo e ligue a proteção.", "Protection off (the default of a new installation): the service calls any address, including the internal network. In production, allow the trusted IPs below and turn the protection on.")}
              </p>
            )}
            <Field label={tr("IPs ou redes internas liberados", "Allowed internal IPs or networks")} hint={tr("Um por linha (ex.: 10.0.0.12 ou 172.18.0.0/16). Vale na hora, sem reiniciar.", "One per line (e.g. 10.0.0.12 or 172.18.0.0/16). Takes effect immediately, without a restart.")}>
              <Textarea value={outAllow} onChange={(e) => setOutAllow(e.target.value)} placeholder={"10.0.0.12\n172.18.0.0/16"} className="font-mono text-xs" />
            </Field>
            <div className="flex flex-wrap justify-end gap-2">
              {v.outbound.enabled
                ? <Button variant="outline" disabled={!!busy} onClick={() => saveOutbound(false)}>{tr("Desligar a proteção", "Turn protection off")}</Button>
                : <Button variant="outline" disabled={!!busy} onClick={() => saveOutbound(true)}>{tr("Ligar a proteção", "Turn protection on")}</Button>}
              <Button variant="primary" loading={busy === "out"} onClick={() => saveOutbound(v.outbound.enabled)}>{tr("Salvar redes liberadas", "Save allowed networks")}</Button>
            </div>
          </Panel>
        </div>

        <div className="min-w-0 space-y-5">
          <Panel className="space-y-3 p-5 text-sm">
            <p className="font-bold">{tr("Seu IP, visto pelo servidor", "Your IP, as seen by the server")}</p>
            <p className="font-mono text-lg font-bold">{v.clientIp}</p>
            {myIPAllowed ? (
              <Badge tone="success">{tr("nunca bloqueado", "never blocked")}</Badge>
            ) : (
              <Button size="sm" variant="outline" loading={busy === "save"} onClick={() => save([...v.settings.allowIPs, v.clientIp])}>
                <Plus className="size-3.5" />{tr("Nunca bloquear este IP", "Never block this IP")}
              </Button>
            )}
            {!v.trustedProxies && (
              <p className="flex gap-2 rounded-xl bg-muted/60 p-3 text-xs text-muted-foreground">
                <ShieldOff className="mt-0.5 size-4 flex-none" />
                <span>{tr(<>Atrás de um proxy (HAProxy, Nginx), configure <code>TRUSTED_PROXIES</code> com o IP dele. Senão todos aparecem com o IP do proxy e um bloqueio pegaria todo mundo.</>,
                  <>Behind a proxy (HAProxy, Nginx), set <code>TRUSTED_PROXIES</code> to its IP. Otherwise everyone shows up with the proxy's IP and a block would hit everyone.</>)}</span>
              </p>
            )}
          </Panel>
          <Panel className="space-y-2 p-5 text-sm text-muted-foreground">
            <p className="font-bold text-foreground">{tr("Como funciona", "How it works")}</p>
            <ul className="list-disc space-y-1.5 pl-4">
              <li>{tr("Conta toda chave errada (resposta 401) na API, nas rotas compatíveis, no MCP e nas métricas.", "Counts every wrong key (401 response) on the API, the compatible routes, MCP and metrics.")}</li>
              <li>{tr("IP bloqueado recebe 429 com o tempo que falta (cabeçalho Retry-After).", "A blocked IP gets 429 with the time left (Retry-After header).")}</li>
              <li>{tr("O painel e o /health continuam abrindo, mas as chamadas à API desse IP ficam bloqueadas: desbloqueie por outro IP ou libere o seu.", "The panel and /health keep opening, but API calls from that IP stay blocked: unblock from another IP or allow yours.")}</li>
            </ul>
          </Panel>
        </div>
      </div>
    </div>
  );
}
