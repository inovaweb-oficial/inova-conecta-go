// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import type { Proxy } from "@/lib/api";
import { Field, Input, Select } from "@/components/ui";
import { tr } from "@/lib/i18n";

export type ProxyForm = { protocol: string; host: string; port: string; username: string; password: string };

export const emptyProxy = (p?: Proxy): ProxyForm => ({
  protocol: p?.protocol || "http",
  host: p?.host || "",
  port: p?.port || "",
  username: p?.username || "",
  password: "",
});

export default function ProxyFields({ value, onChange, hasPassword }: { value: ProxyForm; onChange: (v: ProxyForm) => void; hasPassword?: boolean }) {
  const set = (k: keyof ProxyForm) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => onChange({ ...value, [k]: e.target.value });
  return (
    <div className="space-y-3 rounded-2xl border border-border p-4">
      <div className="grid gap-3 sm:grid-cols-[110px_minmax(0,1fr)_100px]">
        <Field label={tr("Protocolo", "Protocol")}>
          <Select value={value.protocol} onChange={set("protocol")}>
            <option value="http">http</option>
            <option value="https">https</option>
            <option value="socks5">socks5</option>
          </Select>
        </Field>
        <Field label="Host"><Input value={value.host} onChange={set("host")} placeholder={tr("proxy.exemplo.com", "proxy.example.com")} /></Field>
        <Field label={tr("Porta", "Port")}><Input type="number" min={1} max={65535} value={value.port} onChange={set("port")} placeholder="8080" /></Field>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={tr("Usuário", "Username")}><Input autoComplete="off" value={value.username} onChange={set("username")} /></Field>
        <Field label={tr("Senha", "Password")}>
          <Input type="password" autoComplete="new-password" value={value.password} onChange={set("password")}
            placeholder={hasPassword ? tr("•••••• guardada (vazio mantém)", "•••••• stored (empty keeps it)") : ""} />
        </Field>
      </div>
    </div>
  );
}
