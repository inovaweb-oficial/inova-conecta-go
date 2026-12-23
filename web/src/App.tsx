// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { lazy, Suspense, useCallback, useDeferredValue, useEffect, useRef, useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import { BellRing, Bot, ChevronDown, DatabaseBackup, ShieldCheck, Compass, LayoutDashboard, LibraryBig, LogOut, Monitor, Moon, ScrollText, Server, Smartphone, Sun } from "lucide-react";
import { auth, health, setupEmail } from "@/lib/api";
import { myBuildID, onReconnected, startLive } from "@/lib/live";
import { cn } from "@/lib/utils";
import Login from "@/pages/Login";
import Welcome from "@/pages/Welcome";
import { NewsEmail } from "@/components/NewsEmail";
import { Credits } from "@/components/Credits";
import { LanguagePicker } from "@/components/LanguagePicker";
import { tr } from "@/lib/i18n";

// Cada página é um arquivo separado: o painel abre baixando só o necessário e
// busca os outros logo depois, com o navegador livre (preloadPages).
const FILES = {
  dashboard: () => import("@/pages/Dashboard"),
  conexoes: () => import("@/pages/Instances"),
  mcp: () => import("@/pages/ServerSettings"),
  seguranca: () => import("@/pages/Security"),
  alertas: () => import("@/pages/Alerts"),
  backup: () => import("@/pages/Backup"),
  logs: () => import("@/pages/Logs"),
  explorar: () => import("@/pages/ApiTester"),
  referencia: () => import("@/pages/ApiDocs"),
};

// O serviço foi atualizado com o painel aberto: o arquivo antigo não existe
// mais. Recarrega uma vez para pegar a versão nova.
function outdated(e: unknown): Promise<never> {
  const key = "inova-conecta-recarga", before = Number(sessionStorage.getItem(key) || 0);
  if (Date.now() - before < 30000) throw e;
  sessionStorage.setItem(key, String(Date.now()));
  location.reload();
  return new Promise(() => undefined);
}

const Dashboard = lazy(() => FILES.dashboard().catch(outdated));
const Instances = lazy(() => FILES.conexoes().catch(outdated));
const ServerSettings = lazy(() => FILES.mcp().catch(outdated));
const Security = lazy(() => FILES.seguranca().catch(outdated));
const Alerts = lazy(() => FILES.alertas().catch(outdated));
const Backup = lazy(() => FILES.backup().catch(outdated));
const Logs = lazy(() => FILES.logs().catch(outdated));
const ApiTester = lazy(() => FILES.explorar().catch(outdated));
const ApiDocs = lazy(() => FILES.referencia().catch(outdated));

async function preloadPages() {
  for (const load of Object.values(FILES)) await load().catch(() => undefined);
}

export type Page = "dashboard" | "conexoes" | "logs" | "explorar" | "referencia" | "mcp" | "seguranca" | "alertas" | "backup";

const NAV = (): { page: Page; label: string; icon: React.ReactNode }[] => [
  { page: "dashboard", label: tr("Início", "Home"), icon: <LayoutDashboard className="size-4" /> },
  { page: "conexoes", label: tr("Conexões", "Connections"), icon: <Smartphone className="size-4" /> },
  { page: "mcp", label: tr("Servidor", "Server"), icon: <Bot className="size-4" /> },
  { page: "seguranca", label: tr("Segurança", "Security"), icon: <ShieldCheck className="size-4" /> },
  { page: "alertas", label: tr("Alertas", "Alerts"), icon: <BellRing className="size-4" /> },
  { page: "backup", label: "Backup", icon: <DatabaseBackup className="size-4" /> },
  { page: "logs", label: "Logs", icon: <ScrollText className="size-4" /> },
  { page: "explorar", label: tr("Explorar API", "Explore API"), icon: <Compass className="size-4" /> },
  { page: "referencia", label: tr("Referência", "Reference"), icon: <LibraryBig className="size-4" /> },
];

