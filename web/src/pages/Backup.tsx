// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, ArrowRightLeft, CheckCircle2, Cloud, DatabaseBackup, Download, HardDrive, Loader2, Play, RotateCcw, Trash2, Upload, XCircle } from "lucide-react";
import { ApiError, api, health, peek, type BackupItem, type BackupPreview, type BackupSettings, type BackupStatus } from "@/lib/api";
import { cn } from "@/lib/utils";
import { fmtDateTime, fmtNumber, tr } from "@/lib/i18n";
import { Badge, Button, Field, Input, Modal, Panel, Switch, useConfirm, useToast } from "@/components/ui";
import { BlurFade } from "@/components/magicui/blur-fade";

const KIND = (): Record<BackupItem["kind"], string> => ({
  auto: tr("Automático", "Automatic"),
  manual: tr("Manual", "Manual"),
  mudanca: tr("Mudança de servidor", "Server move"),
  "antes-restaurar": tr("Antes de restaurar", "Before restoring"),
});

const size = (n: number) => (n < 1 << 20 ? `${fmtNumber(Math.max(1, Math.round(n / 1024)))} KB` : `${fmtNumber(Math.round((n / (1 << 20)) * 10) / 10)} MB`);

export default function Backup() {
  const [st, setSt] = useState<BackupStatus | null>(() => peek("/server/backups"));
  const [busy, setBusy] = useState("");
  const [restore, setRestore] = useState<File | string | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const toast = useToast();
  const confirm = useConfirm();

  // Abre com o que está no servidor; os do S3 chegam depois, sem segurar a página.
  const load = useCallback(async () => {
    try {
      const now = await api.backups();
      setSt(now);
      if (now.settings.s3.enabled) api.backups(true).then(setSt).catch(() => undefined);
    } catch (e) {
      toast((e as Error).message, "error");
    }
  }, [toast]);
  useEffect(() => { load(); }, [load]);

  const run = async (id: string, fn: () => Promise<unknown>, done?: string) => {
    setBusy(id);
    try {
      await fn();
      if (done) toast(done);
      await load();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy("");
    }
  };

  const move = async () => {
    const ok = await confirm({
      title: tr("Preparar a mudança de servidor", "Prepare the server move"),
      message: tr("Todas as conexões deste servidor param agora e o backup é baixado. Restaure-o no servidor novo: elas voltam lá, sem QR. Aqui ficam paradas até você clicar em Retomar.",
        "All connections on this server stop now and the backup is downloaded. Restore it on the new server: they come back there, without a QR. Here they stay stopped until you click Resume."),
      confirmText: tr("Parar e baixar", "Stop and download"), danger: true,
    });
    if (!ok) return;
    run("move", async () => { const it = await api.createBackup(true); await api.downloadBackup(it.name); }, tr("Backup baixado. As conexões estão pausadas aqui.", "Backup downloaded. Connections are paused here."));
  };

  const resume = async () => {
    const ok = await confirm({
      title: tr("Retomar as conexões aqui", "Resume the connections here"),
      message: tr("Só retome se elas NÃO estiverem abertas no servidor novo. A mesma conexão em dois servidores derruba uma à outra e pode exigir novo QR.",
        "Only resume if they are NOT open on the new server. The same connection on two servers drops one another and may require a new QR."),
      confirmText: tr("Retomar", "Resume"), danger: true,
    });
    if (ok) run("resume", api.resumeConnections, tr("Conexões voltando.", "Connections are coming back."));
  };

  const remove = async (it: BackupItem) => {
    const ok = await confirm({
      title: tr("Apagar backup", "Delete backup"),
      message: tr(`Apaga ${it.name}${it.local && it.remote ? " do servidor e do S3" : ""}. Não dá para desfazer.`, `Deletes ${it.name}${it.local && it.remote ? " from the server and S3" : ""}. This cannot be undone.`),
      confirmText: tr("Apagar", "Delete"), danger: true,
    });
    if (ok) run("del" + it.name, () => api.deleteBackup(it.name), tr("Backup apagado.", "Backup deleted."));
  };

  return (
    <div className="mx-auto max-w-6xl space-y-5 p-4 md:p-6">
      <BlurFade inView>
        <h1 className="flex items-center gap-2 text-2xl font-extrabold tracking-tight"><DatabaseBackup className="size-6 text-primary" />Backup</h1>
        <p className="text-muted-foreground">{tr("Cópia das conexões e das sessões. Com ela, trocar de servidor não exige ler os QR de novo.", "A copy of the connections and sessions. With it, changing servers does not require scanning the QRs again.")}</p>
      </BlurFade>

      {!st ? <div className="grid place-items-center py-16"><Loader2 className="size-6 animate-spin text-primary" /></div> : (
        <>
          {st.paused && (
            <Notice tone="warning" icon={<AlertTriangle className="size-5" />} title={tr("Conexões pausadas neste servidor", "Connections paused on this server")}
              action={<Button size="sm" variant="outline" loading={busy === "resume"} onClick={resume}><Play className="size-3.5" />{tr("Retomar", "Resume")}</Button>}>
              {tr("Você preparou a mudança. Nenhuma conexão abre aqui, nem reiniciando.", "You prepared the move. No connection opens here, not even after a restart.")}
            </Notice>
          )}
          {!st.persistent && (
            <Notice tone="warning" icon={<HardDrive className="size-5" />} title={tr("A pasta dos backups não é um volume", "The backup folder is not a volume")}>
              {tr("Ao recriar o contêiner, os backups do servidor se perdem. Monte um volume em /backups (veja o docker-compose.yml) ou ligue o S3.", "When the container is recreated, the backups on the server are lost. Mount a volume at /backups (see docker-compose.yml) or turn S3 on.")}
            </Notice>
          )}
          {st.restored && !st.restored.ok && (
            <Notice tone="danger" icon={<XCircle className="size-5" />} title={tr(`A restauração de ${fmtDateTime(st.restored.at)} falhou`, `The restore of ${fmtDateTime(st.restored.at)} failed`)}>
              {st.restored.error} {tr("O banco ficou como estava.", "The database was left as it was.")}
            </Notice>
          )}

          <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
            <div className="min-w-0 space-y-5">
              <Panel className="space-y-4 p-5">
                <div className="flex items-start gap-3">
                  {st.last && (st.last.ok && !st.last.s3Error ? <CheckCircle2 className="mt-0.5 size-5 text-success" /> : <AlertTriangle className="mt-0.5 size-5 text-warning" />)}
                  <div className="min-w-0 flex-1">
                    <p className="font-bold">{!st.last ? tr("Nenhum backup feito ainda", "No backup made yet") : st.last.ok ? tr(`Último backup: ${fmtDateTime(st.last.at)}`, `Last backup: ${fmtDateTime(st.last.at)}`) : tr(`O backup de ${fmtDateTime(st.last.at)} falhou`, `The backup of ${fmtDateTime(st.last.at)} failed`)}</p>
                    <p className="break-words text-sm text-muted-foreground">
                      {st.last?.error || (st.last?.s3Error && tr(`Feito no servidor, mas não chegou ao S3: ${st.last.s3Error}`, `Made on the server, but it did not reach S3: ${st.last.s3Error}`))
                        || (st.settings.enabled ? tr(`Automático todo dia às ${st.settings.time}.`, `Automatic every day at ${st.settings.time}.`) : tr("O backup automático está desligado.", "Automatic backup is off."))}
                    </p>
                  </div>
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button variant="primary" loading={busy === "now"} onClick={() => run("now", () => api.createBackup(false), tr("Backup pronto.", "Backup ready."))}><DatabaseBackup className="size-4" />{tr("Fazer backup agora", "Back up now")}</Button>
                  <Button variant="outline" onClick={() => picker.current?.click()}><Upload className="size-4" />{tr("Restaurar um arquivo", "Restore a file")}</Button>
                  <input ref={picker} type="file" accept=".icb" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ""; if (f) setRestore(f); }} />
                </div>
              </Panel>

              <Panel className="overflow-hidden">
                <p className="px-5 pb-3 pt-5 font-bold">{tr("Backups guardados", "Stored backups")} ({st.items.length})</p>
                {st.s3Error && <p className="px-5 pb-3 text-sm text-danger">{tr("Não foi possível listar o S3:", "Could not list S3:")} {st.s3Error}</p>}
                {st.items.length === 0 && <p className="px-5 pb-5 text-sm text-muted-foreground">{tr("Nada por aqui ainda.", "Nothing here yet.")}</p>}
                <ul className="divide-y divide-border">
                  {st.items.map((it) => (
                    <li key={it.name} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-5 py-3">
                      <div className="min-w-0 flex-1 basis-52">
                        <p className="font-semibold">{fmtDateTime(it.createdAt)}</p>
                        <p className="text-xs text-muted-foreground">{KIND()[it.kind]} · {size(it.size)}</p>
                      </div>
                      <div className="flex gap-1.5">
                        {it.local && <Badge><HardDrive className="size-3" />{tr("Servidor", "Server")}</Badge>}
                        {it.remote && <Badge tone="success"><Cloud className="size-3" />S3</Badge>}
                      </div>
                      <div className="flex gap-1">
                        <Button size="sm" variant="outline" loading={busy === "dl" + it.name} onClick={() => run("dl" + it.name, () => api.downloadBackup(it.name))}><Download className="size-3.5" />{tr("Baixar", "Download")}</Button>
                        <Button size="sm" variant="outline" onClick={() => setRestore(it.name)}><RotateCcw className="size-3.5" />{tr("Restaurar", "Restore")}</Button>
                        <Button size="sm" variant="ghost" loading={busy === "del" + it.name} onClick={() => remove(it)} title={tr("Apagar", "Delete")} aria-label={tr("Apagar", "Delete")}><Trash2 className="size-3.5 text-danger" /></Button>
                      </div>
                    </li>
                  ))}
                </ul>
              </Panel>
            </div>

            <div className="min-w-0 space-y-5">
              <Panel className="space-y-3 p-5">
                <p className="flex items-center gap-2 font-bold"><ArrowRightLeft className="size-4 text-primary" />{tr("Trocar de servidor", "Change servers")}</p>
                <ol className="list-decimal space-y-1.5 pl-5 text-sm text-muted-foreground">
                  <li>{tr("Instale o Inova Conecta Go no servidor novo, na mesma versão.", "Install Inova Conecta Go on the new server, same version.")}</li>
                  <li>{tr("Clique no botão abaixo: as conexões param aqui e o backup é baixado.", "Click the button below: the connections stop here and the backup is downloaded.")}</li>
                  <li>{tr("No servidor novo, abra esta aba e use Restaurar um arquivo.", "On the new server, open this tab and use Restore a file.")}</li>
                  <li>{tr("Informe a TOKEN_ENCRYPTION_KEY deste servidor quando ele pedir.", "Enter this server's TOKEN_ENCRYPTION_KEY when it asks.")}</li>
                </ol>
                <Button className="w-full" variant="outline" disabled={st.paused} loading={busy === "move"} onClick={move}><Download className="size-4" />{tr("Parar conexões e baixar", "Stop connections and download")}</Button>
              </Panel>
              <SettingsPanel key={JSON.stringify(st.settings)} value={st.settings} timezone={st.timezone} onSaved={load} />
              <Panel className="p-5 text-sm text-muted-foreground">
                <p className="mb-1 font-bold text-foreground">{tr("Guarde a TOKEN_ENCRYPTION_KEY", "Keep the TOKEN_ENCRYPTION_KEY")}</p>
                {tr("O arquivo é criptografado com ela. Guarde-a fora do servidor, num cofre de senhas: sem ela, nenhum backup abre.", "The file is encrypted with it. Keep it outside the server, in a password manager: without it, no backup opens.")}
              </Panel>
            </div>
          </div>
        </>
      )}
      {restore && <RestoreModal source={restore} onClose={() => setRestore(null)} />}
    </div>
  );
}

