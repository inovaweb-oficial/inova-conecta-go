// Créditos do projeto (avisos legais exibidos pela interface, GPL-3.0 seções
// 5(d) e 7(b)): "Inova Conecta Go", copyright e "Desenvolvido por InovaWeb".
// Fica no rodapé do painel e na tela de entrada.
import { cn } from "@/lib/utils";

const YEAR = 2026;

export function Credits({ className, compact }: { className?: string; compact?: boolean }) {
  return (
    <div className={cn("text-center text-[11px] leading-tight text-muted-foreground", className)}>
      <span className="font-bold text-emerald-500">Inova Conecta Go</span>
      {compact ? " · " : <br />}
      <span>© {YEAR} InovaWeb · Desenvolvido por{" "}
        <a href="https://github.com/inovaweb-oficial" target="_blank" rel="noreferrer" className="font-semibold hover:text-foreground">InovaWeb</a>
        {" "}· Licença GPL-3.0 ·{" "}
        <a href="https://github.com/sponsors/ddgrique" target="_blank" rel="noreferrer" className="font-semibold text-pink-500 hover:text-pink-400">♥ Apoie o projeto</a>
      </span>
    </div>
  );
}
