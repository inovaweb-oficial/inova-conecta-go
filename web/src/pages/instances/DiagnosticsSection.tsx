// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, Eraser, Info, Loader2, RefreshCw, RotateCcw, Send, XCircle } from "lucide-react";
import { api, type Diagnostics, type Instance, type WebhookResult } from "@/lib/api";
import { cn } from "@/lib/utils";
import { fmtDateTime, fmtTime, tr } from "@/lib/i18n";
import { Button, useConfirm, useToast } from "@/components/ui";

const ICON = {
  ok: <CheckCircle2 className="size-5 text-success" />,
  info: <Info className="size-5 text-accent" />,
  warn: <AlertTriangle className="size-5 text-warning" />,
  fail: <XCircle className="size-5 text-danger" />,
};

const STATUS_TEXT = (): Record<string, string> => tr({
  connected: "conectou", connecting: "conectando", reconnecting: "caiu e tentou voltar", disconnected: "desconectada",
  qr: "aguardando QR", qr_expired: "QR expirou", logged_out: "saiu do aparelho", banned: "bloqueio temporário",
  replaced: "aberta em outro lugar", paired: "pareada", created: "criada",
}, {
  connected: "connected", connecting: "connecting", reconnecting: "dropped and tried to come back", disconnected: "disconnected",
  qr: "waiting for QR", qr_expired: "QR expired", logged_out: "logged out", banned: "temporary ban",
  replaced: "opened elsewhere", paired: "paired", created: "created",
});

