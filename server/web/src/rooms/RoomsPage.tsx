import { useRef, useState } from "react";
import { Bell, BellRing, Volume2, VolumeX } from "lucide-react";
import { post, type Device } from "../api";
import { sortedDevices, useLive, useSelected } from "../live";
import { useT } from "../i18n";
import { Button, Card, Empty, Field, IconButton, Slider, inputClass, run, toast } from "../ui";
import { control } from "../control/NowPlaying";
import { Groups } from "../control/Groups";
import { Timers } from "../control/Timers";

// Everything that spans rooms: volume of every speaker, groups and "play
// everywhere", alarms and sleep timers, announcements.
export function RoomsPage() {
  const d = useSelected();

  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-4">
        <Volumes />
        <Groups device={d} />
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        {d ? <Timers device={d} /> : null}
        <Announce />
      </div>
    </div>
  );
}

// One slider per speaker plus "All", which moves every speaker by the same
// amount so the gaps set by hand stay.
function Volumes() {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live).filter((x) => x.online && x.volume);
  // Levels when a drag of "All" started, so clamping at 0 or 100 does not
  // eat the gaps while the drag lasts.
  const base = useRef<{ at: number; levels: Record<string, number> }>({
    at: 0,
    levels: {},
  });

  if (devices.length === 0) {
    return (
      <Card title={t("volume")}>
        <Empty>{t("noDevices")}</Empty>
      </Card>
    );
  }

  const top = Math.max(...devices.map((x) => x.volume!.level));

  const moveAll = (level: number) => {
    const now = Date.now();
    if (now - base.current.at > 2000) {
      base.current.levels = Object.fromEntries(devices.map((x) => [x.device_id, x.volume!.level]));
    }
    base.current.at = now;
    const levels = base.current.levels;
    const from = Math.max(...Object.values(levels));
    for (const x of devices) {
      const start = levels[x.device_id] ?? x.volume!.level;
      const next = Math.min(100, Math.max(0, start + level - from));
      if (next !== x.volume!.level) control(x, "/volume", { level: next });
    }
  };

  return (
    <Card title={t("volume")}>
      {devices.length > 1 && (
        <>
          <VolumeLine name={t("allSpeakers")} level={top} onCommit={moveAll} strong />
          <p className="mb-3 text-xs text-muted">{t("masterVolumeHint")}</p>
        </>
      )}
      <ul className="flex flex-col gap-1">
        {devices.map((x) => (
          <li key={x.device_id}>
            <VolumeLine name={x.name} device={x} level={x.volume!.level} onCommit={(level) => control(x, "/volume", { level })} />
          </li>
        ))}
      </ul>
    </Card>
  );
}

function VolumeLine({
  name,
  device,
  level,
  onCommit,
  strong,
}: {
  name: string;
  device?: Device;
  level: number;
  onCommit: (v: number) => void;
  strong?: boolean;
}) {
  const { t } = useT();
  const muted = device?.volume?.muted;
  const off = device && (!device.now_playing || device.now_playing.standby);
  return (
    <div className="flex items-center gap-2 py-1">
      <span className={`w-28 shrink-0 truncate text-sm sm:w-36 ${strong ? "font-semibold" : off ? "text-muted" : ""}`}>{name}</span>
      {device ? (
        <IconButton
          label={muted ? t("unmute") : t("mute")}
          active={muted}
          onClick={() => control(device, "/volume", { mute: !muted })}
          className="h-9! w-9! shrink-0"
        >
          {muted ? <VolumeX size={16} /> : <Volume2 size={16} />}
        </IconButton>
      ) : (
        <span className="w-9 shrink-0" />
      )}
      <div className="min-w-0 flex-1">
        <Slider label={`${t("volume")} ${name}`} value={level} onCommit={onCommit} />
      </div>
      <span className="num w-7 shrink-0 text-right text-sm font-semibold">{level}</span>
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