const pageFromHash = (): Page => {
  const h = location.hash.replace(/^#\/?/, "").split("/")[0] as Page;
  if (h === ("servidor" as string)) return "mcp"; // endereço antigo
  return NAV().some((n) => n.page === h) ? h : "dashboard";
};

type Theme = "claro" | "escuro" | "sistema";

function applyTheme(t: Theme) {
  const dark = t === "escuro" || (t === "sistema" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.classList.toggle("dark", dark);
  localStorage.setItem("inova-conecta-tema", t);
}

export default function App() {
  const [logged, setLogged] = useState(!!auth.get());
  const [page, setPage] = useState<Page>(pageFromHash());
  const shown = useDeferredValue(page); // a aba marca na hora; o conteúdo troca quando estiver pronto
  const [version, setVersion] = useState("");
  // Tela de boas-vindas (e-mail opcional): só enquanto ninguém respondeu.
  // null = ainda conferindo; falhou = segue para o login.
  const [welcome, setWelcome] = useState<boolean | null>(logged ? false : null);

  useEffect(() => {
    if (welcome !== null) return;
    setupEmail.state().then((s) => setWelcome(s === "pending")).catch(() => setWelcome(false));
  }, [welcome]);

  useEffect(() => {
    const onHash = () => setPage(pageFromHash());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  const [newPanel, setNewPanel] = useState(false);

  useEffect(() => {
    if (!logged) return;
    const t = setTimeout(preloadPages, 800);
    return () => clearTimeout(t);
  }, [logged]);

  useEffect(() => {
    if (logged) health().then((h) => setVersion(h.version)).catch(() => setVersion(""));
  }, [logged]);

  // Tempo real (SSE) e versão nova do painel: confere a cada 60 s, ao voltar
  // para a aba e quando o canal reconecta (serviço reiniciado). Versão nova:
  // aba escondida recarrega sozinha; aberta, mostra o aviso para atualizar.
  useEffect(() => {
    if (!logged) return;
    startLive();
    const mine = myBuildID();
    const check = () => health().then((h) => {
      if (!mine || !h.panel || h.panel === mine) return;
      if (document.hidden) location.reload();
      else setNewPanel(true);
    }).catch(() => undefined);
    const t = setInterval(check, 60000);
    const onVisible = () => { if (!document.hidden) check(); };
    document.addEventListener("visibilitychange", onVisible);
    const off = onReconnected(check);
    check();
    return () => { clearInterval(t); document.removeEventListener("visibilitychange", onVisible); off(); };
  }, [logged]);

  const go = useCallback((p: Page) => { location.hash = "/" + p; }, []);
  const logout = useCallback(() => { auth.clear(); setLogged(false); }, []);

  if (!logged && welcome === null) return null;
  if (!logged && welcome) return <Welcome onDone={() => setWelcome(false)} />;
  if (!logged) return <Login onLogin={() => setLogged(true)} />;

  return (
    <div className="flex h-full flex-col">
      <header className="relative z-30 flex-none border-b border-border bg-card/80 backdrop-blur-xl">
        <div className="mx-auto flex h-14 max-w-[1600px] items-center gap-3 px-4 md:px-6">
          <button onClick={() => go("dashboard")} className="flex flex-none items-center gap-2.5">
            <img src="/painel/logo.svg" alt="" className="size-8" />
            <span className="hidden text-left leading-tight xl:block">
              <span className="block font-extrabold gradient-text">Inova Conecta Go</span>
              <span className="block text-[11px] text-muted-foreground">{version ? tr(`versão ${version}`, `version ${version}`) : tr("painel", "panel")}</span>
            </span>
          </button>

          {/* abas centrais */}
          <nav className="mx-auto flex min-w-0 items-center gap-1 overflow-x-auto rounded-full border border-border bg-muted/60 p-1">
            {NAV().map((n) => (
              <button key={n.page} onClick={() => go(n.page)} title={n.label} aria-label={n.label}
                className={cn("relative flex items-center gap-2 whitespace-nowrap rounded-full px-3 py-1.5 text-sm font-semibold transition xl:px-4",
                  page === n.page ? "text-primary-foreground" : "text-muted-foreground hover:text-foreground")}>
                {page === n.page && (
                  <span className="enter absolute inset-0 rounded-full bg-gradient-to-r from-primary to-accent shadow-md shadow-primary/30" />
                )}
                <span className="relative flex items-center gap-2">{n.icon}<span className="hidden lg:inline">{n.label}</span></span>
              </button>
            ))}
          </nav>

          <AccountMenu onLogout={logout} />
        </div>
      </header>

      {newPanel && (
        <div className="flex flex-none items-center justify-center gap-3 bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground">
          {tr("Há uma versão nova do painel.", "A new version of the panel is available.")}
          <button onClick={() => location.reload()} className="rounded-full bg-white/20 px-3 py-0.5 hover:bg-white/30">{tr("Atualizar agora", "Update now")}</button>
        </div>
      )}

      <main className={cn("min-h-0 flex-1", shown === "conexoes" || shown === "explorar" || shown === "referencia" || shown === "logs" ? "overflow-hidden" : "overflow-y-auto dot-bg")}>
        <Suspense fallback={null}>
          <div key={shown} className="enter h-full">
            {shown === "dashboard" && <Dashboard go={go} onUnauthorized={logout} />}
            {shown === "conexoes" && <Instances onUnauthorized={logout} />}
            {shown === "logs" && <Logs />}
            {shown === "mcp" && <ServerSettings />}
            {shown === "seguranca" && <Security />}
            {shown === "alertas" && <Alerts />}
            {shown === "backup" && <Backup />}
            {shown === "explorar" && <ApiTester />}
            {shown === "referencia" && <ApiDocs />}
          </div>
        </Suspense>
      </main>

      <footer className="flex flex-none flex-wrap items-center justify-center gap-x-6 gap-y-1 border-t border-border bg-card/60 px-4 py-1.5">
        <Credits compact />
        <NewsEmail />
      </footer>
    </div>
  );
}

// Menu da conta: servidor, tema e sair num lugar só.
function AccountMenu({ onLogout }: { onLogout: () => void }) {
  const [open, setOpen] = useState(false);
  const [theme, setTheme] = useState<Theme>((localStorage.getItem("inova-conecta-tema") as Theme) || "sistema");
  const ref = useRef<HTMLDivElement>(null);
  const server = auth.get()?.url.replace(/^https?:\/\//, "") || "";

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const pick = (t: Theme) => { setTheme(t); applyTheme(t); };

  return (
    <div ref={ref} className="relative flex-none">
      <button onClick={() => setOpen(!open)} aria-haspopup="menu" aria-expanded={open}
        className="flex items-center gap-2 rounded-full border border-border bg-card py-1 pl-1 pr-3 text-sm font-semibold transition hover:border-primary/50">
        <span className="grid size-7 place-items-center rounded-full bg-gradient-to-br from-primary to-accent text-[11px] font-extrabold text-white">IC</span>
        <span className="hidden md:inline">{tr("Conta", "Account")}</span>
        <ChevronDown className={cn("size-4 text-muted-foreground transition", open && "rotate-180")} />
      </button>
      <AnimatePresence>
        {open && (
          <motion.div role="menu" initial={{ opacity: 0, y: -6, scale: 0.98 }} animate={{ opacity: 1, y: 0, scale: 1 }} exit={{ opacity: 0, y: -6 }}
            className="absolute right-0 mt-2 w-72 overflow-hidden rounded-2xl border border-border bg-card shadow-2xl">
            <div className="flex items-center gap-3 border-b border-border p-4">
              <div className="grid size-9 place-items-center rounded-xl bg-primary/10 text-primary"><Server className="size-4" /></div>
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">{tr("Conectado ao servidor", "Connected to server")}</p>
                <p className="truncate text-sm font-semibold">{server}</p>
              </div>
            </div>
            <div className="p-3">
              <p className="px-1 pb-2 text-xs font-bold uppercase tracking-wide text-muted-foreground">{tr("Aparência", "Appearance")}</p>
              <div className="grid grid-cols-3 gap-1 rounded-xl bg-muted p-1">
                {([["claro", <Sun className="size-4" />, tr("Claro", "Light")], ["escuro", <Moon className="size-4" />, tr("Escuro", "Dark")], ["sistema", <Monitor className="size-4" />, tr("Sistema", "System")]] as const).map(([t, icon, label]) => (
                  <button key={t} onClick={() => pick(t)}
                    className={cn("flex flex-col items-center gap-1 rounded-lg py-2 text-xs font-semibold transition",
                      theme === t ? "bg-card text-primary shadow-sm" : "text-muted-foreground hover:text-foreground")}>
                    {icon}{label}
                  </button>
                ))}
              </div>
            </div>
            <div className="px-3 pb-3">
              <p className="px-1 pb-2 text-xs font-bold uppercase tracking-wide text-muted-foreground">{tr("Idioma", "Language")}</p>
              <LanguagePicker vertical />
            </div>
            <button role="menuitem" onClick={onLogout}
              className="flex w-full items-center gap-2 border-t border-border px-4 py-3 text-sm font-semibold text-danger transition hover:bg-danger/5">
              <LogOut className="size-4" />{tr("Sair do painel", "Sign out")}
            </button>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