export default function DiagnosticsSection({ inst, onChanged }: { inst: Instance; onChanged: () => void }) {
  const [d, setD] = useState<Diagnostics | null>(null);
  const [busy, setBusy] = useState("");
  const [hook, setHook] = useState<WebhookResult | null>(null);
  const toast = useToast();
  const confirm = useConfirm();

  const run = useCallback(async () => {
    setBusy("run");
    try { setD(await api.diagnostics(inst.id)); } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
  }, [inst.id, toast]);
  useEffect(() => { run(); }, [run]);

  // Limpar: apaga o histórico de status e os logs desta conexão (o checklist é calculado na hora).
  const clear = async () => {
    const ok = await confirm({
      title: tr("Limpar diagnóstico", "Clear diagnostics"),
      message: tr("Apaga o histórico de status e os logs desta conexão guardados no servidor. A conexão não é afetada.", "Deletes this connection's status history and logs stored on the server. The connection is not affected."),
      confirmText: tr("Limpar", "Clear"), danger: true,
    });
    if (!ok) return;
    setBusy("clear");
    try {
      const r = await api.clearDiagnostics(inst.id);
      toast(tr(`Diagnóstico limpo (${r.history} mudanças e ${r.logs} logs).`, `Diagnostics cleared (${r.history} changes and ${r.logs} logs).`));
      await run();
    } catch (e) { toast((e as Error).message, "error"); setBusy(""); }
  };

  if (!d) return <div className="grid place-items-center py-16"><Loader2 className="size-6 animate-spin text-primary" /></div>;

  const banner = {
    ok: "border-success/30 bg-success/10 text-success",
    warn: "border-warning/30 bg-warning/10 text-warning",
    fail: "border-danger/30 bg-danger/10 text-danger",
  }[d.status];

  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_300px]">
      <div className="space-y-4">
        <div className={cn("flex items-center gap-3 rounded-2xl border px-4 py-3", banner)}>
          {ICON[d.status]}
          <div className="flex-1">
            <p className="font-bold">{d.summary}</p>
            <p className="text-xs opacity-80">{tr("Verificado às", "Checked at")} {fmtTime(d.generatedAt)}</p>
          </div>
          <Button size="sm" variant="outline" loading={busy === "run"} onClick={run}><RefreshCw className="size-3.5" />{tr("Rodar de novo", "Run again")}</Button>
          <Button size="sm" variant="outline" loading={busy === "clear"} onClick={clear}><Eraser className="size-3.5" />{tr("Limpar", "Clear")}</Button>
        </div>

        <div className="divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card">
          {d.checks.map((c) => (
            <div key={c.id} className="flex gap-3 px-4 py-3">
              <div className="pt-0.5">{ICON[c.status]}</div>
              <div className="min-w-0 flex-1">
                <p className="font-semibold">{c.label}</p>
                <p className="break-words text-sm text-muted-foreground">{c.detail}</p>
                {c.hint && c.status !== "ok" && <p className="mt-1 text-sm"><span className="font-semibold text-primary">{tr("O que fazer:", "What to do:")} </span>{c.hint}</p>}
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="space-y-4">
        <div className="space-y-2 rounded-2xl border border-border bg-card p-4">
          <p className="font-bold">{tr("Ações rápidas", "Quick actions")}</p>
          <Button className="w-full" variant="outline" loading={busy === "rc"} onClick={async () => {
            setBusy("rc");
            try { await api.reconnect(inst.id); toast(tr("Reconectando…", "Reconnecting…")); onChanged(); setTimeout(run, 4000); }
            catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
          }}><RotateCcw className="size-4" />{tr("Reconectar", "Reconnect")}</Button>
          <Button className="w-full" variant="outline" disabled={!inst.settings.webhookUrl} loading={busy === "wh"}
            title={inst.settings.webhookUrl ? tr("Manda um evento de teste para o webhook", "Sends a test event to the webhook") : tr("Sem webhook configurado", "No webhook configured")}
            onClick={async () => {
              setBusy("wh");
              try { setHook(await api.webhookTest(inst.id)); } catch (e) { toast((e as Error).message, "error"); } finally { setBusy(""); }
            }}><Send className="size-4" />{tr("Testar webhook", "Test webhook")}</Button>
          {hook && (
            <div className={cn("rounded-xl px-3 py-2 text-xs", hook.ok ? "bg-success/10 text-success" : "bg-danger/10 text-danger")}>
              <p className="font-bold">{hook.ok ? tr(`Recebido: HTTP ${hook.status} em ${hook.ms} ms`, `Received: HTTP ${hook.status} in ${hook.ms} ms`) : hook.error || tr("Falhou", "Failed")}</p>
              {hook.response && <p className="mt-1 break-all font-mono text-[11px] opacity-80">{hook.response}</p>}
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-border bg-card p-4">
          <p className="mb-1 font-bold">{tr("Histórico", "History")}</p>
          <p className="mb-3 text-xs text-muted-foreground">{tr("Últimas 15 mudanças; o servidor guarda 7 dias.", "Last 15 changes; the server keeps 7 days.")}</p>
          {d.history.length === 0 && <p className="text-sm text-muted-foreground">{tr("Sem mudanças registradas.", "No changes recorded.")}</p>}
          <ol className="relative max-h-72 space-y-3 overflow-y-auto overscroll-contain border-l border-border pl-4 pr-1">
            {d.history.map((h, i) => (
              <li key={i} className="text-sm">
                <span className={cn("absolute -left-[5px] mt-1.5 size-2.5 rounded-full",
                  h.status === "connected" ? "bg-success" : ["reconnecting", "qr", "connecting"].includes(h.status) ? "bg-warning" : ["logged_out", "qr_expired", "banned", "replaced"].includes(h.status) ? "bg-danger" : "bg-muted-foreground")} />
                <p className="font-semibold">{STATUS_TEXT()[h.status] || h.status}</p>
                <p className="text-xs text-muted-foreground">{fmtDateTime(h.at)}{h.reason ? ` · ${h.reason}` : ""}</p>
              </li>
            ))}
          </ol>
        </div>

        <div className="rounded-2xl border border-border bg-card p-4">
          <p className="mb-1 font-bold">{tr("Últimos logs", "Latest logs")}</p>
          <p className="mb-2 text-xs text-muted-foreground">{tr("Últimos 40, em memória (somem ao reiniciar o serviço).", "Last 40, in memory (lost when the service restarts).")}</p>
          <div className="max-h-64 space-y-1 overflow-y-auto font-mono text-[11px]">
            {d.recentLogs.length === 0 && <p className="font-sans text-sm text-muted-foreground">{tr("Nada recente.", "Nothing recent.")}</p>}
            {d.recentLogs.slice().reverse().map((l, i) => (
              <p key={i} className={cn("break-words", l.level === "ERROR" ? "text-danger" : l.level === "WARN" ? "text-warning" : "text-muted-foreground")}>
                {fmtTime(l.time)} {l.message}
              </p>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
