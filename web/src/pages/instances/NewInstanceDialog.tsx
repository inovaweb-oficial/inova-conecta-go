import { useEffect, useState } from "react";
import { CheckCircle2, PlugZap, Plus } from "lucide-react";
import { api, type Instance } from "@/lib/api";
import { Button, Field, Input, Modal, SecretField, Switch } from "@/components/ui";
import ProxyFields, { emptyProxy, type ProxyForm } from "./ProxyFields";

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
      <Modal open={open} onClose={onClose} title="Conexão criada" icon={<CheckCircle2 className="size-5 text-success" />}
        footer={<>
          <Button onClick={onClose}>Fechar</Button>
          <Button variant="primary" onClick={() => onConnect(created.instance)}><PlugZap className="size-4" />Conectar agora</Button>
        </>}>
        <div className="space-y-4">
          <p className="text-sm">A conexão <b>{created.instance.name}</b> foi criada. Esta é a chave dela:</p>
          <SecretField value={created.token} alwaysVisible />
          <p className="rounded-xl bg-primary/10 px-3 py-2 text-sm">Guarde a chave: ela dá acesso só a esta conexão. Dá para ver de novo em Configurações.</p>
        </div>
      </Modal>
    );
  }

  return (
    <Modal open={open} onClose={onClose} title="Nova conexão" icon={<Plus className="size-5 text-primary" />}>
      <form onSubmit={submit} className="space-y-4">
        <Field label="Nome" hint="Letras, números, ponto, hífen ou sublinhado (até 64).">
          <Input required autoFocus pattern="[A-Za-z0-9_.\-]{1,64}" value={name} onChange={(e) => setName(e.target.value)} placeholder="comercial" />
        </Field>
        <Field label="Empresa (opcional)" hint="Vai em todo evento, para quem recebe saber de qual empresa é.">
          <Input maxLength={64} value={tenant} onChange={(e) => setTenant(e.target.value)} placeholder="Minha Empresa" />
        </Field>
        <Field label="Chave da conexão (opcional)" hint="De 16 a 128 caracteres, sem espaços. Vazio: uma chave é gerada.">
          <Input minLength={16} maxLength={128} value={token} onChange={(e) => setToken(e.target.value)} placeholder="deixe vazio para gerar automaticamente" />
        </Field>
        <Switch checked={useProxy} onChange={setUseProxy} label="Usar proxy" hint="A conexão sai por um proxy HTTP, HTTPS ou SOCKS5." />
        {useProxy && <ProxyFields value={proxy} onChange={setProxy} />}
        {error && <p role="alert" className="rounded-xl bg-danger/10 px-3 py-2 text-sm text-danger">{error}</p>}
        <div className="flex justify-end gap-2 pt-2">
          <Button type="button" onClick={onClose}>Cancelar</Button>
          <Button type="submit" variant="primary" loading={busy}>Criar conexão</Button>
        </div>
      </form>
    </Modal>
  );
}