function Notice({ tone, icon, title, action, children }: { tone: "warning" | "danger"; icon: React.ReactNode; title: string; action?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className={cn("flex flex-wrap items-center gap-3 rounded-2xl border px-4 py-3", tone === "danger" ? "border-danger/30 bg-danger/10 text-danger" : "border-warning/30 bg-warning/10 text-warning")}>
      {icon}
      <div className="min-w-0 flex-1 basis-56"><p className="font-bold">{title}</p><p className="break-words text-sm opacity-90">{children}</p></div>
      {action}
    </div>
  );
}

function SettingsPanel({ value, timezone, onSaved }: { value: BackupSettings; timezone: string; onSaved: () => void }) {
  const [c, setC] = useState(value);
  const [secret, setSecret] = useState("");
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const s3 = (p: Partial<BackupSettings["s3"]>) => setC({ ...c, s3: { ...c.s3, ...p } });

  const save = async () => {
    setBusy(true);
    try {
      await api.saveBackupSettings({ ...c, s3SecretKey: secret });
      toast(c.s3.enabled ? tr("Salvo. O S3 respondeu certo.", "Saved. S3 answered correctly.") : tr("Salvo.", "Saved."));
      setSecret("");
      onSaved();
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Panel className="p-2">
      <p className="px-3 pb-1 pt-3 font-bold">{tr("Configuração", "Settings")}</p>
      <Switch checked={c.enabled} onChange={(enabled) => setC({ ...c, enabled })} label={tr("Backup automático", "Automatic backup")} hint={tr("Todo dia, no horário abaixo.", "Every day, at the time below.")} />
      <div className="grid grid-cols-3 gap-2 px-3 py-2">
        <Field label={<>{tr("Horário", "Time")} ({timezone})</>}><Input type="time" value={c.time} onChange={(e) => setC({ ...c, time: e.target.value })} /></Field>
        <Field label={tr("Diários", "Daily")}><Input type="number" min={1} max={60} value={c.daily} onChange={(e) => setC({ ...c, daily: Number(e.target.value) })} /></Field>
        <Field label={tr("Semanais", "Weekly")}><Input type="number" min={0} max={52} value={c.weekly} onChange={(e) => setC({ ...c, weekly: Number(e.target.value) })} /></Field>
      </div>
      <Switch checked={c.s3.enabled} onChange={(enabled) => s3({ enabled })} label={tr("Enviar também para um S3", "Also send to S3")} hint={tr("AWS, RustFS, MinIO, R2... De preferência em outro servidor.", "AWS, RustFS, MinIO, R2... Preferably on another server.")} />
      {c.s3.enabled && (
        <div className="space-y-3 px-3 py-2">
          <Field label={tr("Endereço", "Address")}><Input placeholder="https://s3.exemplo.com" value={c.s3.endpoint} onChange={(e) => s3({ endpoint: e.target.value.trim() })} /></Field>
          <div className="grid grid-cols-2 gap-2">
            <Field label="Bucket"><Input value={c.s3.bucket} onChange={(e) => s3({ bucket: e.target.value.trim() })} /></Field>
            <Field label={tr("Pasta (opcional)", "Folder (optional)")}><Input value={c.s3.folder} onChange={(e) => s3({ folder: e.target.value })} /></Field>
          </div>
          <Field label={tr("Região (opcional)", "Region (optional)")}><Input placeholder="us-east-1" value={c.s3.region} onChange={(e) => s3({ region: e.target.value.trim() })} /></Field>
          <Field label={tr("Chave de acesso", "Access key")}><Input autoComplete="off" value={c.s3.accessKey} onChange={(e) => s3({ accessKey: e.target.value.trim() })} /></Field>
          <Field label={tr("Chave secreta", "Secret key")}><Input type="password" autoComplete="new-password" placeholder={c.s3.hasSecret ? tr("Salva. Digite só para trocar.", "Saved. Type only to replace.") : ""} value={secret} onChange={(e) => setSecret(e.target.value)} /></Field>
        </div>
      )}
      <div className="p-3"><Button className="w-full" variant="primary" loading={busy} onClick={save}>{tr("Salvar", "Save")}</Button></div>
    </Panel>
  );
}

// Restaurar: confere o arquivo, mostra o que há nele e só então troca (o
// serviço reinicia e aplica na subida).
function RestoreModal({ source, onClose }: { source: File | string; onClose: () => void }) {
  const [key, setKey] = useState("");
  const [needKey, setNeedKey] = useState(false);
  const [found, setFound] = useState<BackupPreview | null>(null);
  const [error, setError] = useState("");
  const [step, setStep] = useState<"" | "check" | "apply">("");
  const [sure, setSure] = useState(false);
  const toast = useToast();

  const check = useCallback(async (withKey: string) => {
    setStep("check"); setError("");
    try {
      setFound(await api.stageRestore(source, withKey));
    } catch (e) {
      if (e instanceof ApiError && e.status === 422) {
        setNeedKey(true);
        if (withKey) setError(e.message);
      } else setError((e as Error).message);
    } finally {
      setStep("");
    }
  }, [source]);
  const started = useRef(false);
  useEffect(() => { if (!started.current) { started.current = true; check(""); } }, [check]);

  const close = () => {
    if (step) return;
    if (found) api.cancelRestore().catch(() => undefined);
    onClose();
  };

  const apply = async () => {
    setStep("apply"); setError("");
    try {
      await api.confirmRestore();
    } catch (e) {
      setError((e as Error).message); setStep("");
      return;
    }
    // Espera o serviço cair e voltar com o banco restaurado.
    await new Promise((r) => setTimeout(r, 4000));
    for (let i = 0; i < 90; i++) {
      try {
        if ((await health()).status === "ok") {
          const st = await api.backups();
          if (st.restored?.ok) toast(tr("Backup restaurado. As conexões estão voltando.", "Backup restored. The connections are coming back."));
          setTimeout(() => location.reload(), 1200);
          return;
        }
      } catch { /* ainda subindo */ }
      await new Promise((r) => setTimeout(r, 2000));
    }
    setError(tr("O serviço está demorando a voltar. Veja os logs do contêiner.", "The service is taking long to come back. Check the container logs.")); setStep("");
  };

  return (
    <Modal open onClose={close} title={tr("Restaurar backup", "Restore backup")}>
      <div className="space-y-4 text-sm">
        <p className="break-all font-mono text-xs text-muted-foreground">{typeof source === "string" ? source : source.name}</p>
        {step === "check" && <p className="flex items-center gap-2"><Loader2 className="size-4 animate-spin text-primary" />{tr("Conferindo o arquivo...", "Checking the file...")}</p>}
        {step === "apply" && <p className="flex items-center gap-2"><Loader2 className="size-4 animate-spin text-primary" />{tr("Restaurando e reiniciando o serviço...", "Restoring and restarting the service...")}</p>}
        {error && <p className="rounded-xl bg-danger/10 px-3 py-2 text-danger">{error}</p>}

        {needKey && !found && step !== "check" && (
          <form className="space-y-3" onSubmit={(e) => { e.preventDefault(); check(key.trim()); }}>
            <p>{tr("Este backup foi feito em um servidor com outra chave. Informe a TOKEN_ENCRYPTION_KEY daquele servidor (está no arquivo de configuração dele).", "This backup was made on a server with another key. Enter that server's TOKEN_ENCRYPTION_KEY (it is in its configuration file).")}</p>
            <Input type="password" autoComplete="off" autoFocus value={key} onChange={(e) => setKey(e.target.value)} placeholder="TOKEN_ENCRYPTION_KEY" />
            <Button type="submit" variant="primary" className="w-full" disabled={!key.trim()}>{tr("Conferir", "Check")}</Button>
          </form>
        )}

        {found && step !== "apply" && (
          <>
            <div className="rounded-xl border border-border p-3">
              <p><span className="text-muted-foreground">{tr("Feito em:", "Made on:")}</span> <b>{fmtDateTime(found.backup.createdAt)}</b></p>
              <p><span className="text-muted-foreground">{tr("Versão:", "Version:")}</span> {found.backup.version}</p>
              <p><span className="text-muted-foreground">{tr("Conexões:", "Connections:")}</span> <b>{found.backup.connections}</b> {tr(`(${found.backup.paired} com sessão, voltam sem QR)`, `(${found.backup.paired} with a session, back without a QR)`)}</p>
            </div>
            <div className="rounded-xl bg-warning/10 px-3 py-2 text-warning">
              {tr(`As ${found.currentConnections} conexões que estão neste servidor agora serão trocadas pelas do backup. Uma cópia do que há hoje é feita antes. O serviço reinicia.`,
                `The ${found.currentConnections} connections on this server now will be replaced by those in the backup. A copy of the current data is made first. The service restarts.`)}
            </div>
            <label className="flex cursor-pointer items-start gap-2">
              <input type="checkbox" className="mt-1" checked={sure} onChange={(e) => setSure(e.target.checked)} />
              <span>{tr("As conexões do backup não estão abertas em nenhum outro servidor.", "The connections in the backup are not open on any other server.")}</span>
            </label>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={close}>{tr("Cancelar", "Cancel")}</Button>
              <Button variant="danger" disabled={!sure} onClick={apply}><RotateCcw className="size-4" />{tr("Restaurar", "Restore")}</Button>
            </div>
          </>
        )}
      </div>
    </Modal>
  );
}
