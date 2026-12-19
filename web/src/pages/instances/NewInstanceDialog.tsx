// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useState } from "react";
import { CheckCircle2, PlugZap, Plus } from "lucide-react";
import { api, type Instance } from "@/lib/api";
import { Button, Field, Input, Modal, SecretField, Switch } from "@/components/ui";
import ProxyFields, { emptyProxy, type ProxyForm } from "./ProxyFields";
import { tr } from "@/lib/i18n";

export default function NewInstanceDialog({ open, onClose, onConnect }: { open: boolean; onClose: () => void; onConnect: (i: Instance) => void }) {
  const [name, setName] = useState("");
  const [tenant, setTenant] = useState("");
  const [token, setToken] = useState("");
  const [useProxy, setUseProxy] = useState(false);
  const [proxy, setProxy] = useState<ProxyForm>(emptyProxy());
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState<{ instance: Instance; token: string } | null>(null);

  useEffect(() => {
    if (open) {
      setName(""); setTenant(""); setToken(""); setUseProxy(false); setProxy(emptyProxy()); setError(""); setCreated(null);
    }
  }, [open]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const body: Record<string, unknown> = { name: name.trim(), tenant: tenant.trim() };
      if (token.trim()) body.token = token.trim();
      if (useProxy) body.proxy = proxy;
      setCreated(await api.create(body));
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (created) {
    return (
      <Modal open={open} onClose={onClose} title={tr("Conexão criada", "Connection created")} icon={<CheckCircle2 className="size-5 text-success" />}
        footer={<>
          <Button onClick={onClose}>{tr("Fechar", "Close")}</Button>
          <Button variant="primary" onClick={() => onConnect(created.instance)}><PlugZap className="size-4" />{tr("Conectar agora", "Connect now")}</Button>
        </>}>
        <div className="space-y-4">
          <p className="text-sm">{tr(<>A conexão <b>{created.instance.name}</b> foi criada. Esta é a chave dela:</>, <>The connection <b>{created.instance.name}</b> was created. This is its key:</>)}</p>
          <SecretField value={created.token} alwaysVisible />
          <p className="rounded-xl bg-primary/10 px-3 py-2 text-sm">{tr("Guarde a chave: ela dá acesso só a esta conexão. Dá para ver de novo na visão geral da conexão.", "Keep the key: it gives access to this connection only. You can see it again in the connection overview.")}</p>
        </div>
      </Modal>
    );
  }

  return (
    <Modal open={open} onClose={onClose} title={tr("Nova conexão", "New connection")} icon={<Plus className="size-5 text-primary" />}>
      <form onSubmit={submit} className="space-y-4">
        <Field label={tr("Nome", "Name")} hint={tr("Letras, números, ponto, hífen ou sublinhado (até 64).", "Letters, digits, dot, hyphen or underscore (up to 64).")}>
          <Input required autoFocus pattern="[A-Za-z0-9_.\-]{1,64}" value={name} onChange={(e) => setName(e.target.value)} placeholder={tr("comercial", "sales")} />
        </Field>
        <Field label={tr("Empresa (opcional)", "Tenant (optional)")} hint={tr("Vai em todo evento, para quem recebe saber de qual empresa é.", "Sent in every event, so the receiver knows which company it belongs to.")}>
          <Input maxLength={64} value={tenant} onChange={(e) => setTenant(e.target.value)} placeholder={tr("Minha Empresa", "My Company")} />
        </Field>
        <Field label={tr("Chave da conexão (opcional)", "Connection key (optional)")} hint={tr("De 16 a 128 caracteres, sem espaços. Vazio: uma chave é gerada.", "16 to 128 characters, no spaces. Empty: a key is generated.")}>
          <Input minLength={16} maxLength={128} value={token} onChange={(e) => setToken(e.target.value)} placeholder={tr("deixe vazio para gerar automaticamente", "leave empty to generate one")} />
        </Field>
        <Switch checked={useProxy} onChange={setUseProxy} label={tr("Usar proxy", "Use a proxy")} hint={tr("A conexão sai por um proxy HTTP, HTTPS ou SOCKS5.", "The connection goes out through an HTTP, HTTPS or SOCKS5 proxy.")} />
        {useProxy && <ProxyFields value={proxy} onChange={setProxy} />}
        {error && <p role="alert" className="rounded-xl bg-danger/10 px-3 py-2 text-sm text-danger">{error}</p>}
        <div className="flex justify-end gap-2 pt-2">
          <Button type="button" onClick={onClose}>{tr("Cancelar", "Cancel")}</Button>
          <Button type="submit" variant="primary" loading={busy}>{tr("Criar conexão", "Create connection")}</Button>
        </div>
      </form>
    </Modal>
  );
}
