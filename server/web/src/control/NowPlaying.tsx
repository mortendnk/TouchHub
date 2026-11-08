import { ArrowRightLeft, Bluetooth, Pause, Play, Power, Settings, SkipBack, SkipForward } from "lucide-react";
import { useState } from "react";
import { sortedDevices, useLive } from "../live";
import { post, stationArt, type Device } from "../api";
import { putDevice } from "../live";
import { useT } from "../i18n";
import { Card, Dialog, IconButton, StationLogo, run } from "../ui";
import { navigate } from "../session";

// Sources the user can switch to directly. Streaming services and radio are
// reached through presets and the radio search instead.
const SWITCHABLE = ["AUX", "BLUETOOTH", "PRODUCT"];

export async function control(d: Device, path: string, body?: unknown) {
  const next = await run(() => post<Device>(`/devices/${d.device_id}${path}`, body));
  if (next) putDevice(next);
  return next;
}

export function NowPlaying({ device }: { device: Device }) {
  const { t } = useT();
  const np = device.now_playing;
  const standby = !np || np.standby;
  const playing = np?.status === "PLAY_STATE" || np?.status === "BUFFERING_STATE";

  const title = standby
    ? t("standby")
    : np?.source === "PRODUCT"
      ? sourceLabel("PRODUCT", np.source_account === "TV" ? "TV" : np.source_account?.replace("_", " "), "")
      : np?.station || np?.item_name || np?.track || (np?.source ? sourceLabel(np.source, undefined, t("internetRadio")) : t("nothingPlaying"));
  const subtitle = standby
    ? device.type
    : np?.stream_title || [np?.artist, np?.track !== title ? np?.track : ""].filter(Boolean).join(" · ") || sourceLabel(np?.source ?? "", undefined, t("internetRadio"));
  const art = np?.station_id ? stationArt(np.station_id) : np?.art_url;

  const [moving, setMoving] = useState(false);
  const live = useLive();
  const others = sortedDevices(live).filter((x) => x.online && x.device_id !== device.device_id);
  const sources = (device.sources ?? []).filter((s) => SWITCHABLE.includes(s.source) && s.status === "READY");
  const btPairable = (device.profile.features ?? []).includes("bluetooth") && !sources.some((s) => s.source === "BLUETOOTH");

  return (
    <Card className="relative">
      {/* Secondary actions in the corner, so the transport row never overflows on a phone. */}
      <div className="absolute top-2 right-2 flex">
        <IconButton label={t("handoff")} onClick={() => setMoving(true)} disabled={standby} className="bg-transparent!">
          <ArrowRightLeft size={18} />
        </IconButton>
        <IconButton label={t("speakerSettings")} onClick={() => navigate(`/speaker/${device.device_id}`)} className="bg-transparent!">
          <Settings size={18} />
        </IconButton>
      </div>
      <div className="flex flex-col gap-5 sm:flex-row sm:items-center">
        <div className="mx-auto sm:mx-0">
          <StationLogo src={standby ? undefined : art} name={standby ? device.name : title} size={160} />
        </div>
        <div className="min-w-0 flex-1">
          <p className="label">{device.name}</p>
          <h1 className="mt-1 truncate text-[28px] leading-tight font-semibold tracking-tight">{title}</h1>
          <p className="mt-1 min-h-6 truncate text-muted">{subtitle}</p>
          {!standby && np?.status === "BUFFERING_STATE" && <p className="mt-1 text-xs text-muted">{t("connecting")}</p>}

          <div className="mt-4 flex items-center justify-center gap-3 sm:justify-start">
            <IconButton
              label={standby ? t("powerOn") : t("powerOff")}
              active={!standby}
              onClick={() => control(device, "/power", { on: standby })}
              disabled={!device.online}
            >
              <Power size={20} />
            </IconButton>
            <IconButton label={t("prev")} onClick={() => control(device, "/key", { key: "PREV_TRACK" })} disabled={standby}>
              <SkipBack size={20} />
            </IconButton>
            <button
              aria-label={playing ? t("pause") : t("play")}
              className="inline-flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-accent text-on-accent transition hover:brightness-110 disabled:opacity-40"
              onClick={() => control(device, "/key", { key: "PLAY_PAUSE" })}
              disabled={standby}
            >
              {playing ? <Pause size={22} /> : <Play size={22} className="translate-x-0.5" />}
            </button>
            <IconButton label={t("next")} onClick={() => control(device, "/key", { key: "NEXT_TRACK" })} disabled={standby}>
              <SkipForward size={20} />
            </IconButton>
          </div>
        </div>
      </div>

      <div className="mt-4">
        {(sources.length > 0 || btPairable) && (
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <span className="label mr-1">{t("source")}</span>
            {sources.map((s) => (
              <button
                key={s.source + (s.account ?? "")}
                onClick={() => control(device, "/source", { source: s.source, source_account: s.account })}
                className={`min-h-9 rounded-full px-3.5 text-sm font-medium transition ${
                  np?.source === s.source ? "bg-accent text-on-accent" : "bg-surface2 hover:brightness-95"
                }`}
              >
                {sourceLabel(s.source, s.label, t("internetRadio"))}
              </button>
            ))}
            {btPairable && (
              <button
                onClick={() => control(device, "/bluetooth", { action: "pair" })}
                className={`inline-flex min-h-9 items-center gap-1.5 rounded-full px-3.5 text-sm font-medium transition ${
                  np?.source === "BLUETOOTH" ? "bg-accent text-on-accent" : "bg-surface2 hover:brightness-95"
                }`}
              >
                <Bluetooth size={14} /> {t("btPair")}
              </button>
            )}
          </div>
        )}
      </div>
      <Dialog open={moving} title={t("handoff")} onClose={() => setMoving(false)}>
        <p className="mb-3 text-sm text-muted">{t("handoffHint")}</p>
        <ul className="flex flex-col gap-1">
          {others.map((o) => (
            <li key={o.device_id}>
              <button
                className="w-full rounded-tile p-3 text-left hover:bg-surface2"
                onClick={async () => {
                  setMoving(false);
                  await control(device, "/handoff", { to: o.device_id });
                }}
              >
                {o.name}
              </button>
            </li>
          ))}
        </ul>
      </Dialog>
    </Card>
  );
}

export function sourceLabel(source: string, label: string | undefined, radio: string) {
  if (source === "PRODUCT") return label || "TV";
  if (source === "BLUETOOTH") return "Bluetooth";
  if (source === "LOCAL_INTERNET_RADIO" || source === "TUNEIN") return radio;
  if (source === "UPNP" || source === "STORED_MUSIC") return "DLNA";
  return label || source;
}
