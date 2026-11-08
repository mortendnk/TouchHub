import { useState } from "react";
import qrcode from "qrcode-generator";
import { post, type APIKey } from "../api";
import { useT } from "../i18n";
import { Button, Card, run } from "../ui";

// Connects the Android app: creates a client key and shows it, together
// with the server address, as a QR code the app scans.
export function AppSetup() {
  const { t } = useT();
  const [svg, setSvg] = useState<string | null>(null);
  const [link, setLink] = useState("");

  const create = async () => {
    const name = `App ${new Date().toLocaleDateString()}`;
    const k = await run(() => post<APIKey & { key: string }>("/apikeys", { name }));
    if (!k) return;
    const url = `touchhub://setup?url=${encodeURIComponent(location.origin)}&key=${encodeURIComponent(k.key)}`;
    const qr = qrcode(0, "M");
    qr.addData(url);
    qr.make();
    setSvg(qr.createSvgTag({ cellSize: 5, margin: 2, scalable: true }));
    setLink(url);
  };

  return (
    <Card title={t("appSetup")}>
      <p className="mb-3 text-sm text-muted">{t("appSetupIntro")}</p>
      {svg ? (
        <div className="flex flex-col items-center gap-2">
          {/* The SVG is generated locally from our own data. */}
          <div className="w-56 rounded-tile bg-white p-2" dangerouslySetInnerHTML={{ __html: svg }} />
          <p className="text-center text-xs break-all text-muted">{link.replace(/key=[^&]+/, "key=…")}</p>
          <Button variant="ghost" onClick={() => setSvg(null)}>
            {t("close")}
          </Button>
        </div>
      ) : (
        <Button variant="primary" onClick={create}>
          {t("appSetupButton")}
        </Button>
      )}
    </Card>
  );
}
