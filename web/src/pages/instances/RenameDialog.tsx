// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useState } from "react";
import { Pencil } from "lucide-react";
import { api, type Instance } from "@/lib/api";
import { Button, Field, Input, Modal, useToast } from "@/components/ui";
import { tr } from "@/lib/i18n";

/** Troca o nome da conexão (sem desconectar; ID, chave e sessão continuam). */
export default function RenameDialog({ inst, open, onClose, onSaved }: { inst: Instance; open: boolean; onClose: () => void; onSaved: (i: Instance) => void }) {
  const [name, setName] = useState(inst.name);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const toast = useToast();

  // Só ao abrir: a atualização automática da tela não pode apagar o que está sendo digitado.
  useEffect(() => { if (open) { setName(inst.name); setError(""); } }, [open]); // eslint-disable-line react-hooks/exhaustive-deps

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onSaved(await api.rename(inst.id, name.trim()));
      toast(tr("Conexão renomeada.", "Connection renamed."));
      onClose();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal open={open} onClose={onClose} title={tr("Renomear conexão", "Rename connection")} icon={<Pencil className="size-5 text-primary" />}>
      <form onSubmit={submit} className="space-y-4">
        <Field label={tr("Nome", "Name")} hint={tr("Letras, números, ponto, hífen ou sublinhado (até 64).", "Letters, digits, dot, hyphen or underscore (up to 64).")}>
          <Input required autoFocus pattern="[A-Za-z0-9_.\-]{1,64}" value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <p className="text-sm text-muted-foreground">
          {tr("A conexão continua no ar, com a mesma ID, a mesma chave e sem novo QR.", "The connection stays online, with the same ID, the same key and no new QR.")}
        </p>
        {inst.settings.rabbitmq && (
          <p className="rounded-xl bg-warning/10 px-3 py-2 text-sm">
            {tr("RabbitMQ ligado: no formato padrão, o nome faz parte do nome das filas. Os próximos eventos saem em filas com o nome novo. Se o seu sistema lê filas com nome fixo, ajuste-o também.",
              "RabbitMQ is on: in the default format, the name is part of the queue names. The next events go to queues with the new name. If your system reads queues by a fixed name, update it too.")}
          </p>
        )}
        {error && <p role="alert" className="rounded-xl bg-danger/10 px-3 py-2 text-sm text-danger">{error}</p>}
        <div className="flex justify-end gap-2">
          <Button type="button" onClick={onClose}>{tr("Cancelar", "Cancel")}</Button>
          <Button type="submit" variant="primary" loading={busy} disabled={!name.trim() || name.trim() === inst.name}>{tr("Renomear", "Rename")}</Button>
        </div>
      </form>
    </Modal>
  );
}
