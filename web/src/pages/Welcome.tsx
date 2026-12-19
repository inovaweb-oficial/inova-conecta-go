// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Tela de boas-vindas (só na primeira abertura do painel): e-mail opcional
// para receber novidades, com a opção de pular. Respondida uma vez, não volta.
import { useState } from "react";
import { Mail } from "lucide-react";
import { setupEmail } from "@/lib/api";
import { tr } from "@/lib/i18n";
import { LanguagePicker } from "@/components/LanguagePicker";
import { Credits } from "@/components/Credits";
import { Field, Input } from "@/components/ui";
import { BorderBeam } from "@/components/magicui/border-beam";
import { BlurFade } from "@/components/magicui/blur-fade";
import { ShimmerButton } from "@/components/magicui/shimmer-button";

export default function Welcome({ onDone }: { onDone: () => void }) {
  const [email, setEmail] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError("");
    try {
      await fn();
      onDone();
    } catch (err: any) {
      // Já respondida (outra aba ou outra pessoa): segue para o login.
      if (err.status === 409) onDone();
      else setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="dot-bg relative grid min-h-full place-items-center overflow-hidden p-4">
      <div className="pointer-events-none absolute -top-40 left-1/2 h-96 w-[48rem] -translate-x-1/2 rounded-full bg-gradient-to-r from-primary/25 to-accent/25 blur-3xl" />
      <BlurFade inView>
        <form onSubmit={(e) => { e.preventDefault(); run(() => setupEmail.save(email.trim())); }}
          className="relative w-full max-w-md overflow-hidden rounded-3xl border border-border bg-card/90 p-8 shadow-2xl backdrop-blur">
          <BorderBeam size={120} duration={8} colorFrom="#8b5cf6" colorTo="#3b82f6" />
          <div className="mb-6 flex items-center gap-3">
            <img src="/painel/logo.svg" alt="" className="size-12" />
            <div>
              <h1 className="text-2xl font-extrabold gradient-text">{tr("Boas-vindas!", "Welcome!")}</h1>
              <p className="text-sm text-muted-foreground">{tr("Inova Conecta Go instalado com sucesso.", "Inova Conecta Go installed successfully.")}</p>
            </div>
          </div>
          <div className="space-y-4">
            <Field
              label={<span className="flex items-center gap-1.5"><Mail className="size-4" />{tr("Seu e-mail (opcional)", "Your email (optional)")}</span>}
              hint={tr("Usamos só para te mandar novidades do projeto.", "We only use it to send you project news.")}
            >
              <Input type="email" required autoComplete="email" maxLength={254} value={email} onChange={(e) => setEmail(e.target.value)}
                placeholder={tr("voce@empresa.com", "you@company.com")} />
            </Field>
            {error && <p role="alert" className="rounded-xl bg-danger/10 px-3 py-2 text-sm text-danger">{error}</p>}
            <ShimmerButton type="submit" disabled={busy} background="linear-gradient(90deg, #7c3aed, #2563eb)" borderRadius="14px" className="w-full py-3 text-sm font-bold">
              {busy ? tr("Salvando...", "Saving...") : tr("Continuar", "Continue")}
            </ShimmerButton>
            <button type="button" disabled={busy} onClick={() => run(setupEmail.skip)}
              className="w-full rounded-xl py-2 text-sm font-semibold text-muted-foreground transition hover:text-foreground">
              {tr("Pular", "Skip")}
            </button>
          </div>
          <LanguagePicker className="mt-4" />
          <Credits className="mt-4" />
        </form>
      </BlurFade>
    </div>
  );
}
