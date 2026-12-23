// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useState } from "react";
import { useLive } from "@/lib/live";
import { AlertTriangle, ArrowRight, BookOpen, PlugZap, QrCode, Server, Smartphone, TerminalSquare, Wifi } from "lucide-react";
import { api, ApiError, isOnline, numberOf, peek, statusOf, type Instance, type ServerStatus } from "@/lib/api";
import { Badge, Button, Panel } from "@/components/ui";
import { MagicCard } from "@/components/magicui/magic-card";
import { NumberTicker } from "@/components/magicui/number-ticker";
import { BlurFade } from "@/components/magicui/blur-fade";
import type { Page } from "@/App";
import { fmtNumber, tr } from "@/lib/i18n";

export default function Dashboard({ go, onUnauthorized }: { go: (p: Page) => void; onUnauthorized: () => void }) {
  const [list, setList] = useState<Instance[] | null>(() => peek("/instances"));
  const [server, setServer] = useState<ServerStatus | null>(() => peek("/server/status"));
  const [tick, setTick] = useState(0);
  useLive(() => setTick((t) => t + 1)); // mudança numa conexão: recarrega na hora

  useEffect(() => {
    let alive = true;
    const load = () => {
      api.serverStatus().then((s) => alive && setServer(s)).catch(() => undefined);
      return api.list().then((l) => alive && setList(l)).catch((e) => e instanceof ApiError && e.status === 401 && onUnauthorized());
    };
    load();
    const t = setInterval(load, 15000);
    return () => { alive = false; clearInterval(t); };
  }, [onUnauthorized, tick]);

  const all = list || [];
  const online = all.filter(isOnline).length;
  const pairing = all.filter((i) => !isOnline(i) && ["qr", "connecting", "reconnecting"].includes(i.status)).length;
  const problems = all.filter((i) => ["logged_out", "qr_expired", "banned", "replaced"].includes(i.status)).length;

  const stats = [
    { label: tr("Conexões", "Connections"), value: all.length, icon: <Smartphone className="size-5" />, color: "from-primary to-accent" },
    { label: tr("Conectadas", "Connected"), value: online, icon: <Wifi className="size-5" />, color: "from-emerald-500 to-teal-500" },
    { label: tr("Aguardando pareamento", "Waiting for pairing"), value: pairing, icon: <QrCode className="size-5" />, color: "from-amber-500 to-orange-500" },
    { label: tr("Precisam de atenção", "Need attention"), value: problems, icon: <AlertTriangle className="size-5" />, color: "from-rose-500 to-red-500" },
  ];

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-4 md:p-6">
      <BlurFade inView>
        <h1 className="text-2xl font-extrabold tracking-tight">Dashboard</h1>
        <p className="text-muted-foreground">{tr("Visão geral das conexões deste servidor.", "Overview of this server's connections.")}</p>
      </BlurFade>

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {stats.map((s, i) => (
          <BlurFade key={s.label} delay={0.02 * i} inView>
            <MagicCard className="rounded-2xl" gradientFrom="#8b5cf6" gradientTo="#3b82f6" gradientColor="rgba(139,92,246,0.08)">
              <div className="flex items-center justify-between p-5">
                <div>
                  <p className="text-sm font-semibold text-muted-foreground">{s.label}</p>
                  <p className="mt-1 text-3xl font-extrabold tabular-nums">
                    {list ? <NumberTicker value={s.value} /> : "—"}
                  </p>
                </div>
                <div className={`grid size-12 place-items-center rounded-2xl bg-gradient-to-br ${s.color} text-white shadow-lg`}>{s.icon}</div>
              </div>
            </MagicCard>
          </BlurFade>
        ))}
      </div>

      {server && server.queueLimit?.atLimit?.length > 0 && (
        <Panel className="flex items-start gap-3 border-warning/40 bg-warning/10 px-5 py-4 text-sm">
          <AlertTriangle className="mt-0.5 size-5 flex-none text-warning" />
          <div>
            <p className="font-semibold">
              {server.queueLimit.atLimit.length === 1 ? tr("1 fila do RabbitMQ chegou ao limite", "1 RabbitMQ queue reached the limit") : tr(`${server.queueLimit.atLimit.length} filas do RabbitMQ chegaram ao limite`, `${server.queueLimit.atLimit.length} RabbitMQ queues reached the limit`)}
              {" "}({fmtNumber(server.queueLimit.limit)} {tr("mensagens): as mais antigas estão sendo descartadas.", "messages): the oldest ones are being dropped.")}
            </p>
            <p className="text-muted-foreground">{server.queueLimit.atLimit.slice(0, 3).map((q) => q.name).join(", ")}{server.queueLimit.atLimit.length > 3 ? "…" : ""} · {tr("veja em Servidor.", "see Server.")}</p>
          </div>
        </Panel>
      )}

      {server && (
        <BlurFade delay={0.04} inView>
          <Panel className="flex flex-wrap items-center gap-x-8 gap-y-3 px-5 py-4 text-sm">
            <span className="flex items-center gap-2 font-bold"><Server className="size-4 text-primary" />{tr("Servidor", "Server")}</span>
            <Stat label={tr("Versão", "Version")} value={server.version} />
            <Stat label={tr("No ar há", "Uptime")} value={server.uptime} />
            <Stat label="RabbitMQ" value={!server.rabbitmq.configured ? tr("não configurado", "not configured") : server.rabbitmq.connected ? tr("conectado", "connected") : tr("sem conexão", "disconnected")}
              tone={!server.rabbitmq.configured ? "muted" : server.rabbitmq.connected ? "ok" : "warn"} />
            <Stat label={tr("Eventos parados", "Pending events")} value={String(server.outboxPending)} tone={server.outboxPending ? "warn" : "ok"} />
            {server.rabbitmq.configured && (
              <Stat label={tr("Limite das filas", "Queue limit")} value={server.queueLimit?.limit ? tr(`${fmtNumber(server.queueLimit.limit)}/fila`, `${fmtNumber(server.queueLimit.limit)}/queue`) : tr("sem limite", "no limit")}
                tone={server.queueLimit?.atLimit?.length ? "warn" : server.queueLimit?.limit ? "ok" : "muted"} />
            )}
            <Stat label="ffmpeg" value={server.settings.ffmpeg ? tr("disponível", "available") : tr("ausente", "missing")} tone={server.settings.ffmpeg ? "ok" : "warn"} />
            <Stat label="MCP" value={server.settings.mcp ? (server.settings.mcpReadOnly ? tr("ligado (só leitura)", "on (read-only)") : tr("ligado", "on")) : tr("desligado", "off")} tone={server.settings.mcp ? "ok" : "muted"} />
          </Panel>
        </BlurFade>
      )}

      <div className="grid gap-4 lg:grid-cols-3">
        <BlurFade className="lg:col-span-2" delay={0.06} inView>
          <Panel className="p-5">
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-lg font-bold">{tr("Conexões", "Connections")}</h2>
              <Button variant="ghost" size="sm" onClick={() => go("conexoes")}>{tr("Ver todas", "View all")} <ArrowRight className="size-4" /></Button>
            </div>
            {all.length === 0 && <p className="py-6 text-center text-sm text-muted-foreground">{tr("Nenhuma conexão ainda.", "No connections yet.")}</p>}
            <ul className="divide-y divide-border">
              {all.slice(0, 8).map((i) => {
                const st = statusOf(i);
                return (
                  <li key={i.id} className="flex items-center justify-between gap-3 py-3">
                    <div className="flex min-w-0 items-center gap-3">
                      <div className="grid size-9 flex-none place-items-center rounded-xl bg-gradient-to-br from-primary to-accent text-xs font-bold text-white">
                        {i.name.slice(0, 2).toUpperCase()}
                      </div>
                      <div className="min-w-0">
                        <p className="truncate font-semibold">{i.name}</p>
                        <p className="truncate text-xs text-muted-foreground">{[numberOf(i) && "+" + numberOf(i), i.tenant].filter(Boolean).join(" · ") || tr("sem número", "no number")}</p>
                      </div>
                    </div>
                    <Badge tone={st.tone} pulse={st.tone === "success"}>{st.label}</Badge>
                  </li>
                );
              })}
            </ul>
          </Panel>
        </BlurFade>

        <BlurFade delay={0.08} inView>
          <Panel className="space-y-3 p-5">
            <h2 className="text-lg font-bold">{tr("Atalhos", "Shortcuts")}</h2>
            {[
              { icon: <PlugZap className="size-5" />, title: tr("Nova conexão", "New connection"), text: tr("Criar e parear um número", "Create and pair a number"), page: "conexoes" as Page },
              { icon: <TerminalSquare className="size-5" />, title: tr("Explorar API", "Explore API"), text: tr("Chamar qualquer rota pelo navegador", "Call any route from the browser"), page: "explorar" as Page },
              { icon: <BookOpen className="size-5" />, title: tr("Referência da API", "API Reference"), text: tr("Rotas, exemplos em cURL, JavaScript e Python", "Routes, examples in cURL, JavaScript and Python"), page: "referencia" as Page },
            ].map((a) => (
              <button key={a.title} onClick={() => go(a.page)}
                className="group flex w-full items-center gap-3 rounded-xl border border-border p-3 text-left transition hover:border-primary/50 hover:bg-primary/5">
                <div className="grid size-10 place-items-center rounded-xl bg-primary/10 text-primary">{a.icon}</div>
                <div className="flex-1">
                  <p className="font-semibold">{a.title}</p>
                  <p className="text-xs text-muted-foreground">{a.text}</p>
                </div>
                <ArrowRight className="size-4 text-muted-foreground transition group-hover:translate-x-1 group-hover:text-primary" />
              </button>
            ))}
          </Panel>
        </BlurFade>
      </div>
    </div>
  );
}

function Stat({ label, value, tone = "muted" }: { label: string; value: string; tone?: "ok" | "warn" | "muted" }) {
  return (
    <span className="flex items-center gap-2">
      <span className="text-muted-foreground">{label}</span>
      <span className={tone === "ok" ? "font-semibold text-success" : tone === "warn" ? "font-semibold text-warning" : "font-semibold"}>{value}</span>
    </span>
  );
}
