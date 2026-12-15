import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { ConfirmProvider, ToastProvider } from "@/components/ui";

// Tema: o que a pessoa escolheu, ou o do sistema.
const saved = localStorage.getItem("inova-conecta-tema");
const dark = saved === "escuro" || ((!saved || saved === "sistema") && window.matchMedia("(prefers-color-scheme: dark)").matches);
document.documentElement.classList.toggle("dark", dark);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ToastProvider>
      <ConfirmProvider>
        <App />
      </ConfirmProvider>
    </ToastProvider>
  </StrictMode>,
);
