// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useState } from "react";
import { HeartPulse, Loader2 } from "lucide-react";
import { api, healthOf, type Instance, type NumberHealth } from "@/lib/api";
import { cn } from "@/lib/utils";
import { fmtDate, fmtDateTime, tr } from "@/lib/i18n";
import { useToast } from "@/components/ui";

const pct = (a: number, b: number) => (b ? `${Math.round((a / b) * 100)}%` : "–");

export default function HealthSection({ inst }: { inst: Instance }) {
  const [h, setH] = useState<NumberHealth | null>(null);
  const toast = useToast();
  const load = useCallback(() => api.health(inst.id).then(setH).catch((e) => toast(e.message, "error")), [inst.id, toast]);
  // A cor muda em tempo real na conexão; a tela busca os motivos de novo.
  useEffect(() => { load(); }, [load, inst.health]);

  if (!h) return <div className="grid place-items-center py-16"><Loader2 className="size-6 animate-spin text-primary" /></div>;
  if (!h.level) return <p className="py-10 text-center text-muted-foreground">{inst.jid ? tr("A primeira conta sai em até 5 minutos.", "The first check comes out within 5 minutes.") : tr("Conecte um número para acompanhar a saúde dele.", "Connect a number to follow its health.")}</p>;

  const look = healthOf(h.level);
  const n = h.numbers;
  return (
    <div className="space-y-4">
      <div className={cn("flex items-start gap-3 rounded-2xl border px-4 py-3", look.box)}>
        <HeartPulse className="mt-0.5 size-5 flex-none" />
        <div className="min-w-0">
          <p className="font-bold">{look.label}</p>
          <p className="text-xs opacity-80">
            {h.learningUntil ? tr(`O normal deste número fica pronto em ${fmtDateTime(h.learningUntil)}. Até lá, só bloqueio e conteúdo repetido avisam.`, `This number's normal will be ready on ${fmtDateTime(h.learningUntil)}. Until then, only bans and repeated content alert.`)
              : h.since ? tr(`Desde ${fmtDateTime(h.since)}.`, `Since ${fmtDateTime(h.since)}.`) : ""}
            {h.newConnection && " " + tr("Conexão com menos de 14 dias: limites de quantidade pela metade.", "Connection less than 14 days old: quantity limits are halved.")}
          </p>
        </div>
      </div>

      {h.signals.length > 0 && (
        <div className="divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card">
          {h.signals.map((s) => (
            <div key={s.id} className="flex gap-3 px-4 py-3">
              <span className={cn("mt-1.5 size-2.5 flex-none rounded-full", healthOf(s.level).dot)} />
              <div className="min-w-0">
                <p className="font-semibold">{s.text}</p>
                <p className="mt-1 text-sm"><span className="font-semibold text-primary">{tr("O que fazer:", "What to do:")} </span>{s.hint}</p>
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Metric label={tr("Sem entrega em 6 h", "Not delivered in 6 h")} value={pct(n.undelivered, n.sent)} hint={tr(`${n.undelivered} de ${n.sent} · normal ${pct(n.normalUndelivered, 1)}`, `${n.undelivered} of ${n.sent} · normal ${pct(n.normalUndelivered, 1)}`)} />
        <Metric label={tr("Contatos novos em 24 h", "New contacts in 24 h")} value={String(n.newContacts)} hint={tr(`normal ${Math.round(n.normalNewContacts)} por dia`, `normal ${Math.round(n.normalNewContacts)} a day`)} />
        <Metric label={tr("Contatos novos que respondem", "New contacts who reply")} value={pct(n.replied, n.called)} hint={tr(`${n.replied} de ${n.called} na semana`, `${n.replied} of ${n.called} in the week`)} />
        <Metric label={tr("Mesmo conteúdo em 1 h", "Same content in 1 h")} value={String(n.sameText)} hint={tr(`pessoas · ritmo ${n.perMinute}/min`, `people · pace ${n.perMinute}/min`)} />
      </div>

      <div className="overflow-hidden rounded-2xl border border-border bg-card">
        <p className="px-4 pt-4 font-bold">{tr("Últimos 30 dias", "Last 30 days")}</p>
        {h.days.length === 0 ? <p className="px-4 pb-4 pt-1 text-sm text-muted-foreground">{tr("Sem envios registrados ainda.", "No messages recorded yet.")}</p> : (
          <div className="mt-2 max-h-80 overflow-auto">
            <table className="w-full min-w-[480px] text-sm tabular-nums">
              <thead className="sticky top-0 bg-card text-left text-xs text-muted-foreground">
                <tr>{[tr("Dia", "Day"), tr("Envios", "Sent"), tr("Sem entrega", "Not delivered"), tr("Contatos novos", "New contacts"), tr("Responderam", "Replied")].map((t, i) => <th key={t} className={cn("px-4 py-2 font-semibold", i > 0 && "text-right")}>{t}</th>)}</tr>
              </thead>
              <tbody className="divide-y divide-border">
                {h.days.map((d) => (
                  <tr key={d.day}>
                    <td className="px-4 py-2">{fmtDate(d.day + "T12:00:00")}</td>
                    {[d.sent, d.undelivered, d.newContacts, d.replied].map((v, i) => <td key={i} className="px-4 py-2 text-right">{v}</td>)}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <p className="text-xs text-muted-foreground">{tr("É uma estimativa: o WhatsApp não informa quem bloqueou ou denunciou, e nenhuma cor garante que não haverá bloqueio. Conta só o que sai por esta API para pessoas; grupos, stories e o que é digitado no celular ficam de fora.", "This is an estimate: the server does not tell who blocked or reported you, and no color guarantees there will be no ban. It only counts what this API sends to people; groups, stories and what is typed on the phone are left out.")}</p>
    </div>
  );
}

function Metric({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="rounded-2xl border border-border bg-card p-4">
      <p className="text-xs font-semibold text-muted-foreground">{label}</p>
      <p className="mt-1 text-2xl font-extrabold tabular-nums">{value}</p>
      <p className="text-xs text-muted-foreground">{hint}</p>
    </div>
  );
}
