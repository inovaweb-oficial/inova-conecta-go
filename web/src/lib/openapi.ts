// Lê a referência da API (public/openapi.json, gerada por scripts/gen-openapi.mjs).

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

let cache: Promise<Endpoint[]> | null = null;

export function loadEndpoints(): Promise<Endpoint[]> {
  cache ||= fetch("/painel/openapi.json")
    .then((r) => r.json())
    .then((spec) => {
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
    });
  return cache;
}

export const AUTH_LABEL: Record<Endpoint["auth"], string> = {
  global: "chave global",
  conexao: "chave da conexão",
  ambas: "global ou da conexão",
  nenhuma: "sem chave",
};

export const METHOD_CLASS: Record<string, string> = {
  GET: "bg-sky-500/15 text-sky-600 dark:text-sky-400 ring-sky-500/30",
  POST: "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 ring-emerald-500/30",
  PUT: "bg-amber-500/15 text-amber-600 dark:text-amber-400 ring-amber-500/30",
  DELETE: "bg-rose-500/15 text-rose-600 dark:text-rose-400 ring-rose-500/30",
};
