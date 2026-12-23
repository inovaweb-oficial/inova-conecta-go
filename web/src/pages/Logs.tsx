// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useRef, useState } from "react";
import { Pause, Play, RefreshCw, ScrollText, Search } from "lucide-react";
import { api, type Instance, type LogEntry } from "@/lib/api";
import { cn } from "@/lib/utils";
import { fmtTime, tr } from "@/lib/i18n";
import { Button, Empty, Input, Select, useToast } from "@/components/ui";

const LEVEL: Record<string, string> = {
  DEBUG: "bg-muted text-muted-foreground",
  INFO: "bg-sky-500/15 text-sky-600 dark:text-sky-400",
  WARN: "bg-amber-500/15 text-amber-600 dark:text-amber-400",
  ERROR: "bg-rose-500/15 text-rose-600 dark:text-rose-400",
};

export default function Logs() {
  const [entries, setEntries] = useState<LogEntry[]>([]);
  const [instances, setInstances] = useState<Instance[]>([]);
  const [instance, setInstance] = useState("");
  const [level, setLevel] = useState("info");
  const [since, setSince] = useState("1h");
  const [q, setQ] = useState("");
  const [live, setLive] = useState(true);
  const [open, setOpen] = useState<number | null>(null);
  const bottom = useRef<HTMLDivElement>(null);
  const toast = useToast();

  const load = useCallback(async () => {
    try {
      setEntries(await api.logs({ instance, level, q, since: since === "tudo" ? undefined : since, limit: 500 }));
    } catch (e) {
      toast((e as Error).message, "error");
    }
  }, [instance, level, q, since, toast]);

  useEffect(() => { api.list().then(setInstances).catch(() => undefined); }, []);
  useEffect(() => { load(); }, [load]);
  useEffect(() => {
    if (!live) return;
    const t = setInterval(() => !document.hidden && load(), 3000);
    return () => clearInterval(t);
  }, [live, load]);
  useEffect(() => { if (live) bottom.current?.scrollIntoView({ block: "end" }); }, [entries, live]);

  return (
    <div className="mx-auto flex h-full max-w-7xl flex-col gap-4 p-4 md:p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-2xl font-extrabold"><ScrollText className="size-6 text-primary" />Logs</h1>
          <p className="text-sm text-muted-foreground">{tr("Os últimos 2.000 registros do servidor, sem senhas nem chaves.", "The server's last 2,000 records, without passwords or keys.")}</p>
        </div>
        <div className="flex gap-2">
          <Button variant={live ? "primary" : "outline"} onClick={() => setLive(!live)}>{live ? <Pause className="size-4" /> : <Play className="size-4" />}{live ? tr("Ao vivo", "Live") : tr("Pausado", "Paused")}</Button>
          <Button variant="outline" onClick={load}><RefreshCw className="size-4" />{tr("Atualizar", "Refresh")}</Button>
        </div>
      </div>

      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-[200px_140px_140px_minmax(0,1fr)]">
        <Select value={instance} onChange={(e) => setInstance(e.target.value)}>
          <option value="">{tr("Todas as conexões", "All connections")}</option>
          {instances.map((i) => <option key={i.id} value={i.name}>{i.name}</option>)}
        </Select>
        <Select value={level} onChange={(e) => setLevel(e.target.value)}>
          <option value="debug">{tr("Tudo", "Everything")}</option>
          <option value="info">{tr("Info ou acima", "Info and above")}</option>
          <option value="warn">{tr("Avisos e erros", "Warnings and errors")}</option>
          <option value="error">{tr("Só erros", "Errors only")}</option>
        </Select>
        <Select value={since} onChange={(e) => setSince(e.target.value)}>
          <option value="15m">{tr("Últimos 15 min", "Last 15 min")}</option>
          <option value="1h">{tr("Última hora", "Last hour")}</option>
          <option value="6h">{tr("Últimas 6 h", "Last 6 h")}</option>
          <option value="24h">{tr("Últimas 24 h", "Last 24 h")}</option>
          <option value="tudo">{tr("Tudo em memória", "Everything in memory")}</option>
        </Select>
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input className="pl-9" placeholder={tr("Buscar no texto", "Search text")} value={q} onChange={(e) => setQ(e.target.value)} />
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto rounded-2xl border border-border bg-card font-mono text-xs">
        {entries.length === 0 && <Empty icon={<ScrollText className="size-6" />} title={tr("Nenhum registro com estes filtros", "No records with these filters")} />}
        {entries.map((e, i) => {
          const attrs = Object.entries(e.attrs || {}).filter(([k]) => k !== "instancia" && k !== "modulo");
          return (
            <button key={i} onClick={() => setOpen(open === i ? null : i)}
              className={cn("log-lazy flex w-full flex-col gap-1 border-b border-border px-3 py-1.5 text-left hover:bg-muted/50", e.level === "ERROR" && "bg-rose-500/5")}>
              <span className="flex min-w-0 items-center gap-2">
                <span className="flex-none text-muted-foreground">{fmtTime(e.time)}</span>
                <span className={cn("w-12 flex-none rounded px-1 text-center text-[10px] font-bold", LEVEL[e.level] || LEVEL.DEBUG)}>{e.level}</span>
                {e.instance && <span className="flex-none rounded bg-primary/10 px-1.5 text-[10px] font-bold text-primary">{e.instance}</span>}
                <span className={cn("min-w-0", open === i ? "whitespace-pre-wrap break-words" : "truncate")}>{e.message}</span>
                {open !== i && attrs.length > 0 && <span className="hidden flex-none truncate text-muted-foreground md:inline">{attrs.map(([k, v]) => `${k}=${v}`).join(" ").slice(0, 80)}</span>}
              </span>
              {open === i && attrs.length > 0 && (
                <span className="ml-[5.5rem] grid gap-0.5 text-muted-foreground">
                  {attrs.map(([k, v]) => <span key={k} className="break-all"><b className="text-foreground">{k}</b>={v}</span>)}
                </span>
              )}
            </button>
          );
        })}
        <div ref={bottom} />
      </div>
    </div>
  );
}
