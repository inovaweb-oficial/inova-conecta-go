// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Escolha do idioma do painel: bandeira antes do nome.
import { LANGS, setLang, useLang } from "@/lib/i18n";
import { cn } from "@/lib/utils";

// vertical: uma opção embaixo da outra (menu da conta, que é estreito).
export function LanguagePicker({ className, vertical }: { className?: string; vertical?: boolean }) {
  const lang = useLang();
  return (
    <div role="radiogroup" aria-label="Idioma / Language" className={cn("grid gap-1 rounded-xl bg-muted p-1", vertical ? "grid-cols-1" : "grid-cols-2", className)}>
      {LANGS.map(({ value, label, Flag }) => (
        <button key={value} type="button" role="radio" aria-checked={lang === value} onClick={() => setLang(value)}
          className={cn("flex items-center gap-2 rounded-lg px-2 py-2 text-xs font-semibold transition", vertical ? "justify-start px-3" : "justify-center",
            lang === value ? "bg-card text-primary shadow-sm" : "text-muted-foreground hover:text-foreground")}>
          <Flag />{label}
        </button>
      ))}
    </div>
  );
}
