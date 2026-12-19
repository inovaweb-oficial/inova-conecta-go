// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useState } from "react";
import { FlaskConical, Send } from "lucide-react";
import { api, request, type Instance } from "@/lib/api";
import { cn } from "@/lib/utils";
import { tr } from "@/lib/i18n";
import { Button, Field, Input, Textarea, useToast } from "@/components/ui";

// Imagens de exemplo para os cards do carrossel (o servidor baixa a URL).
const img = (seed: string) => `https://picsum.photos/seed/${seed}/600/400`;

type Mode = { id: string; group: string; title: string; text: string; route: string; body: (n: string, msg: string) => Record<string, unknown> };

const MODES = (): Mode[] => [
  { id: "texto", group: tr("Texto (/send/text)", "Text (/send/text)"), title: tr("Texto", "Text"), text: tr("Mensagem de texto simples.", "A plain text message."), route: "/send/text",
    body: (n, msg) => ({ number: n, text: msg, formatJid: true }) },

  { id: "reply1", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Resposta (1 botão)", "Reply (1 button)"), text: tr("Um botão de resposta (quick_reply).", "One reply button (quick_reply)."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Teste do Inova Conecta Go", "Inova Conecta Go test"), description: tr("Toque no botão para responder.", "Tap the button to reply."), footer: "Inova Conecta Go",
      buttons: [{ type: "reply", id: "ok", displayText: tr("Recebi", "Got it") }] }) },
  { id: "reply3", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Resposta (3 botões)", "Reply (3 buttons)"), text: tr("Três botões de resposta, o máximo permitido.", "Three reply buttons, the maximum allowed."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Como foi o atendimento?", "How was our service?"), description: tr("Escolha uma opção.", "Choose an option."), footer: "Inova Conecta Go",
      buttons: [{ type: "reply", id: "otimo", displayText: tr("Ótimo", "Great") }, { type: "reply", id: "bom", displayText: tr("Bom", "Good") }, { type: "reply", id: "ruim", displayText: tr("Ruim", "Bad") }] }) },
  { id: "copy", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Copiar código", "Copy code"), text: tr("Copia um código para a área de transferência.", "Copies a code to the clipboard."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Seu cupom", "Your coupon"), description: tr("Use no próximo pedido.", "Use it on your next order."), footer: "Inova Conecta Go",
      buttons: [{ type: "copy", displayText: tr("Copiar cupom", "Copy coupon"), copyCode: tr("TESTE10", "TEST10") }] }) },
  { id: "url", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Abrir link", "Open link"), text: tr("Abre um endereço no navegador.", "Opens an address in the browser."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Acompanhe seu pedido", "Track your order"), description: tr("Toque para abrir.", "Tap to open."), footer: "Inova Conecta Go",
      buttons: [{ type: "url", displayText: tr("Abrir site", "Open website"), url: "https://go.dev" }] }) },
  { id: "call", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Ligar", "Call"), text: tr("Inicia uma ligação para o número.", "Starts a call to the number."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Fale com a gente", "Talk to us"), description: tr("Toque para ligar.", "Tap to call."), footer: "Inova Conecta Go",
      buttons: [{ type: "call", displayText: tr("Ligar agora", "Call now"), phoneNumber: "+" + n }] }) },
  { id: "pix", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Pix (sozinho)", "Pix (alone)"), text: tr("Pix com chave de teste. Vai sozinho na mensagem.", "Pix with a test key. It goes alone in the message."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Pagamento de TESTE (não pague)", "TEST payment (do not pay)"),
      buttons: [{ type: "pix", currency: "BRL", name: "TESTE NAO PAGAR", keyType: "random", key: "00000000-0000-0000-0000-000000000000" }] }) },
  { id: "ctas", group: tr("Botões (/send/button)", "Buttons (/send/button)"), title: tr("Ações agrupadas", "Grouped actions"), text: tr("Copiar + link + ligar na mesma mensagem.", "Copy + link + call in the same message."), route: "/send/button",
    body: (n) => ({ number: n, formatJid: true, title: tr("Pedido confirmado", "Order confirmed"), description: tr("Tudo o que você precisa num lugar.", "Everything you need in one place."), footer: "Inova Conecta Go",
      buttons: [{ type: "copy", displayText: tr("Copiar código", "Copy code"), copyCode: tr("PED-123", "ORD-123") }, { type: "url", displayText: tr("Ver pedido", "View order"), url: "https://go.dev" }, { type: "call", displayText: tr("Ligar", "Call"), phoneNumber: "+" + n }] }) },

  { id: "car-reply", group: tr("Carrossel (/send/carousel)", "Carousel (/send/carousel)"), title: tr("Carrossel com resposta", "Carousel with reply"), text: tr("3 cards com botão de resposta.", "3 cards with a reply button."), route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: tr("Escolha um plano", "Choose a plan"), footer: "Inova Conecta Go",
      cards: tr(["Básico", "Pro", "Empresa"], ["Basic", "Pro", "Business"]).map((p, i) => ({ header: { title: p, imageUrl: img("plano" + i) }, body: { text: tr(`Plano ${p}`, `${p} plan`) }, buttons: [{ type: "REPLY", displayText: tr(`Quero o ${p}`, `I want ${p}`), id: "plano_" + i }] })) }) },
  { id: "car-url", group: tr("Carrossel (/send/carousel)", "Carousel (/send/carousel)"), title: tr("Carrossel com link", "Carousel with link"), text: tr("3 cards com botão de link (no card, o link vai em id).", "3 cards with a link button (in a card, the link goes in id)."), route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: tr("Links úteis", "Useful links"), cards: tr(["Site", "Docs", "Blog"], ["Website", "Docs", "Blog"]).map((p, i) => ({ header: { title: p, imageUrl: img("link" + i) }, body: { text: p }, buttons: [{ type: "URL", displayText: tr("Abrir", "Open"), id: "https://go.dev" }] })) }) },
  { id: "car-call", group: tr("Carrossel (/send/carousel)", "Carousel (/send/carousel)"), title: tr("Carrossel com ligar", "Carousel with call"), text: tr("2 cards com botão de ligar (o telefone vai em id).", "2 cards with a call button (the phone goes in id)."), route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: tr("Atendimento", "Customer service"), cards: tr(["Vendas", "Suporte"], ["Sales", "Support"]).map((p, i) => ({ header: { title: p, imageUrl: img("tel" + i) }, body: { text: p }, buttons: [{ type: "CALL", displayText: tr("Ligar", "Call"), id: "+" + n }] })) }) },
  { id: "car-copy", group: tr("Carrossel (/send/carousel)", "Carousel (/send/carousel)"), title: tr("Carrossel com copiar", "Carousel with copy"), text: tr("3 cards com cupons diferentes.", "3 cards with different coupons."), route: "/send/carousel",
    body: (n) => ({ number: n, formatJid: true, body: tr("Cupons da semana", "Coupons of the week"), cards: ["10%", "15%", "20%"].map((p, i) => ({ header: { title: p + " off", imageUrl: img("cupom" + i) }, body: { text: tr(`Cupom de ${p}`, `${p} coupon`) }, buttons: [{ type: "COPY", displayText: tr("Copiar cupom", "Copy coupon"), copyCode: tr("CUPOM", "COUPON") + (i + 1) }] })) }) },
];

