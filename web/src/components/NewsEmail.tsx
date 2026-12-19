// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Caixinha discreta no rodapé do painel: "Novidades? Insira seu e-mail".
// Some de vez quando a instalação já tem e-mail salvo.
import { useEffect, useState } from "react";
import { Check, Mail } from "lucide-react";
import { api } from "@/lib/api";
import { tr } from "@/lib/i18n";

export function NewsEmail() {
  const [show, setShow] = useState(false);
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    api.contactEmail().then((s) => setShow(s.state !== "saved")).catch(() => setShow(false));
  }, []);

  if (saved) {
    return <span className="flex items-center gap-1 text-[11px] text-emerald-500"><Check className="size-3" />{tr("Obrigado! E-mail salvo.", "Thanks! Email saved.")}</span>;
  }
  if (!show) return null;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.saveContactEmail(email.trim());
      setSaved(true);
      setTimeout(() => setShow(false), 4000);
    } catch (err: any) {
      if (err.status === 409) setShow(false);
      else setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="flex items-center gap-1.5 text-[11px] text-muted-foreground" title={error || tr("Usamos só para te mandar novidades do projeto.", "We only use it to send you project news.")}>
      <Mail className="size-3" />
      <span className="hidden sm:inline">{tr("Novidades?", "News?")}</span>
      <input type="email" required maxLength={254} value={email} onChange={(e) => { setEmail(e.target.value); setError(""); }}
        placeholder={tr("Insira seu e-mail", "Enter your email")} aria-label={tr("Seu e-mail para novidades", "Your email for news")}
        className={"h-6 w-44 rounded-md border bg-transparent px-2 text-[11px] text-foreground outline-none transition focus:border-primary " + (error ? "border-danger" : "border-border")} />
      <button type="submit" disabled={busy || !email.trim()} className="rounded-md px-1.5 py-0.5 font-semibold text-primary transition hover:bg-primary/10 disabled:opacity-40">
        {busy ? "..." : "OK"}
      </button>
      {error && <span role="alert" className="text-danger">{error}</span>}
    </form>
  );
}
