import { useState } from "react";
import { Bell, BellRing } from "lucide-react";
import { post } from "../api";
import { sortedDevices, useLive, useSelected } from "../live";
import { useT } from "../i18n";
import { Button, Card, Empty, Field, inputClass, run, toast } from "../ui";
import { Groups } from "../control/Groups";
import { Scenes } from "../control/Scenes";
import { Timers } from "../control/Timers";

// Everything that spans rooms: groups and "play everywhere", scenes,
// alarms and sleep timers, announcements.
export function RoomsPage() {
  const d = useSelected();

  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-4">
        <Groups device={d} />
        <Scenes />
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        {d ? <Timers device={d} /> : null}
        <Announce />
      </div>
    </div>
  );
}

function Announce() {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live).filter((x) => x.online);
  const [targets, setTargets] = useState<string[]>([]);
  const [url, setUrl] = useState("");
  const [volume, setVolume] = useState("");

  if (devices.length === 0) {
    return (
      <Card title={t("announcements")}>
        <Empty>{t("noDevices")}</Empty>
      </Card>
    );
  }

  const send = async (ids: string[]) => {
    const body: Record<string, unknown> = { device_ids: ids };
    if (url.trim()) body.url = url.trim();
    if (volume) body.volume = Number(volume);
    const res = await run(() => post<{ devices: string[] }>("/announce", body));
    if (res) toast(`${t("announceStarted")}: ${res.devices.length}`);
  };

  return (
    <Card title={t("announcements")}>
      <p className="mb-3 text-sm text-muted">{t("announceHint2")}</p>
      <div className="mb-3 flex flex-wrap gap-2">
        {devices.map((x) => (
          <button
            key={x.device_id}
            onClick={() => setTargets((s) => (s.includes(x.device_id) ? s.filter((y) => y !== x.device_id) : [...s, x.device_id]))}
            className={`min-h-9 rounded-full px-3.5 text-sm font-medium ${targets.includes(x.device_id) ? "bg-accent text-on-accent" : "bg-surface2"}`}
          >
            {x.name}
          </button>
        ))}
      </div>
      <div className="grid gap-3 sm:grid-cols-[1fr_8rem]">
        <Field label={t("announceUrl")}>
          <input className={inputClass} value={url} placeholder="http://…/klingel.mp3" onChange={(e) => setUrl(e.target.value)} />
        </Field>
        <Field label={t("volume")}>
          <input className={inputClass} type="number" min={1} max={60} value={volume} placeholder={t("asIs")} onChange={(e) => setVolume(e.target.value)} />
        </Field>
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button variant="primary" onClick={() => send(targets)} disabled={targets.length === 0}>
          <Bell size={18} /> {t("announceSelected")}
        </Button>
        <Button onClick={() => send([])}>
          <BellRing size={18} /> {t("announceAll")}
        </Button>
      </div>
      <p className="mt-3 text-xs text-muted">{t("announceWebhook")}</p>
    </Card>
  );
}
