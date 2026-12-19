// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useRef } from "react";
import { auth } from "@/lib/api";

// Tempo real do painel: lê GET /server/events (SSE) com fetch, porque o
// EventSource do navegador não manda a chave no cabeçalho. Cada mudança numa
// conexão (criada, apagada, status, configuração — pelo painel, pela API ou
// pelo MCP) vira o evento "ic:changed" na janela; as telas recarregam.
// Caiu: tenta de novo com espera crescente (1 s até 30 s). A cada reconexão
// manda "resync" (pode ter perdido avisos) e "ic:reconnected" (conferir versão).

export type LiveEvent = { kind: "instance" | "resync"; id?: string };

const CHANGED = "ic:changed";
const RECONNECTED = "ic:reconnected";

let started = false;

export function startLive() {
  if (started) return;
  started = true;
  let wait = 1000;
  let first = true;
  const run = async () => {
    for (;;) {
      const s = auth.get();
      if (!s) {
        started = false;
        return;
      }
      try {
        const res = await fetch(s.url + "/server/events", { headers: { apikey: s.key, Accept: "text/event-stream" }, cache: "no-store" });
        if (!res.ok || !res.body) throw new Error(String(res.status));
        wait = 1000;
        if (!first) {
          window.dispatchEvent(new CustomEvent<LiveEvent>(CHANGED, { detail: { kind: "resync" } }));
          window.dispatchEvent(new Event(RECONNECTED));
        }
        first = false;
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        let buf = "";
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          buf += dec.decode(value, { stream: true });
          let i: number;
          while ((i = buf.indexOf("\n\n")) >= 0) {
            const block = buf.slice(0, i);
            buf = buf.slice(i + 2);
            const ev = /^event: (.+)$/m.exec(block)?.[1];
            const data = /^data: (.+)$/m.exec(block)?.[1];
            if ((ev === "instance" || ev === "resync") && data) {
              try {
                window.dispatchEvent(new CustomEvent<LiveEvent>(CHANGED, { detail: JSON.parse(data) }));
              } catch { /* evento malformado: ignora */ }
            }
          }
        }
      } catch {
        /* servidor fora ou reiniciando: tenta de novo */
      }
      await new Promise((r) => setTimeout(r, wait));
      wait = Math.min(wait * 2, 30000);
    }
  };
  void run();
}

/**
 * useLive chama onChange quando algo muda (agrupando rajadas em 300 ms).
 * id: só reage a mudanças desta conexão (e aos "resync").
 */
export function useLive(onChange: () => void, id?: string) {
  const cb = useRef(onChange);
  cb.current = onChange;
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const handler = (e: Event) => {
      const d = (e as CustomEvent<LiveEvent>).detail;
      if (id && d.kind === "instance" && d.id !== id) return;
      clearTimeout(timer);
      timer = setTimeout(() => cb.current(), 300);
    };
    window.addEventListener(CHANGED, handler);
    return () => {
      window.removeEventListener(CHANGED, handler);
      clearTimeout(timer);
    };
  }, [id]);
}

/** onReconnected: o canal voltou (ex.: serviço reiniciado com versão nova). */
export function onReconnected(fn: () => void) {
  window.addEventListener(RECONNECTED, fn);
  return () => window.removeEventListener(RECONNECTED, fn);
}

/** Arquivo principal deste painel (o mesmo nome que o servidor manda em /health). */
export function myBuildID(): string {
  const src = (document.querySelector('script[type="module"][src*="/assets/index-"]') as HTMLScriptElement | null)?.src || "";
  return src.split("/").pop() || "";
}