export function TestPane({ inst }: { inst: Instance }) {
  const [number, setNumber] = useState("");
  const [mode, setMode] = useState("texto");
  const [msg, setMsg] = useState(tr("Mensagem de teste do Inova Conecta Go ✅", "Inova Conecta Go test message ✅"));
  const MODES_ = MODES();
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const groups = Array.from(new Set(MODES_.map((m) => m.group)));
  const current = MODES_.find((m) => m.id === mode)!;

  const send = async () => {
    const n = number.replace(/\D/g, "");
    if (n.length < 8) return toast(tr("Informe o número de destino com DDI.", "Enter the destination number with country code."), "error");
    setBusy(true);
    try {
      const token = await api.token(inst.id);
      const res = await request<{ data?: { Info?: { ID?: string } } }>("POST", current.route, current.body(n, msg), token);
      toast(tr(`Enviado: ${current.title} (ID ${res?.data?.Info?.ID || "?"}).`, `Sent: ${current.title} (ID ${res?.data?.Info?.ID || "?"}).`));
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
              {MODES_.filter((m) => m.group === g).map((m) => (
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
        <p className="flex items-center gap-2 font-bold"><FlaskConical className="size-4 text-fuchsia-500" />{tr("Enviar teste", "Send test")}</p>
        <Field label={tr("Para (com DDI)", "To (with country code)")} hint={tr("Só números. Brasil: 55.", "Digits only. Brazil: 55.")}>
          <Input type="tel" value={number} onChange={(e) => setNumber(e.target.value)} placeholder="5511999998888" />
        </Field>
        <div className="rounded-xl bg-card px-3 py-2 text-sm"><span className="text-muted-foreground">{tr("Modelo:", "Template:")} </span><b>{current.title}</b></div>
        {mode === "texto" && <Field label={tr("Mensagem", "Message")}><Textarea value={msg} onChange={(e) => setMsg(e.target.value)} /></Field>}
        <Button variant="primary" className="w-full" loading={busy} onClick={send}><Send className="size-4" />{tr("Enviar teste", "Send test")}</Button>
        <p className="text-xs text-muted-foreground">{tr(<>Usa a chave da própria conexão. Lista (<code>/send/list</code>) não entra: não aparece no iPhone.</>, <>Uses the connection's own key. Lists (<code>/send/list</code>) are left out: they do not show on iPhone.</>)}</p>
      </div>
    </div>
  );
}
