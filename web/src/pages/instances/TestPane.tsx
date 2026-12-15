import { useState } from "react";
import { FlaskConical, Send } from "lucide-react";
import { api, request, type Instance } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Button, Field, Input, Textarea, useToast } from "@/components/ui";

// Imagens de exemplo para os cards do carrossel (o servidor baixa a URL).
const img = (seed: string) => `https://picsum.photos/seed/${seed}/600/400`;

type Mode = { id: string; group: string; title: string; text: string; route: string; body: (n: string, msg: string) => Record<string, unknown> };

const MODES: Mode[] = [
  { id: "texto", group: "Texto (/send/text)", title: "Texto", text: "Mensagem de texto simples.", route: "/send/text",
    body: (n, msg) => ({ number: n, text: msg, formatJid: true }) },

  { id: "reply1", group: "Botões (/send/button)", title: "Resposta (1 botão)", text: "Um botão de resposta (quick_reply).", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Teste do Inova Conecta Go", description: "Toque no botão para responder.", footer: "Inova Conecta Go",
      buttons: [{ type: "reply", id: "ok", displayText: "Recebi" }] }) },
  { id: "reply3", group: "Botões (/send/button)", title: "Resposta (3 botões)", text: "Três botões de resposta, o máximo permitido.", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Como foi o atendimento?", description: "Escolha uma opção.", footer: "Inova Conecta Go",
      buttons: [{ type: "reply", id: "otimo", displayText: "Ótimo" }, { type: "reply", id: "bom", displayText: "Bom" }, { type: "reply", id: "ruim", displayText: "Ruim" }] }) },
  { id: "copy", group: "Botões (/send/button)", title: "Copiar código", text: "Copia um código para a área de transferência.", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Seu cupom", description: "Use no próximo pedido.", footer: "Inova Conecta Go",
      buttons: [{ type: "copy", displayText: "Copiar cupom", copyCode: "TESTE10" }] }) },
  { id: "url", group: "Botões (/send/button)", title: "Abrir link", text: "Abre um endereço no navegador.", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Acompanhe seu pedido", description: "Toque para abrir.", footer: "Inova Conecta Go",
      buttons: [{ type: "url", displayText: "Abrir site", url: "https://go.dev" }] }) },
  { id: "call", group: "Botões (/send/button)", title: "Ligar", text: "Inicia uma ligação para o número.", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Fale com a gente", description: "Toque para ligar.", footer: "Inova Conecta Go",
      buttons: [{ type: "call", displayText: "Ligar agora", phoneNumber: "+" + n }] }) },
  { id: "pix", group: "Botões (/send/button)", title: "Pix (sozinho)", text: "Pix com chave de teste. Vai sozinho na mensagem.", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Pagamento de TESTE (não pague)",
      buttons: [{ type: "pix", currency: "BRL", name: "TESTE NAO PAGAR", keyType: "random", key: "00000000-0000-0000-0000-000000000000" }] }) },
  { id: "ctas", group: "Botões (/send/button)", title: "Ações agrupadas", text: "Copiar + link + ligar na mesma mensagem.", route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: "Pedido confirmado", description: "Tudo o que você precisa num lugar.", footer: "Inova Conecta Go",
      buttons: [{ type: "copy", displayText: "Copiar código", copyCode: "PED-123" }, { type: "url", displayText: "Ver pedido", url: "https://go.dev" }, { type: "call", displayText: "Ligar", phoneNumber: "+" + n }] }) },

  { id: "car-reply", group: "Carrossel (/send/carousel)", title: "Carrossel com resposta", text: "3 cards com botão de resposta.", route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: "Escolha um plano", footer: "Inova Conecta Go",
      cards: ["Básico", "Pro", "Empresa"].map((p, i) => ({ header: { title: p, imageUrl: img("plano" + i) }, body: { text: `Plano ${p}` }, buttons: [{ type: "REPLY", displayText: `Quero o ${p}`, id: "plano_" + i }] })) }) },
  { id: "car-url", group: "Carrossel (/send/carousel)", title: "Carrossel com link", text: "3 cards com botão de link (no card, o link vai em id).", route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: "Links úteis", cards: ["Site", "Docs", "Blog"].map((p, i) => ({ header: { title: p, imageUrl: img("link" + i) }, body: { text: p }, buttons: [{ type: "URL", displayText: "Abrir", id: "https://go.dev" }] })) }) },
  { id: "car-call", group: "Carrossel (/send/carousel)", title: "Carrossel com ligar", text: "2 cards com botão de ligar (o telefone vai em id).", route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: "Atendimento", cards: ["Vendas", "Suporte"].map((p, i) => ({ header: { title: p, imageUrl: img("tel" + i) }, body: { text: p }, buttons: [{ type: "CALL", displayText: "Ligar", id: "+" + n }] })) }) },
  { id: "car-copy", group: "Carrossel (/send/carousel)", title: "Carrossel com copiar", text: "3 cards com cupons diferentes.", route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: "Cupons da semana", cards: ["10%", "15%", "20%"].map((p, i) => ({ header: { title: p + " off", imageUrl: img("cupom" + i) }, body: { text: `Cupom de ${p}` }, buttons: [{ type: "COPY", displayText: "Copiar cupom", copyCode: "CUPOM" + (i + 1) }] })) }) },
];

