// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Idioma do painel: português do Brasil ou inglês.
//
// Cada texto fica com as duas línguas lado a lado: tr("Conexões", "Connections").
// Os dois argumentos são obrigatórios, então nenhum texto fica sem tradução
// (a compilação acusa). Funciona também com JSX: tr(<>...</>, <>...</>).
//
// A escolha fica no navegador (localStorage). Na primeira visita vale o idioma
// do navegador. Trocar o idioma recria a tela inteira (main.tsx usa o idioma
// como key), então tr() pode ser chamado em qualquer lugar sem hook.

import { useSyncExternalStore } from "react";

export type Lang = "pt-BR" | "en";

const KEY = "inova-conecta-idioma";

function initial(): Lang {
  const saved = localStorage.getItem(KEY);
  if (saved === "pt-BR" || saved === "en") return saved;
  return (navigator.language || "").toLowerCase().startsWith("pt") ? "pt-BR" : "en";
}

let current: Lang = initial();
const listeners = new Set<() => void>();
document.documentElement.lang = current;

export const getLang = () => current;

export function setLang(l: Lang) {
  if (l === current) return;
  current = l;
  localStorage.setItem(KEY, l);
  document.documentElement.lang = l;
  listeners.forEach((fn) => fn());
}

export function useLang(): Lang {
  return useSyncExternalStore(
    (fn) => { listeners.add(fn); return () => listeners.delete(fn); },
    () => current,
  );
}

/** tr devolve o texto no idioma atual. */
export function tr<T>(pt: T, en: T): T {
  return current === "en" ? en : pt;
}

/** Locale para datas e números. */
export const locale = () => (current === "en" ? "en-US" : "pt-BR");

export const fmtNumber = (n: number) => n.toLocaleString(locale());
export const fmtDateTime = (d: string | number | Date) => new Date(d).toLocaleString(locale());
export const fmtTime = (d: string | number | Date) => new Date(d).toLocaleTimeString(locale());
export const fmtDate = (d: string | number | Date) => new Date(d).toLocaleDateString(locale());

// ---------- bandeiras (desenhadas: emoji de bandeira não aparece no Windows) ----------

export function FlagBR({ className = "h-3.5 w-5" }: { className?: string }) {
  return (
    <svg viewBox="0 0 20 14" className={className + " flex-none overflow-hidden rounded-[2px] ring-1 ring-black/10"} aria-hidden="true">
      <rect width="20" height="14" fill="#009c3b" />
      <path d="M10 1.6 18.2 7 10 12.4 1.8 7z" fill="#ffdf00" />
      <circle cx="10" cy="7" r="3.1" fill="#002776" />
      <path d="M7.05 6.3c2-.55 4.2-.3 5.85.75" stroke="#fff" strokeWidth=".55" fill="none" />
    </svg>
  );
}

export function FlagUS({ className = "h-3.5 w-5" }: { className?: string }) {
  const stripes = Array.from({ length: 7 }, (_, i) => <rect key={i} y={i * 2} width="20" height="1.077" fill="#b22234" transform={`translate(0 ${i * 0.154})`} />);
  return (
    <svg viewBox="0 0 20 14" className={className + " flex-none overflow-hidden rounded-[2px] ring-1 ring-black/10"} aria-hidden="true">
      <rect width="20" height="14" fill="#fff" />
      {stripes}
      <rect width="8.6" height="7.54" fill="#3c3b6e" />
      {[1.2, 3, 4.8, 6.6].flatMap((x) => [1.3, 3.75, 6.2].map((y) => <circle key={`${x}-${y}`} cx={x + (y === 3.75 ? 0.9 : 0)} cy={y} r=".45" fill="#fff" />))}
    </svg>
  );
}

export const LANGS: { value: Lang; label: string; Flag: typeof FlagBR }[] = [
  { value: "pt-BR", label: "Português (Brasil)", Flag: FlagBR },
  { value: "en", label: "English", Flag: FlagUS },
];
