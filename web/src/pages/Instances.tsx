// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useState } from "react";
import { useLive } from "@/lib/live";
import { motion } from "framer-motion";
import { ChevronRight, HeartPulse, MousePointerClick, Plus, Search, Smartphone } from "lucide-react";
import { api, ApiError, healthOf, isOnline, numberOf, peek, statusOf, type Instance } from "@/lib/api";
import { cn } from "@/lib/utils";
import { tr } from "@/lib/i18n";
import { Button, Empty, Input, useToast } from "@/components/ui";
import { ShimmerButton } from "@/components/magicui/shimmer-button";
import NewInstanceDialog from "./instances/NewInstanceDialog";
import ConnectionDetail from "./instances/ConnectionDetail";

type Filter = "todas" | "ar" | "paradas";

export default function Instances({ onUnauthorized }: { onUnauthorized: () => void }) {
  const [list, setList] = useState<Instance[] | null>(() => peek("/instances"));
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState<Filter>("todas");
  const [selected, setSelected] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [connectNow, setConnectNow] = useState(false);
  const toast = useToast();

  const load = useCallback(async () => {
    try {
      setList(await api.list());
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onUnauthorized();
      else toast((e as Error).message, "error");
    }
  }, [onUnauthorized, toast]);

  // Tempo real (SSE): qualquer mudança numa conexão recarrega a lista na hora.
  // A consulta periódica fica só de reserva (canal caído).
  useLive(load);
  useEffect(() => {
    load();
    const t = setInterval(() => !document.hidden && load(), 15000);
    return () => clearInterval(t);
  }, [load]);

  // Nada vem escolhido ao abrir a página (pedido de 15/12/2026): o meio mostra
  // "Selecione uma conexão" até clicar numa da lista. Conexão escolhida que
  // sumiu (apagada) volta para a mensagem.
  useEffect(() => {
    if (selected && list && !list.some((i) => i.id === selected)) setSelected(null);
  }, [list, selected]);

  const back = useCallback(() => setSelected(null), []);

  const term = q.trim().toLowerCase();
  const all = list || [];
  const counts = { todas: all.length, ar: all.filter(isOnline).length, paradas: all.filter((i) => !isOnline(i)).length };
  const items = all
    .filter((i) => filter === "todas" || (filter === "ar" ? isOnline(i) : !isOnline(i)))
    .filter((i) => !term || i.name.toLowerCase().includes(term) || numberOf(i).includes(term) || (i.tenant || "").toLowerCase().includes(term));

  return (
    <div className="flex h-full">
      {/* lista */}
      <aside className={cn("flex min-h-0 w-full flex-none flex-col border-r border-border bg-card/50 lg:w-[300px] xl:w-[340px]", selected && "hidden lg:flex")}>
        <div className="space-y-3 border-b border-border p-4">
          <div className="flex items-center justify-between">
            <div>
              <h1 className="text-xl font-extrabold">{tr("Conexões", "Connections")}</h1>
              <p className="text-xs text-muted-foreground">{tr(`${counts.todas} no servidor · ${counts.ar} no ar`, `${counts.todas} on the server · ${counts.ar} online`)}</p>
            </div>
            <ShimmerButton onClick={() => setCreating(true)} background="linear-gradient(90deg, #7c3aed, #2563eb)" borderRadius="12px" className="px-3.5 py-2 text-sm font-bold">
              <Plus className="mr-1 size-4" />{tr("Nova", "New")}
            </ShimmerButton>
          </div>
          <div className="relative">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input className="h-9 pl-9" placeholder={tr("Nome, número ou empresa", "Name, number or tenant")} value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          <div className="flex gap-1.5">
            {([["todas", tr("Todas", "All")], ["ar", tr("No ar", "Online")], ["paradas", tr("Paradas", "Stopped")]] as [Filter, string][]).map(([f, label]) => (
              <button key={f} onClick={() => setFilter(f)}
                className={cn("rounded-full px-3 py-1 text-xs font-bold transition",
                  filter === f ? "bg-foreground text-background" : "bg-muted text-muted-foreground hover:text-foreground")}>
                {label} <span className="opacity-60">{counts[f]}</span>
              </button>
            ))}
          </div>
        </div>

        {/* Lista com rolagem própria (centenas de conexões): só ela rola, a busca e os filtros ficam fixos. */}
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-2">
          {list && list.length === 0 && (
            <Empty icon={<Smartphone className="size-6" />} title={tr("Nenhuma conexão ainda", "No connections yet")}>
              <Button variant="primary" size="sm" className="mt-2" onClick={() => setCreating(true)}><Plus className="size-4" />{tr("Criar a primeira", "Create the first one")}</Button>
            </Empty>
          )}
          {items.map((i) => {
            const st = statusOf(i);
            const online = isOnline(i);
            const active = selected === i.id;
            return (
              <button key={i.id} onClick={() => { setConnectNow(false); setSelected(i.id); }}
                className={cn("row-lazy relative mb-1 flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition", active ? "bg-primary/10" : "hover:bg-muted/70")}>
                {active && <motion.span layoutId="conn-active" className="absolute inset-y-3 left-0 w-1 rounded-full bg-gradient-to-b from-primary to-accent" />}
                <div className="relative flex-none">
                  <div className={cn("grid size-10 place-items-center rounded-xl text-sm font-extrabold text-white",
                    online ? "bg-gradient-to-br from-emerald-500 to-teal-500" : "bg-gradient-to-br from-primary/80 to-accent/80")}>
                    {i.name.slice(0, 2).toUpperCase()}
                  </div>
                  <span className={cn("absolute -bottom-0.5 -right-0.5 size-3.5 rounded-full border-2 border-card",
                    online ? "bg-success" : st.tone === "warning" ? "bg-warning" : st.tone === "danger" ? "bg-danger" : "bg-muted-foreground/60")} />
                </div>
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-1.5 font-bold"><span className="truncate">{i.name}</span>{i.health && <span title={healthOf(i.health).label} aria-label={healthOf(i.health).label} role="img" className="flex-none"><HeartPulse className={cn("size-3.5", healthOf(i.health).icon)} /></span>}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {numberOf(i) ? "+" + numberOf(i) : tr("sem número", "no number")}{i.tenant ? ` · ${i.tenant}` : ""}
                  </p>
                </div>
                <span className={cn("hidden text-[11px] font-bold sm:block",
                  online ? "text-success" : st.tone === "warning" ? "text-warning" : st.tone === "danger" ? "text-danger" : "text-muted-foreground")}>{st.label}</span>
                <ChevronRight className="size-4 flex-none text-muted-foreground/60" />
              </button>
            );
          })}
        </div>
      </aside>

      {/* detalhes */}
      <section className={cn("min-w-0 flex-1", !selected && "hidden lg:block")}>
        {selected ? (
          <ConnectionDetail key={selected} id={selected} initial={all.find((i) => i.id === selected)} onBack={back} onChanged={load} startConnect={connectNow} />
        ) : (
          <div className="dot-bg grid h-full place-items-center">
            <Empty icon={<MousePointerClick className="size-6" />} title={tr("Selecione uma conexão", "Select a connection")}>
              {tr("Clique numa conexão da lista para ver os detalhes, o QR code, os eventos e o teste de mensagens.", "Click a connection in the list to see its details, QR code, events and message test.")}
            </Empty>
          </div>
        )}
      </section>

      <NewInstanceDialog open={creating} onClose={() => { setCreating(false); load(); }}
        onConnect={(inst) => { setCreating(false); load(); setConnectNow(true); setSelected(inst.id); }} />
    </div>
  );
}
