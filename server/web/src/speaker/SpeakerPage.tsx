import { useState } from "react";
import { ArrowLeft, Pencil, RotateCcw, Wifi } from "lucide-react";
import { post, type Device } from "../api";
import { putDevice, useLive } from "../live";
import { useT } from "../i18n";
import { navigate, useIsAdmin } from "../session";
import { Button, Card, Dialog, Empty, Field, IconButton, Slider, inputClass, run } from "../ui";
import { control } from "../control/NowPlaying";
import { Soundbar } from "../control/Soundbar";
import { BluetoothCard, SpeakerSettings, StereoCard } from "../control/Speaker";
import { ResetDialog, WiFiDialog } from "../manage/Advanced";

// Everything about one speaker, grouped: sound, connections, display and
// power, pairing, maintenance. Listening stays on "Hören".
export function SpeakerPage({ id }: { id: string }) {
  const { t } = useT();
  const live = useLive();
  const admin = useIsAdmin();
  const d = live.devices[id];

  if (!d) {
    return (
      <Card>
        <Empty>{t("noDevices")}</Empty>
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <Header d={d} admin={admin} />
      <div className="grid gap-4 xl:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-4">
          <Sound d={d} />
          <Soundbar device={d} />
          <BluetoothCard device={d} />
        </div>
        <div className="flex min-w-0 flex-col gap-4">
          {admin && <SpeakerSettings device={d} />}
          {admin && <StereoCard device={d} />}
          {admin && <Maintenance d={d} />}
        </div>
      </div>
    </div>
  );
}

function Header({ d, admin }: { d: Device; admin: boolean }) {
  const { t } = useT();
  const [renaming, setRenaming] = useState(false);
  const [name, setName] = useState(d.name);

  const save = async () => {
    const next = await run(() => post<Device>(`/devices/${d.device_id}/name`, { name: name.trim() }));
    if (next) putDevice(next);
    setRenaming(false);
  };

  return (
    <div className="flex items-center gap-3">
      <IconButton label={t("prev")} onClick={() => navigate(`/control/${d.device_id}`)}>
        <ArrowLeft size={18} />
      </IconButton>
      <div className="min-w-0 flex-1">
        <h1 className="truncate text-xl font-semibold">{d.name}</h1>
        <p className="text-sm text-muted">
          {d.type} · {d.host} {d.online ? "" : `· ${t("offline")}`}
        </p>
      </div>
      {admin && (
        <IconButton label={t("rename")} onClick={() => setRenaming(true)}>
          <Pencil size={18} />
        </IconButton>
      )}
      <Dialog open={renaming} title={t("rename")} onClose={() => setRenaming(false)}>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            save();
          }}
          className="flex flex-col gap-4"
        >
          <Field label={t("name")}>
            <input className={inputClass} value={name} maxLength={64} onChange={(e) => setName(e.target.value)} autoFocus />
          </Field>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => setRenaming(false)}>
              {t("cancel")}
            </Button>
            <Button type="submit" variant="primary" disabled={!name.trim()}>
              {t("save")}
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}

function Sound({ d }: { d: Device }) {
  const { t } = useT();
  const b = d.bass;
  if (!b?.available || b.max === b.min) return null;

  return (
    <Card title={t("sound")}>
      <div className="flex items-center gap-3">
        <span className="label w-11 text-center">{t("bass")}</span>
        <div className="flex-1">
          <Slider label={t("bass")} value={b.level} min={b.min} max={b.max} onCommit={(level) => control(d, "/bass", { level })} />
        </div>
        <span className="num w-10 text-right text-sm text-muted">{b.level}</span>
      </div>
    </Card>
  );
}

function Maintenance({ d }: { d: Device }) {
  const { t } = useT();
  const [dialog, setDialog] = useState<"wifi" | "reset" | null>(null);

  return (
    <Card title={t("maintenance")}>
      <p className="mb-3 text-sm text-muted">{t("deviceToolsHint")}</p>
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