export function TestPane({ inst }: { inst: Instance }) {
  const [number, setNumber] = useState("");
  const [mode, setMode] = useState("texto");
  const [msg, setMsg] = useState("Mensagem de teste do Inova Conecta Go ✅");
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const groups = Array.from(new Set(MODES.map((m) => m.group)));
  const current = MODES.find((m) => m.id === mode)!;

  const send = async () => {
    const n = number.replace(/\D/g, "");
    if (n.length < 8) return toast("Informe o número de destino com DDI.", "error");
    setBusy(true);
    try {
      const token = await api.token(inst.id);
      const res = await request<{ data?: { Info?: { ID?: string } } }>("POST", current.route, current.body(n, msg), token);
      toast(`Enviado: ${current.title} (ID ${res?.data?.Info?.ID || "?"}).`);
    } catch (e) {
      toast((e as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1fr)_300px]">
      <div className="space-y-4">
        {groups.map((g) => (
          <div key={g}>
            <p className="mb-2 text-xs font-bold uppercase tracking-wide text-muted-foreground">{g}</p>
            <div className="grid gap-2 sm:grid-cols-2">
              {MODES.filter((m) => m.group === g).map((m) => (
                <button key={m.id} type="button" onClick={() => setMode(m.id)}
                  className={cn("rounded-xl border p-3 text-left transition",
                    mode === m.id ? "border-primary bg-primary/10 ring-1 ring-primary/40" : "border-border hover:border-primary/40 hover:bg-muted/50")}>
                  <span className="block text-sm font-bold">{m.title}</span>
                  <span className="mt-0.5 block text-xs text-muted-foreground">{m.text}</span>
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>
      <div className="h-fit space-y-4 rounded-2xl border border-border bg-muted/40 p-4 lg:sticky lg:top-0">
        <p className="flex items-center gap-2 font-bold"><FlaskConical className="size-4 text-fuchsia-500" />Enviar teste</p>
        <Field label="Para (com DDI)" hint="Só números. Brasil: 55.">
          <Input type="tel" value={number} onChange={(e) => setNumber(e.target.value)} placeholder="5511999998888" />
        </Field>
        <div className="rounded-xl bg-card px-3 py-2 text-sm"><span className="text-muted-foreground">Modelo: </span><b>{current.title}</b></div>
        {mode === "texto" && <Field label="Mensagem"><Textarea value={msg} onChange={(e) => setMsg(e.target.value)} /></Field>}
        <Button variant="primary" className="w-full" loading={busy} onClick={send}><Send className="size-4" />Enviar teste</Button>
        <p className="text-xs text-muted-foreground">Usa a chave da própria conexão. Lista (<code>/send/list</code>) não entra: não aparece no iPhone.</p>
      </div>
    </div>
  );
}
