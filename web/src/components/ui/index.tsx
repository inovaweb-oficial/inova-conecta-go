// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import { Check, Copy, Eye, EyeOff, Loader2, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { tr } from "@/lib/i18n";

// ---------- botão ----------

type ButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "ghost" | "danger" | "outline";
  size?: "sm" | "md" | "icon";
  loading?: boolean;
};

export function Button({ variant = "secondary", size = "md", loading, className, children, disabled, ...props }: ButtonProps) {
  return (
    <button
      className={cn(
        "inline-flex items-center justify-center gap-2 rounded-xl font-semibold transition-all select-none",
        "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60 disabled:opacity-50 disabled:pointer-events-none",
        size === "sm" && "h-8 px-3 text-xs",
        size === "md" && "h-10 px-4 text-sm",
        size === "icon" && "h-9 w-9",
        variant === "primary" &&
          "text-primary-foreground bg-gradient-to-r from-primary to-accent shadow-lg shadow-primary/25 hover:shadow-primary/40 hover:brightness-110",
        variant === "secondary" && "bg-muted text-foreground hover:bg-muted/70 border border-border",
        variant === "outline" && "border border-border bg-card hover:border-primary/60 hover:text-primary",
        variant === "ghost" && "hover:bg-muted text-muted-foreground hover:text-foreground",
        variant === "danger" && "bg-danger text-white hover:brightness-110 shadow-lg shadow-danger/20",
        className,
      )}
      disabled={disabled || loading}
      {...props}
    >
      {loading && <Loader2 className="size-4 animate-spin" />}
      {children}
    </button>
  );
}

// ---------- campos ----------

const fieldBase =
  "w-full rounded-xl border border-border bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground/70 " +
  "transition focus:outline-none focus:ring-2 focus:ring-ring/50 focus:border-transparent disabled:opacity-60";

export const Input = React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
  ({ className, ...props }, ref) => <input ref={ref} className={cn(fieldBase, "h-10", className)} {...props} />,
);
Input.displayName = "Input";

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.TextareaHTMLAttributes<HTMLTextAreaElement>>(
  ({ className, ...props }, ref) => <textarea ref={ref} className={cn(fieldBase, "min-h-24 py-2 resize-y", className)} {...props} />,
);
Textarea.displayName = "Textarea";

export function Select({ className, children, ...props }: React.SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select className={cn(fieldBase, "h-10 pr-8", className)} {...props}>
      {children}
    </select>
  );
}

export function Field({ label, hint, children, className }: { label: React.ReactNode; hint?: React.ReactNode; children: React.ReactNode; className?: string }) {
  return (
    <label className={cn("block space-y-1.5", className)}>
      <span className="text-sm font-semibold">{label}</span>
      {children}
      {hint && <span className="block text-xs text-muted-foreground">{hint}</span>}
    </label>
  );
}

// ---------- selo ----------

const toneClass = {
  success: "bg-success/12 text-success ring-success/25",
  warning: "bg-warning/12 text-warning ring-warning/25",
  danger: "bg-danger/12 text-danger ring-danger/25",
  muted: "bg-muted text-muted-foreground ring-border",
  primary: "bg-primary/12 text-primary ring-primary/25",
};

export function Badge({ tone = "muted", children, pulse }: { tone?: keyof typeof toneClass; children: React.ReactNode; pulse?: boolean }) {
  return (
    <span className={cn("inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-bold ring-1 whitespace-nowrap", toneClass[tone])}>
      <span className="relative flex size-1.5">
        {pulse && <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-current opacity-60" />}
        <span className="relative inline-flex size-1.5 rounded-full bg-current" />
      </span>
      {children}
    </span>
  );
}

// ---------- interruptor ----------

export function Switch({ checked, onChange, label, hint }: { checked: boolean; onChange: (v: boolean) => void; label: React.ReactNode; hint?: React.ReactNode }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      onClick={() => onChange(!checked)}
      className="flex w-full items-start justify-between gap-4 rounded-xl px-3 py-2.5 text-left hover:bg-muted/60 transition"
    >
      <span>
        <span className="block text-sm font-semibold">{label}</span>
        {hint && <span className="block text-xs text-muted-foreground mt-0.5">{hint}</span>}
      </span>
      <span className={cn("relative mt-0.5 inline-flex h-6 w-11 flex-none rounded-full transition", checked ? "bg-gradient-to-r from-primary to-accent" : "bg-border")}>
        <motion.span
          layout
          transition={{ type: "spring", stiffness: 500, damping: 32 }}
          className={cn("absolute top-0.5 size-5 rounded-full bg-white shadow", checked ? "right-0.5" : "left-0.5")}
        />
      </span>
    </button>
  );
}

