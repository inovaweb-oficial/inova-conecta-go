// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Lê a referência da API (public/openapi*.json, gerada por scripts/gen-openapi.mjs).
import { getLang, tr } from "@/lib/i18n";

export type Endpoint = {
  method: string;
  path: string;
  tag: string;
  summary: string;
  description?: string;
  auth: "global" | "conexao" | "ambas" | "nenhuma";
  body?: unknown;
  responses: { code: string; description: string; example?: unknown }[];
};

let specVersion = "";
// Versão da API no arquivo gerado (vazia até a primeira leitura).
export const apiVersion = () => specVersion;

// Um arquivo por idioma: openapi.json (inglês) e openapi.pt-BR.json.
const cache: Partial<Record<string, Promise<Endpoint[]>>> = {};

export const openapiFile = () => (getLang() === "en" ? "openapi.json" : "openapi.pt-BR.json");

export function loadEndpoints(): Promise<Endpoint[]> {
  const file = openapiFile();
  return (cache[file] ||= fetch("/painel/" + file)
    .then((r) => r.json())
    .then((spec) => {
      specVersion = spec.info?.version || "";
      const out: Endpoint[] = [];
      for (const [p, ops] of Object.entries<any>(spec.paths)) {
        for (const [m, op] of Object.entries<any>(ops)) {
          out.push({
            method: m.toUpperCase(),
            path: p,
            tag: op.tags?.[0] || "",
            summary: op.summary,
            description: op.description,
            auth: op["x-auth"],
            body: op.requestBody?.content?.["application/json"]?.example,
            responses: Object.entries<any>(op.responses).map(([code, r]) => ({
              code,
              description: r.description,
              example: r.content?.["application/json"]?.example,
            })),
          });
        }
      }
      return out;
    }));
}

export const AUTH_LABEL = (): Record<Endpoint["auth"], string> => ({
  global: tr("chave global", "global key"),
  conexao: tr("chave da conexão", "connection key"),
  ambas: tr("global ou da conexão", "global or connection key"),
  nenhuma: tr("sem chave", "no key"),
});

export const METHOD_CLASS: Record<string, string> = {
  GET: "bg-sky-500/15 text-sky-600 dark:text-sky-400 ring-sky-500/30",
  POST: "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 ring-emerald-500/30",
  PUT: "bg-amber-500/15 text-amber-600 dark:text-amber-400 ring-amber-500/30",
  DELETE: "bg-rose-500/15 text-rose-600 dark:text-rose-400 ring-rose-500/30",
};
