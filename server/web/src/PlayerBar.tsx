import { useEffect, useRef, useState } from "react";
import { Check, ChevronDown, Pause, Play, Power, SkipBack, SkipForward, Volume2, VolumeX } from "lucide-react";
import { post, stationArt, type Device } from "./api";
import { playSet, selectDevice, sortedDevices, useLive, useSelected } from "./live";
import { useT } from "./i18n";
import { IconButton, Slider, StationLogo, run, toast } from "./ui";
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
            <SpeakerMenu d={d} devices={devices} />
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

// Which speakers play: a tick joins a speaker (multiroom zone), removing the
// tick stops it there; removing the leading speaker moves the playback.
// Tapping a name only switches the speaker this page controls.
function SpeakerMenu({ d, devices }: { d: Device; devices: Device[] }) {
  const { t } = useT();
  const live = useLive();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  // The bar's backdrop blur would trap a fixed overlay, so close on any
  // press outside the menu instead.
  useEffect(() => {
    if (!open) return;
    const close = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("pointerdown", close);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("pointerdown", close);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);

  const np = d.now_playing;
  const active = d.online && !!np && !np.standby;
  const set = playSet(live, d.device_id);
  const label = set.length > 1 ? `${d.name} +${set.length - 1}` : d.name;

  const toggle = async (id: string) => {
    const next = set.includes(id) ? set.filter((x) => x !== id) : [...set, id];
    if (next.length === 0 || busy) return;
    setBusy(true);
    const res = await run(() => post<{ master: string; device_ids: string[] }>(`/devices/${d.device_id}/speakers`, { device_ids: next }));
    setBusy(false);
    if (!res) return;
    if (!res.device_ids.includes(d.device_id)) selectDevice(res.device_ids[0] ?? res.master);
    toast(t("speakersDone"));
  };

  return (
    <div className="relative" ref={box}>
      <button
        aria-label={t("playsOn")}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="inline-flex max-w-full items-center gap-0.5 text-xs font-semibold text-muted hover:text-text"
      >
        <span className="truncate">{label}</span>
        <ChevronDown size={14} className="shrink-0" />
      </button>
      {open && (
        <div className="absolute bottom-full left-0 z-50 mb-2 w-72 max-w-[calc(100vw-2rem)] rounded-tile border border-line bg-surface p-2 shadow-lg">
          <p className="label px-2 pt-1">{t("playsOn")}</p>
          <p className="px-2 pb-2 text-xs text-muted">{active ? t("speakersHint") : t("speakersIdle")}</p>
          <ul className="flex flex-col">
            {devices.map((x) => {
              const on = set.includes(x.device_id);
              const usable = active && x.online && !busy && !(on && set.length === 1);
              return (
                <li key={x.device_id} className="flex items-center gap-1">
                  <button
                    className={`min-h-11 min-w-0 flex-1 truncate rounded-tile px-2 text-left text-sm hover:bg-surface2 ${
                      x.device_id === d.device_id ? "font-semibold text-accent" : ""
                    } ${x.online ? "" : "opacity-60"}`}
                    onClick={() => {
                      selectDevice(x.device_id);
                      setOpen(false);
                    }}
                  >
                    {x.name}
                    {x.online ? "" : ` (${t("offline")})`}
                  </button>
                  {active && (
                    <button
                      role="checkbox"
                      aria-checked={on}
                      aria-label={`${t("playsOn")} ${x.name}`}
                      disabled={!usable}
                      onClick={() => toggle(x.device_id)}
                      className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-tile disabled:opacity-40 ${usable ? "hover:bg-surface2" : ""}`}
                    >
                      <span
                        className={`flex h-6 w-6 items-center justify-center rounded-md border-2 ${
                          on ? "border-accent bg-accent text-on-accent" : "border-line"
                        }`}
                      >
                        {on && <Check size={16} strokeWidth={3} />}
                      </span>
                    </button>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </div>
  );
}
