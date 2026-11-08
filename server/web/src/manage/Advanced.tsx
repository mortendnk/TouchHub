import { useEffect, useState, type FormEvent } from "react";
import { HardDriveDownload, RotateCcw, ShieldAlert, Wifi } from "lucide-react";
import { del, get, post, type Device } from "../api";
import { sortedDevices, useLive } from "../live";
import { useT } from "../i18n";
import { Badge, Button, Card, Dialog, Empty, Field, inputClass, run, toast } from "../ui";

// Functions that change a speaker for good: each asks for a confirmation the
// server checks again.

export function DeviceTools() {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live);
  const [id, setId] = useState("");
  const [dialog, setDialog] = useState<"wifi" | "reset" | null>(null);
  const d = live.devices[id] ?? devices[0];

  if (!d) return null;

  return (
    <Card
      title={
        <span className="flex items-center gap-2">
          <ShieldAlert size={18} /> {t("deviceTools")}
        </span>
      }
    >
      <p className="mb-3 text-sm text-muted">{t("deviceToolsHint")}</p>
      <select className={`${inputClass} mb-3`} value={d.device_id} onChange={(e) => setId(e.target.value)} aria-label={t("devices")}>
        {devices.map((x) => (
          <option key={x.device_id} value={x.device_id}>
            {x.name}
          </option>
        ))}
      </select>
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => setDialog("wifi")} disabled={!d.online}>
          <Wifi size={18} /> {t("wifiChange")}
        </Button>
        <Button variant="danger" onClick={() => setDialog("reset")} disabled={!d.online}>
          <RotateCcw size={18} /> {t("factoryReset")}
        </Button>
      </div>
      <WiFiDialog device={d} open={dialog === "wifi"} onClose={() => setDialog(null)} />
      <ResetDialog device={d} open={dialog === "reset"} onClose={() => setDialog(null)} />
    </Card>
  );
}

function WiFiDialog({ device, open, onClose }: { device: Device; open: boolean; onClose: () => void }) {
  const { t } = useT();
  const [ssid, setSsid] = useState("");
  const [password, setPassword] = useState("");
  const [sure, setSure] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (await run(() => post(`/devices/${device.device_id}/wifi`, { ssid: ssid.trim(), password, confirm: true }))) {
      toast(t("wifiSent"));
      onClose();
    }
  };

  return (
    <Dialog open={open} title={`${t("wifiChange")}: ${device.name}`} onClose={onClose}>
      <form onSubmit={submit} className="flex flex-col gap-4 text-sm">
        <p className="rounded-tile bg-warn/15 p-3">{t("wifiWarning")}</p>
        <Field label="SSID">
          <input className={inputClass} value={ssid} maxLength={32} onChange={(e) => setSsid(e.target.value)} required autoComplete="off" />
        </Field>
        <Field label={t("password")}>
          <input className={inputClass} type="password" value={password} maxLength={63} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" />
        </Field>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={sure} onChange={(e) => setSure(e.target.checked)} /> {t("wifiConfirm")}
        </label>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="submit" variant="primary" disabled={!sure || !ssid.trim()}>
            {t("wifiChange")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function ResetDialog({ device, open, onClose }: { device: Device; open: boolean; onClose: () => void }) {
  const { t } = useT();
  const [typed, setTyped] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const res = await run(() => post<{ backup_id: number; next: string }>(`/devices/${device.device_id}/factory-reset`, { confirm_name: typed }));
    if (res) {
      toast(`${t("factoryResetDone")} (Backup #${res.backup_id})`);
      onClose();
    }
  };

  return (
    <Dialog open={open} title={`${t("factoryReset")}: ${device.name}`} onClose={onClose}>
      <form onSubmit={submit} className="flex flex-col gap-4 text-sm">
        <p className="rounded-tile bg-danger/10 p-3">{t("factoryResetWarning")}</p>
        <Field label={`${t("typeName")}: ${device.name}`}>
          <input className={inputClass} value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" />
        </Field>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="submit" variant="danger" disabled={typed !== device.name}>
            {t("factoryReset")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

interface Firmware {
  dir: string;
  files: string[];
  approvals: { device_id: string; file: string; approved_by: string; approved_at: string; served_at?: string }[];
}

export function FirmwareCard() {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live);
  const [fw, setFw] = useState<Firmware | null>(null);
  const [deviceId, setDeviceId] = useState("");
  const [file, setFile] = useState("");
  const [word, setWord] = useState("");

  useEffect(() => {
    run(() => get<Firmware>("/firmware")).then((x) => x && setFw(x));
  }, []);

  if (!fw) return null;

  const approve = async (e: FormEvent) => {
    e.preventDefault();
    const next = await run(() => post<Firmware>("/firmware/approve", { device_id: deviceId, file, confirm: word }));
    if (next) {
      setFw(next);
      setWord("");
    }
  };

  const revoke = async (id: string) => {
    const next = await run(() => del<Firmware>(`/firmware/${id}`));
    if (next) setFw(next);
  };

  const name = (id: string) => live.devices[id]?.name ?? id;

  return (
    <Card
      title={
        <span className="flex items-center gap-2">
          <HardDriveDownload size={18} /> {t("firmware")}
        </span>
      }
    >
      <p className="mb-3 text-sm text-muted">{t("firmwareHint")}</p>
      <ul className="mb-3 flex flex-col gap-1 text-sm">
        {devices.map((d) => (
          <li key={d.device_id} className="flex items-center justify-between gap-2">
            <span>{d.name}</span>
            <span className="num text-xs text-muted">{d.firmware?.split(" ")[0]}</span>
            {d.firmware_ok ? <Badge tone="ok">OK</Badge> : <Badge tone="warn">{t("firmwareOld")}</Badge>}
          </li>
        ))}
      </ul>

      {fw.approvals.length > 0 && (
        <ul className="mb-3 flex flex-col gap-1 text-sm">
          {fw.approvals.map((a) => (
            <li key={a.device_id} className="flex items-center gap-2 rounded-tile bg-warn/15 px-3 py-2">
              <span className="flex-1">
                {name(a.device_id)}: {a.file} {a.served_at ? `(${t("firmwareServed")})` : ""}
              </span>
              <Button variant="ghost" onClick={() => revoke(a.device_id)}>
                {t("firmwareRevoke")}
              </Button>
            </li>
          ))}
        </ul>
      )}

      {fw.files.length === 0 ? (
        <Empty>
          {t("firmwareNoFiles")} <code className="text-xs">{fw.dir}</code>
        </Empty>
      ) : (
        <form onSubmit={approve} className="flex flex-col gap-2 text-sm">
          <div className="grid grid-cols-2 gap-2">
            <select className={inputClass} value={deviceId} onChange={(e) => setDeviceId(e.target.value)} required aria-label={t("devices")}>
              <option value="">{t("devices")}</option>
              {devices.map((d) => (
                <option key={d.device_id} value={d.device_id}>
                  {d.name}
                </option>
              ))}
            </select>
            <select className={inputClass} value={file} onChange={(e) => setFile(e.target.value)} required aria-label={t("firmware")}>
              <option value="">.stu</option>
              {fw.files.map((f) => (
                <option key={f}>{f}</option>
              ))}
            </select>
          </div>
          <Field label={t("firmwareConfirm")}>
            <input className={inputClass} value={word} onChange={(e) => setWord(e.target.value)} placeholder="UPDATE" autoComplete="off" />
          </Field>
          <div>
            <Button type="submit" variant="danger" disabled={word !== "UPDATE" || !deviceId || !file}>
              {t("firmwareApprove")}
            </Button>
          </div>
        </form>
      )}
    </Card>
  );
}
