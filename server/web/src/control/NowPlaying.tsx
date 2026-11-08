import { Minus, Pause, Play, Plus, Power, SkipBack, SkipForward, Volume2, VolumeX } from "lucide-react";
import { post, stationArt, type Device } from "../api";
import { putDevice } from "../live";
import { useT } from "../i18n";
import { Card, IconButton, Slider, StationLogo, run } from "../ui";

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

  const sources = (device.sources ?? []).filter((s) => SWITCHABLE.includes(s.source) && s.status === "READY");

  return (
    <Card>
      <div className="flex flex-col gap-5 sm:flex-row sm:items-center">
        <div className="mx-auto sm:mx-0">
          <StationLogo src={standby ? undefined : art} name={standby ? device.name : title} size={160} />
        </div>
        <div className="min-w-0 flex-1">
          <p className="label">{device.name}</p>
          <h1 className="mt-1 truncate text-[28px] leading-tight font-semibold tracking-tight">{title}</h1>
          <p className="mt-1 min-h-6 truncate text-muted">{subtitle}</p>
          {!standby && np?.status === "BUFFERING_STATE" && <p className="mt-1 text-xs text-muted">{t("connecting")}</p>}

          <div className="mt-4 flex items-center gap-2">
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
              className="inline-flex h-14 w-14 items-center justify-center rounded-full bg-accent text-on-accent transition hover:brightness-110 disabled:opacity-40"
              onClick={() => control(device, "/key", { key: "PLAY_PAUSE" })}
              disabled={standby}
            >
              {playing ? <Pause size={24} /> : <Play size={24} className="translate-x-0.5" />}
            </button>
            <IconButton label={t("next")} onClick={() => control(device, "/key", { key: "NEXT_TRACK" })} disabled={standby}>
              <SkipForward size={20} />
            </IconButton>
          </div>
        </div>
      </div>

      <div className="mt-5 border-t border-line pt-4">
        <div className="flex items-center gap-3">
          <IconButton
            label={device.volume?.muted ? t("unmute") : t("mute")}
            active={device.volume?.muted}
            onClick={() => control(device, "/volume", { mute: !device.volume?.muted })}
            disabled={!device.volume}
          >
            {device.volume?.muted ? <VolumeX size={20} /> : <Volume2 size={20} />}
          </IconButton>
          <div className="flex-1">
            <Slider
              label={t("volume")}
              value={device.volume?.level ?? 0}
              onCommit={(level) => control(device, "/volume", { level })}
              disabled={!device.volume}
            />
          </div>
          <span className="num w-8 text-right text-lg font-semibold">{device.volume?.level ?? "–"}</span>
        </div>
        <div className="mt-1 flex items-center justify-end gap-2">
          <IconButton label={t("volumeDown")} onClick={() => control(device, "/volume", { delta: -2 })} disabled={!device.volume}>
            <Minus size={18} />
          </IconButton>
          <IconButton label={t("volumeUp")} onClick={() => control(device, "/volume", { delta: 2 })} disabled={!device.volume}>
            <Plus size={18} />
          </IconButton>
        </div>

        {device.bass?.available && device.bass.max !== device.bass.min && (
          <div className="mt-1 flex items-center gap-3">
            <span className="label w-11 text-center">{t("bass")}</span>
            <div className="flex-1">
              <Slider
                label={t("bass")}
                value={device.bass.level}
                min={device.bass.min}
                max={device.bass.max}
                onCommit={(level) => control(device, "/bass", { level })}
              />
            </div>
            <span className="num w-10 text-right text-sm text-muted">{device.bass.level}</span>
          </div>
        )}

        {sources.length > 0 && (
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
          </div>
        )}
      </div>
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