// ---------- cartão ----------

export function Panel({ className, children }: { className?: string; children: React.ReactNode }) {
  return <div className={cn("rounded-2xl border border-border bg-card shadow-sm", className)}>{children}</div>;
}

// ---------- janela ----------

export function Modal({
  open, onClose, title, icon, children, wide, footer,
}: {
  open: boolean; onClose: () => void; title: React.ReactNode; icon?: React.ReactNode; children: React.ReactNode; wide?: boolean; footer?: React.ReactNode;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  return (
    <AnimatePresence>
      {open && (
        <motion.div
          className="fixed inset-0 z-50 grid place-items-center bg-black/60 backdrop-blur-sm p-4"
          initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }}
          onMouseDown={(e) => e.target === e.currentTarget && onClose()}
        >
          <motion.div
            role="dialog" aria-modal="true"
            initial={{ opacity: 0, y: 16, scale: 0.98 }} animate={{ opacity: 1, y: 0, scale: 1 }} exit={{ opacity: 0, y: 10, scale: 0.98 }}
            transition={{ type: "spring", stiffness: 380, damping: 30 }}
            className={cn("relative flex max-h-[92vh] w-full flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-2xl", wide ? "max-w-3xl" : "max-w-xl")}
          >
            <header className="flex items-center justify-between gap-3 border-b border-border px-5 py-4">
              <h2 className="flex items-center gap-2 text-lg font-bold">{icon}{title}</h2>
              <Button variant="ghost" size="icon" onClick={onClose} aria-label={tr("Fechar", "Close")}><X className="size-4" /></Button>
            </header>
            <div className="overflow-y-auto px-5 py-4">{children}</div>
            {footer && <footer className="flex justify-end gap-2 border-t border-border px-5 py-3">{footer}</footer>}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

// ---------- abas ----------

export function Tabs<T extends string>({ value, onChange, items }: { value: T; onChange: (v: T) => void; items: { value: T; label: React.ReactNode; icon?: React.ReactNode }[] }) {
  return (
    <div className="flex flex-wrap gap-1 rounded-xl bg-muted p-1">
      {items.map((it) => (
        <button
          key={it.value}
          type="button"
          onClick={() => onChange(it.value)}
          className={cn("relative flex items-center gap-1.5 whitespace-nowrap rounded-lg px-3 py-1.5 text-sm font-semibold transition",
            value === it.value ? "text-foreground" : "text-muted-foreground hover:text-foreground")}
        >
          {value === it.value && <motion.span layoutId="tab-pill" className="absolute inset-0 rounded-lg bg-card shadow-sm" transition={{ type: "spring", stiffness: 500, damping: 35 }} />}
          <span className="relative flex items-center gap-1.5">{it.icon}{it.label}</span>
        </button>
      ))}
    </div>
  );
}

// ---------- chave com mostrar/copiar ----------

export function SecretField({ value, load, alwaysVisible }: { value?: string; load?: () => Promise<string>; alwaysVisible?: boolean }) {
  const [real, setReal] = useState(value || "");
  const [shown, setShown] = useState(!!alwaysVisible);
  const [copied, setCopied] = useState(false);
  const toast = useToast();
  const ensure = async () => {
    if (real || !load) return real;
    try {
      const v = await load();
      setReal(v);
      return v;
    } catch (e: any) {
      toast(e.message, "error");
      return "";
    }
  };
  return (
    <div className="flex items-center gap-2">
      <code className="flex-1 truncate rounded-xl bg-muted px-3 py-2.5 font-mono text-xs">{shown && real ? real : "•".repeat(28)}</code>
      {!alwaysVisible && (
        <Button variant="outline" size="icon" type="button" title={shown ? tr("Ocultar", "Hide") : tr("Mostrar", "Show")}
          onClick={async () => { if (!shown) await ensure(); setShown(!shown); }}>
          {shown ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </Button>
      )}
      <Button variant="outline" size="icon" type="button" title={tr("Copiar", "Copy")}
        onClick={async () => {
          const v = await ensure();
          if (!v) return;
          await navigator.clipboard.writeText(v).catch(() => toast(tr("Não foi possível copiar.", "Could not copy."), "error"));
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        }}>
        {copied ? <Check className="size-4 text-success" /> : <Copy className="size-4" />}
      </Button>
    </div>
  );
}

// ---------- avisos (toast) ----------

type ToastItem = { id: number; text: string; kind: "ok" | "error" };
const ToastCtx = createContext<(text: string, kind?: "ok" | "error") => void>(() => {});
export const useToast = () => useContext(ToastCtx);

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const push = useCallback((text: string, kind: "ok" | "error" = "ok") => {
    const id = Date.now() + Math.random();
    setItems((l) => [...l, { id, text, kind }]);
    setTimeout(() => setItems((l) => l.filter((t) => t.id !== id)), 4000);
  }, []);
  return (
    <ToastCtx.Provider value={push}>
      {children}
      <div className="pointer-events-none fixed bottom-5 right-5 z-[70] flex flex-col gap-2">
        <AnimatePresence>
          {items.map((t) => (
            <motion.div key={t.id} initial={{ opacity: 0, x: 30 }} animate={{ opacity: 1, x: 0 }} exit={{ opacity: 0, x: 30 }}
              className={cn("pointer-events-auto max-w-sm rounded-xl border px-4 py-3 text-sm font-medium shadow-xl backdrop-blur",
                t.kind === "error" ? "border-danger/40 bg-danger/90 text-white" : "border-border bg-card/95 text-foreground")}>
              {t.text}
            </motion.div>
          ))}
        </AnimatePresence>
      </div>
    </ToastCtx.Provider>
  );
}

// ---------- confirmação (janela própria) ----------

type ConfirmOpts = { title: string; message: React.ReactNode; confirmText?: string; danger?: boolean };
const ConfirmCtx = createContext<(o: ConfirmOpts) => Promise<boolean>>(async () => false);
export const useConfirm = () => useContext(ConfirmCtx);

export function ConfirmProvider({ children }: { children: React.ReactNode }) {
  const [state, setState] = useState<(ConfirmOpts & { resolve: (v: boolean) => void }) | null>(null);
  const ask = useCallback((o: ConfirmOpts) => new Promise<boolean>((resolve) => setState({ ...o, resolve })), []);
  const done = (v: boolean) => { state?.resolve(v); setState(null); };
  return (
    <ConfirmCtx.Provider value={ask}>
      {children}
      <Modal open={!!state} onClose={() => done(false)} title={state?.title || ""}
        footer={<>
          <Button onClick={() => done(false)}>{tr("Cancelar", "Cancel")}</Button>
          <Button variant={state?.danger === false ? "primary" : "danger"} onClick={() => done(true)}>{state?.confirmText || tr("Confirmar", "Confirm")}</Button>
        </>}>
        <div className="text-sm text-muted-foreground">{state?.message}</div>
      </Modal>
    </ConfirmCtx.Provider>
  );
}

export function Empty({ icon, title, children }: { icon: React.ReactNode; title: string; children?: React.ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-16 text-center">
      <div className="grid size-14 place-items-center rounded-2xl bg-muted text-muted-foreground">{icon}</div>
      <p className="font-semibold">{title}</p>
      {children && <div className="max-w-sm text-sm text-muted-foreground">{children}</div>}
    </div>
  );
}
