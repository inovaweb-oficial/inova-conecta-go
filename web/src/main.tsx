// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { ConfirmProvider, ToastProvider } from "@/components/ui";
import { useLang } from "@/lib/i18n";

// Tema: o que a pessoa escolheu, ou o do sistema.
const saved = localStorage.getItem("inova-conecta-tema");
const dark = saved === "escuro" || ((!saved || saved === "sistema") && window.matchMedia("(prefers-color-scheme: dark)").matches);
document.documentElement.classList.toggle("dark", dark);

// Trocar o idioma recria a tela inteira com os textos novos (ver lib/i18n.tsx).
function Root() {
  const lang = useLang();
  return (
    <ToastProvider key={lang}>
      <ConfirmProvider>
        <App />
      </ConfirmProvider>
    </ToastProvider>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
