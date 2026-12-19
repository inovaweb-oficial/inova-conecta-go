// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

import { useEffect, useRef, useState } from "react";
import { Loader2, PlugZap, QrCode, RefreshCw, Smartphone } from "lucide-react";
import { api, blobURL, numberOf, type Instance } from "@/lib/api";
import { Button, Field, Input, Modal, Tabs, useToast } from "@/components/ui";
import { ShineBorder } from "@/components/magicui/shine-border";
import { tr } from "@/lib/i18n";

type Mode = "qr" | "code";

export default function ConnectDialog({ inst, onClose }: { inst: Instance; onClose: () => void }) {
  const [mode, setMode] = useState<Mode>("qr");
  const toast = useToast();

  // Fecha sozinho quando conecta (vale para QR e código).
  useEffect(() => {
    const t = setInterval(async () => {
      const cur = await api.get(inst.id).catch(() => null);
      if (cur?.loggedIn) {
        toast(tr(`"${cur.name}" conectada${numberOf(cur) ? ` (+${numberOf(cur)})` : ""}.`, `"${cur.name}" connected${numberOf(cur) ? ` (+${numberOf(cur)})` : ""}.`));
        onClose();
      }
    }, 2000);
    return () => clearInterval(t);
  }, [inst.id, onClose, toast]);

  return (
    <Modal open onClose={onClose} title={tr(`Conectar ${inst.name}`, `Connect ${inst.name}`)} icon={<PlugZap className="size-5 text-primary" />}>
      <div className="space-y-4">
        <Tabs value={mode} onChange={setMode} items={[
          { value: "qr", label: "QR code", icon: <QrCode className="size-4" /> },
          { value: "code", label: tr("Código de pareamento", "Pairing code"), icon: <Smartphone className="size-4" /> },
        ]} />
        {mode === "qr" ? <QRPane inst={inst} /> : <CodePane inst={inst} />}
      </div>
    </Modal>
  );
}

export function QRPane({ inst }: { inst: Instance }) {
  const [img, setImg] = useState("");
  const [count, setCount] = useState<{ count: number; max: number } | null>(null);
  const [error, setError] = useState("");
  const [expired, setExpired] = useState(false);
  const [round, setRound] = useState(0);
  const last = useRef("");

  useEffect(() => {
    let alive = true;
    let url = "";
    setImg(""); setCount(null); setError(""); setExpired(false); last.current = "";
    const tick = async () => {
      try {
        const cur = await api.get(inst.id);
        if (!alive || cur.loggedIn) return;
        if (cur.status === "qr_expired") { setExpired(true); return; }
        const qr = await api.qr(inst.id).catch(() => null);
        if (qr?.code && qr.code !== last.current) {
          last.current = qr.code;
          const next = await blobURL(`/instances/${inst.id}/qr.png`);
          if (!alive) return URL.revokeObjectURL(next);
          if (url) URL.revokeObjectURL(url);
          url = next;
          setImg(next);
        }
        if (qr?.count) setCount({ count: qr.count, max: qr.maxCount });
      } catch (e) {
        if (alive) setError((e as Error).message);
      }
    };
    api.connect(inst.id).then(tick).catch((e) => setError(e.message));
    const t = setInterval(tick, 2000);
    return () => { alive = false; clearInterval(t); if (url) URL.revokeObjectURL(url); };
  }, [inst.id, round]);

  return (
    <div className="space-y-4">
      <div className="flex flex-col items-center gap-3">
        <div className="relative grid size-72 place-items-center overflow-hidden rounded-3xl bg-white p-3">
          <ShineBorder shineColor={["#8b5cf6", "#3b82f6", "#10b981"]} borderWidth={2} duration={10} />
          {img && !expired ? <img src={img} alt="QR code" className="size-full" /> :
            expired ? <p className="px-6 text-center text-sm font-semibold text-neutral-700">{tr("O QR code expirou sem leitura.", "The QR code expired without being scanned.")}</p> :
            <Loader2 className="size-8 animate-spin text-violet-500" />}
        </div>
        {count && !expired && <p className="text-sm font-bold">{tr(`QR ${count.count} de ${count.max}`, `QR ${count.count} of ${count.max}`)}</p>}
        {expired && <Button variant="primary" onClick={() => setRound((r) => r + 1)}><RefreshCw className="size-4" />{tr("Gerar novo QR", "Generate new QR")}</Button>}
      </div>
      {error && <p role="alert" className="rounded-xl bg-danger/10 px-3 py-2 text-sm text-danger">{error}</p>}
      <ol className="list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
        <li>{tr("Abra o WhatsApp no celular.", "Open the messaging app on the phone.")}</li>
        <li>{tr(<>Vá em <b>Aparelhos conectados</b> e toque em <b>Conectar um aparelho</b>.</>, <>Go to <b>Linked devices</b> and tap <b>Link a device</b>.</>)}</li>
        <li>{tr("Aponte a câmera para o QR code. Quando conectar, esta tela volta sozinha para a visão geral.", "Point the camera at the QR code. Once connected, this screen goes back to the overview on its own.")}</li>
      </ol>
    </div>
  );
}

export function CodePane({ inst }: { inst: Instance }) {
  const [phone, setPhone] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await api.connect(inst.id, phone.replace(/\D/g, ""));
      setCode(res.pairingCode || "");
    } catch (err) {
      toast((err as Error).message, "error");
    } finally {
      setBusy(false);
    }
  };
  return (
    <form onSubmit={submit} className="space-y-4">
      <Field label={tr("Número da conta", "Account number")} hint={tr("Com DDI e DDD, só números. Ex.: 5511999998888", "With country and area code, digits only. E.g.: 5511999998888")}>
        <Input type="tel" required value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="5511999998888" />
      </Field>
      <div className="flex justify-end"><Button type="submit" variant="primary" loading={busy}>{tr("Gerar código", "Generate code")}</Button></div>
      {code && (
        <div className="space-y-3">
          <div className="relative overflow-hidden rounded-2xl bg-primary/10 py-5 text-center font-mono text-3xl font-extrabold tracking-[0.3em]">
            <ShineBorder shineColor={["#8b5cf6", "#3b82f6"]} borderWidth={2} duration={8} />
            {code}
          </div>
          <ol className="list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
            <li>{tr(<>No celular: <b>Aparelhos conectados</b> &gt; <b>Conectar um aparelho</b>.</>, <>On the phone: <b>Linked devices</b> &gt; <b>Link a device</b>.</>)}</li>
            <li>{tr(<>Toque em <b>Conectar com número de telefone</b>.</>, <>Tap <b>Link with phone number instead</b>.</>)}</li>
            <li>{tr("Digite o código acima.", "Type the code above.")}</li>
          </ol>
        </div>
      )}
    </form>
  );
}
