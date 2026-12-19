// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useState } from "react";
import { Credits } from "@/components/Credits";
import { KeyRound, Link2 } from "lucide-react";
import { login } from "@/lib/api";
import { tr } from "@/lib/i18n";
import { LanguagePicker } from "@/components/LanguagePicker";
import { Field, Input } from "@/components/ui";
import { BorderBeam } from "@/components/magicui/border-beam";
import { BlurFade } from "@/components/magicui/blur-fade";
import { ShimmerButton } from "@/components/magicui/shimmer-button";

export default function Login({ onLogin }: { onLogin: () => void }) {
  const [url, setUrl] = useState(location.origin);
  const [key, setKey] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await login(url, key.trim());
      onLogin();
    } catch (err: any) {
      setError(err.status ? err.message : tr(`Não foi possível falar com a API: ${err.message}`, `Could not reach the API: ${err.message}`));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="dot-bg relative grid min-h-full place-items-center overflow-hidden p-4">
      <div className="pointer-events-none absolute -top-40 left-1/2 h-96 w-[48rem] -translate-x-1/2 rounded-full bg-gradient-to-r from-primary/25 to-accent/25 blur-3xl" />
      <BlurFade inView>
        <form onSubmit={submit} className="relative w-full max-w-md overflow-hidden rounded-3xl border border-border bg-card/90 p-8 shadow-2xl backdrop-blur">
          <BorderBeam size={120} duration={8} colorFrom="#8b5cf6" colorTo="#3b82f6" />
          <div className="mb-7 flex items-center gap-3">
            <img src="/painel/logo.svg" alt="" className="size-12" />
            <div>
              <h1 className="text-2xl font-extrabold gradient-text">Inova Conecta Go</h1>
              <p className="text-sm text-muted-foreground">{tr("Painel de conexões", "Connections panel")}</p>
            </div>
          </div>
          <div className="space-y-4">
            <Field label={<span className="flex items-center gap-1.5"><Link2 className="size-4" />{tr("URL da API", "API URL")}</span>}>
              <Input type="url" required value={url} onChange={(e) => setUrl(e.target.value)} placeholder={tr("https://api.seudominio.com", "https://api.yourdomain.com")} />
            </Field>
            <Field
              label={<span className="flex items-center gap-1.5"><KeyRound className="size-4" />API Key (GLOBAL_API_KEY)</span>}
              hint={tr(<>É a variável <code className="rounded bg-muted px-1">GLOBAL_API_KEY</code> do <code className="rounded bg-muted px-1">.env</code> / Docker Compose do servidor.</>, <>It is the <code className="rounded bg-muted px-1">GLOBAL_API_KEY</code> variable in the server's <code className="rounded bg-muted px-1">.env</code> / Docker Compose.</>)}
            >
              <Input type="password" required autoComplete="current-password" value={key} onChange={(e) => setKey(e.target.value)} />
            </Field>
            {error && <p role="alert" className="rounded-xl bg-danger/10 px-3 py-2 text-sm text-danger">{error}</p>}
            <ShimmerButton type="submit" disabled={busy} background="linear-gradient(90deg, #7c3aed, #2563eb)" borderRadius="14px" className="w-full py-3 text-sm font-bold">
              {busy ? tr("Entrando...", "Signing in...") : tr("Entrar", "Sign in")}
            </ShimmerButton>
          </div>
          <p className="mt-5 text-center text-xs text-muted-foreground">{tr("A chave fica só nesta aba do navegador.", "The key stays only in this browser tab.")}</p>
          <LanguagePicker className="mt-4" />
          <Credits className="mt-4" />
        </form>
      </BlurFade>
    </div>
  );
}
