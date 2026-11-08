import { useEffect, useState } from "react";
import { MoreHorizontal } from "lucide-react";
import { del, get, put, stationArt, type Device, type Preset, type Station } from "../api";
import { putDevice, useLive } from "../live";
import { useT } from "../i18n";
import { Button, Card, Dialog, IconButton, StationLogo, run, toast } from "../ui";
import { control } from "./NowPlaying";

export function presetArt(p: Preset) {
  return p.station_id ? stationArt(p.station_id) : p.station?.image_url;
}

export function Presets({ device }: { device: Device }) {
  const { t } = useT();
  const [menu, setMenu] = useState<number | null>(null);
  const bySlot = new Map(device.presets.map((p) => [p.slot, p]));
  const playingSlot = device.presets.find(
    (p) => device.now_playing && !device.now_playing.standby && p.location && p.location === device.now_playing.location,
  )?.slot;

  return (
    <Card title={t("presets")}>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        {[1, 2, 3, 4, 5, 6].map((slot) => {
          const p = bySlot.get(slot);
          const active = slot === playingSlot;
          return (
            <div
              key={slot}
              className={`group relative flex min-h-20 items-center gap-3 rounded-tile border p-2.5 pr-11 transition ${
                active ? "border-accent bg-accent-soft" : "border-line bg-bg hover:border-muted"
              }`}
            >
              <button
                className="absolute inset-0 rounded-tile"
                aria-label={`${t("presetPlay")} ${slot}${p ? ": " + p.name : ""}`}
                onClick={() => (p ? control(device, `/presets/${slot}/play`) : setMenu(slot))}
              />
              {p ? (
                <StationLogo src={presetArt(p)} name={p.name} size={48} />
              ) : (
                <div className="flex h-12 w-12 items-center justify-center rounded-tile border border-dashed border-line text-muted">+</div>
              )}
              <div className="pointer-events-none min-w-0">
                <span className="num text-xs font-semibold text-muted">{slot}</span>
                <p className={`truncate text-sm font-medium ${p ? "" : "text-muted"}`}>{p ? p.name : t("presetEmpty")}</p>
              </div>
              <IconButton
                label={`${t("presetAssign")} ${slot}`}
                className="absolute top-1/2 right-1.5 h-9! w-9! -translate-y-1/2 bg-transparent!"
                onClick={() => setMenu(slot)}
              >
                <MoreHorizontal size={18} />
              </IconButton>
            </div>
          );
        })}
      </div>
      <PresetDialog device={device} slot={menu} onClose={() => setMenu(null)} />
    </Card>
  );
}

function PresetDialog({ device, slot, onClose }: { device: Device; slot: number | null; onClose: () => void }) {
  const { t } = useT();
  const live = useLive();
  const p = slot ? device.presets.find((x) => x.slot === slot) : undefined;
  const [stations, setStations] = useState<Station[]>([]);

  useEffect(() => {
    if (slot !== null) run(() => get<Station[]>("/stations?favorites=true")).then((l) => setStations(l ?? []));
  }, [slot, live.stationsRev]);

  const assign = async (st: Station) => {
    const next = await run(() => put<Device>(`/devices/${device.device_id}/presets/${slot}`, { station_id: st.id }));
    if (next) {
      putDevice(next);
      toast(`${st.name} → ${t("preset")} ${slot}`);
    }
    onClose();
  };

  const clear = async () => {
    const next = await run(() => del<Device>(`/devices/${device.device_id}/presets/${slot}`));
    if (next) putDevice(next);
    onClose();
  };

  const saveCurrent = async () => {
    const next = await run(() => put<Device>(`/devices/${device.device_id}/presets/${slot}`, { from_now_playing: true }));
    if (next) {
      putDevice(next);
      toast(t("saved"));
    }
    onClose();
  };

  return (
    <Dialog open={slot !== null} title={`${t("preset")} ${slot ?? ""}`} onClose={onClose}>
      <p className="mb-4 text-sm text-muted">{p ? p.name : t("presetEmpty")}</p>
      <div className="flex flex-wrap gap-2">
        {device.now_playing?.presetable && !device.now_playing.standby && (
          <Button variant="primary" onClick={saveCurrent}>
            {t("presetSaveCurrent")}
          </Button>
        )}
        {p && (
          <Button variant="danger" onClick={clear}>
            {t("presetClear")}
          </Button>
        )}
      </div>
      <p className="label mt-5 mb-2">{t("favorites")}</p>
      {stations.length === 0 ? (
        <p className="text-sm text-muted">{t("noFavorites")}</p>
      ) : (
        <ul className="flex max-h-72 flex-col gap-1 overflow-y-auto">
          {stations.map((st) => (
            <li key={st.id}>
              <button onClick={() => assign(st)} className="flex w-full items-center gap-3 rounded-tile p-2 text-left hover:bg-surface2">
                <StationLogo src={st.image_url ? stationArt(st.id) : undefined} name={st.name} size={36} />
                <span className="truncate text-sm">{st.name}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Dialog>
  );
}

// SlotPicker stores a station on a chosen preset of a device.
export function SlotPicker({ device, station, onDone }: { device: Device; station: Station | null; onDone: () => void }) {
  const { t } = useT();
  const bySlot = new Map(device.presets.map((p) => [p.slot, p]));

  const assign = async (slot: number) => {
    if (!station) return;
    const next = await run(() => put<Device>(`/devices/${device.device_id}/presets/${slot}`, { station_id: station.id }));
    if (next) {
      putDevice(next);
      toast(`${station.name} → ${t("preset")} ${slot}`);
    }
    onDone();
  };

  return (
    <Dialog open={station !== null} title={t("presetChooseSlot")} onClose={onDone}>
      <p className="mb-4 text-sm text-muted">
        {station?.name} · {device.name}
      </p>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
        {[1, 2, 3, 4, 5, 6].map((slot) => (
          <button
            key={slot}
            onClick={() => assign(slot)}
            className="flex min-h-14 flex-col items-start justify-center rounded-tile border border-line bg-bg px-3 text-left hover:border-accent"
          >
            <span className="num text-xs font-semibold text-muted">{slot}</span>
            <span className="w-full truncate text-sm">{bySlot.get(slot)?.name ?? t("presetEmpty")}</span>
          </button>
        ))}
      </div>
    </Dialog>
  );
}
