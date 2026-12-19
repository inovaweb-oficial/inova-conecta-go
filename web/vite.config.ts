// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { defineConfig } from "vite";
import react from "@vitejs/plugin-react-swc";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath } from "node:url";

const dir = (p: string) => fileURLToPath(new URL(p, import.meta.url));

// O painel é servido pelo próprio binário em /painel/. O build vai direto para
// a pasta embutida (internal/panel/web).
export default defineConfig({
  base: "/painel/",
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": dir("./src") } },
  build: {
    outDir: dir("../internal/panel/web"),
    emptyOutDir: true,
    sourcemap: false,
    chunkSizeWarningLimit: 900,
  },
  server: {
    port: 5180,
    // Em desenvolvimento, a API roda no binário (porta 8095).
    proxy: { "^/(instances|instance|send|message|user|health|openapi.json)": "http://127.0.0.1:8095" },
  },
});
