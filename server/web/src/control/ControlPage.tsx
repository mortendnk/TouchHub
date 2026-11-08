import { Speaker } from "lucide-react";
import type { Device } from "../api";
import { sortedDevices, useLive } from "../live";
import { useT } from "../i18n";
import { Button, Empty } from "../ui";
import { Groups } from "./Groups";
import { NowPlaying, sourceLabel } from "./NowPlaying";
import { Presets } from "./Presets";
import { Radio } from "./Radio";
import { Scenes } from "./Scenes";
import { Soundbar } from "./Soundbar";
import { Timers } from "./Timers";
import { BluetoothCard, Recents, SpeakerSettings, StereoCard } from "./Speaker";

export function ControlPage({ deviceId, navigate }: { deviceId?: string; navigate: (to: string) => void }) {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live);
  const current = (deviceId && live.devices[deviceId]) || devices.find((d) => d.online) || devices[0];

  if (devices.length === 0) {
    return (
      <div className="mx-auto max-w-md py-16 text-center">
        <Empty>
          <span className="block font-medium text-text">{t("noDevices")}</span>
          <span className="mt-1 block">{t("noDevicesHint")}</span>
        </Empty>
        <Button className="mt-4" variant="primary" onClick={() => navigate("/manage")}>
          {t("manage")}
        </Button>
      </div>
    );
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[16rem_1fr] lg:gap-6">
      <nav aria-label={t("devices")} className="-mx-4 overflow-x-auto px-4 [scrollbar-width:none] lg:mx-0 lg:px-0">
        <ul className="flex gap-2 lg:flex-col">
          {devices.map((d) => (
            <li key={d.device_id}>
              <DeviceChip d={d} active={d.device_id === current?.device_id} onClick={() => navigate(`/control/${d.device_id}`)} />
            </li>
          ))}
        </ul>
      </nav>

      {current && (
        <div className="grid min-w-0 gap-4 xl:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-4">
            <NowPlaying device={current} />
            <Soundbar device={current} />
            <Presets device={current} />
            <Recents device={current} />
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            <Radio device={current} />
            <Scenes />
            <Timers device={current} />
            <Groups device={current} />
            <StereoCard device={current} />
            <BluetoothCard device={current} />
            <SpeakerSettings device={current} />
          </div>
        </div>
      )}
    </div>
  );
}

function DeviceChip({ d, active, onClick }: { d: Device; active: boolean; onClick: () => void }) {
  const { t } = useT();
  const np = d.now_playing;
  const status = !d.online
    ? t("offline")
    : !np || np.standby
      ? t("standby")
      : np.source === "PRODUCT"
        ? sourceLabel("PRODUCT", np.source_account === "TV" ? "TV" : np.source_account, "")
        : np.station || np.item_name || sourceLabel(np.source, undefined, t("internetRadio"));
  const zone = d.zone && d.zone.role !== "standalone";
  return (
    <button
      onClick={onClick}
      aria-current={active ? "page" : undefined}
      className={`flex min-h-14 w-56 items-center gap-3 rounded-tile border px-3 py-2 text-left transition lg:w-full ${
        active ? "border-accent bg-accent-soft" : "border-line bg-surface hover:border-muted"
      } ${d.online ? "" : "opacity-60"}`}
    >
      <span
        className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-full ${
          d.online && np && !np.standby ? "bg-accent text-on-accent" : "bg-surface2 text-muted"
        }`}
      >
        <Speaker size={18} />
      </span>
      <span className="min-w-0">
        <span className="block truncate text-sm font-semibold">{d.name}</span>
        <span className="block truncate text-xs text-muted">
          {status}
          {zone ? " · ⧉" : ""}
        </span>
      </span>
    </button>
  );
}
