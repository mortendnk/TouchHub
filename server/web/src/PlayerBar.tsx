import { Pause, Play, Power, SkipBack, SkipForward, Volume2, VolumeX } from "lucide-react";
import { stationArt, type Device } from "./api";
import { selectDevice, sortedDevices, useLive, useSelected } from "./live";
import { useT } from "./i18n";
import { IconButton, Slider, StationLogo } from "./ui";
import { control, sourceLabel } from "./control/NowPlaying";

// Always visible at the bottom: the current speaker with transport and
// volume, so every page (also Musik) can be controlled without scrolling.
export function PlayerBar() {
  const { t } = useT();
  const live = useLive();
  const d = useSelected();
  const devices = sortedDevices(live);

  if (!d) return null;

  const np = d.now_playing;
  const standby = !np || np.standby;
  const playing = np?.status === "PLAY_STATE" || np?.status === "BUFFERING_STATE";
  const title = standby ? t("standby") : np?.station || np?.item_name || np?.track || sourceLabel(np?.source ?? "", np?.source_account, t("internetRadio"));
  const sub = standby ? "" : np?.stream_title || [np?.artist, np?.track !== title ? np?.track : ""].filter(Boolean).join(" · ");
  const art = standby ? undefined : np?.station_id ? stationArt(np.station_id) : np?.art_url;

  return (
    <div className="fixed inset-x-0 bottom-0 z-40 border-t border-line bg-surface/95 backdrop-blur" style={{ paddingBottom: "env(safe-area-inset-bottom)" }}>
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2 sm:flex-nowrap sm:px-6">
        <div className="flex min-w-0 flex-1 items-center gap-3 sm:w-72 sm:flex-none">
          <StationLogo src={art} name={standby ? d.name : title} size={44} />
          <div className="min-w-0 flex-1">
            <select
              aria-label={t("speaker")}
              className="max-w-full truncate bg-transparent text-xs font-semibold text-muted"
              value={d.device_id}
              onChange={(e) => selectDevice(e.target.value)}
            >
              {devices.map((x) => (
                <option key={x.device_id} value={x.device_id}>
                  {x.name}
                  {x.online ? "" : ` (${t("offline")})`}
                </option>
              ))}
            </select>
            <p className="truncate text-sm font-semibold">{title}</p>
            {sub && <p className="truncate text-xs text-muted">{sub}</p>}
          </div>
        </div>

        <div className="flex items-center gap-1">
          {standby ? (
            <IconButton label={t("powerOn")} onClick={() => control(d, "/power", { on: true })} disabled={!d.online}>
              <Power size={18} />
            </IconButton>
          ) : (
            <>
              <IconButton label={t("prev")} onClick={() => control(d, "/key", { key: "PREV_TRACK" })} className="bg-transparent!">
                <SkipBack size={18} />
              </IconButton>
              <button
                aria-label={playing ? t("pause") : t("play")}
                className="inline-flex h-11 w-11 items-center justify-center rounded-full bg-accent text-on-accent"
                onClick={() => control(d, "/key", { key: "PLAY_PAUSE" })}
              >
                {playing ? <Pause size={20} /> : <Play size={20} className="translate-x-0.5" />}
              </button>
              <IconButton label={t("next")} onClick={() => control(d, "/key", { key: "NEXT_TRACK" })} className="bg-transparent!">
                <SkipForward size={18} />
              </IconButton>
            </>
          )}
        </div>

        <VolumeRow d={d} />
      </div>
    </div>
  );
}

function VolumeRow({ d }: { d: Device }) {
  const { t } = useT();
  const vol = d.volume;

  return (
    <div className="flex w-full items-center gap-2 sm:w-auto sm:flex-1">
      <IconButton
        label={vol?.muted ? t("unmute") : t("mute")}
        active={vol?.muted}
        onClick={() => control(d, "/volume", { mute: !vol?.muted })}
        disabled={!vol}
        className="h-9! w-9!"
      >
        {vol?.muted ? <VolumeX size={16} /> : <Volume2 size={16} />}
      </IconButton>
      <div className="flex-1">
        <Slider label={`${t("volume")} ${d.name}`} value={vol?.level ?? 0} onCommit={(level) => control(d, "/volume", { level })} disabled={!vol} />
      </div>
      <span className="num w-7 text-right text-sm font-semibold">{vol?.level ?? "–"}</span>
    </div>
  );
}
