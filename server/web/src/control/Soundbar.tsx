import { Minus, Plus } from "lucide-react";
import { post, type Device, type Range } from "../api";
import { putDevice } from "../live";
import { useIsAdmin } from "../session";
import { useT, type Key } from "../i18n";
import { Card, IconButton, Slider, run } from "../ui";

async function pro(d: Device, path: string, body: unknown) {
  const next = await run(() => post<Device>(`/devices/${d.device_id}${path}`, body));
  if (next) putDevice(next);
}

const CEC_MODES: { value: string; label: Key }[] = [
  { value: "CEC_MODE_ON", label: "cecOn" },
  { value: "CEC_MODE_ALTERNATE", label: "cecAlternate" },
  { value: "CEC_MODE_OFF", label: "cecOff" },
];

// Soundbar settings of the ST300 and similar products.
export function Soundbar({ device }: { device: Device }) {
  const { t } = useT();
  const admin = useIsAdmin();
  const p = device.pro;
  if (!p) return null;

  const dialog = p.audio_mode === "AUDIO_MODE_DIALOG";
  const canDialog = (p.audio_modes ?? []).includes("AUDIO_MODE_DIALOG");
  const delay = p.av_sync_delay ?? 0;

  const cecOptions = CEC_MODES.some((m) => m.value === p.cec_mode) || !p.cec_mode ? CEC_MODES : [...CEC_MODES, { value: p.cec_mode, label: "cec" as Key }];

  return (
    <Card title={t("soundbar")}>
      {canDialog && (
        <label className="flex min-h-12 cursor-pointer items-center justify-between gap-4">
          <span>
            <span className="block font-medium">{t("dialogMode")}</span>
            <span className="block text-xs text-muted">{t("dialogHint")}</span>
          </span>
          <input
            type="checkbox"
            role="switch"
            checked={dialog}
            onChange={() => pro(device, "/audio", { audio_mode: dialog ? "AUDIO_MODE_NORMAL" : "AUDIO_MODE_DIALOG" })}
            className="h-6 w-11 shrink-0 cursor-pointer appearance-none rounded-full bg-surface2 transition before:block before:h-5 before:w-5 before:translate-x-0.5 before:rounded-full before:bg-surface before:shadow before:transition checked:bg-accent checked:before:translate-x-5"
          />
        </label>
      )}

      {p.av_sync_delay !== undefined && (
        <div className="mt-3 flex items-center justify-between gap-3">
          <span>
            <span className="block font-medium">{t("avSync")}</span>
            <span className="block text-xs text-muted">{t("avSyncHint")}</span>
          </span>
          <div className="flex items-center gap-2">
            <IconButton label={`${t("avSync")} -10`} onClick={() => pro(device, "/audio", { av_sync_delay: Math.max(0, delay - 10) })} disabled={delay <= 0}>
              <Minus size={16} />
            </IconButton>
            <span className="num w-12 text-center font-semibold">{delay}</span>
            <IconButton label={`${t("avSync")} +10`} onClick={() => pro(device, "/audio", { av_sync_delay: delay + 10 })}>
              <Plus size={16} />
            </IconButton>
          </div>
        </div>
      )}

      <div className="mt-3 flex flex-col gap-1 border-t border-line pt-3">
        <RangeRow label={t("bass")} r={p.bass} onCommit={(v) => pro(device, "/tone", { bass: v })} />
        <RangeRow label={t("treble")} r={p.treble} onCommit={(v) => pro(device, "/tone", { treble: v })} />
        <RangeRow label={t("center")} r={p.center_level} onCommit={(v) => pro(device, "/levels", { center: v })} />
        {p.rear_speakers && <RangeRow label={t("rear")} r={p.rear_level} onCommit={(v) => pro(device, "/levels", { rear: v })} />}
      </div>

      {(p.rear_speakers !== undefined || p.bass_module !== undefined) && (
        <div className="mt-3 border-t border-line pt-3 text-sm">
          <p className="font-medium">{t("accessories")}</p>
          <p className="text-muted">
            {t("accessoriesRear")}: {p.rear_speakers ? t("connectedYes") : t("connectedNo")} · {t("accessoriesBass")}:{" "}
            {p.bass_module ? t("connectedYes") : t("connectedNo")}
          </p>
          <p className="mt-1 text-xs text-muted">{t("accessoriesHint")}</p>
        </div>
      )}

      <div className="mt-3 grid gap-3 border-t border-line pt-3 sm:grid-cols-2">
        {admin && p.cec_mode && (
          <label className="flex flex-col gap-1.5 text-sm">
            <span className="font-medium">{t("cec")}</span>
            <select
              className="min-h-11 rounded-tile border border-line bg-bg px-3"
              value={p.cec_mode}
              onChange={(e) => pro(device, "/cec", { mode: e.target.value })}
            >
              {cecOptions.map((m) => (
                <option key={m.value} value={m.value}>
                  {m.label === "cec" ? m.value : t(m.label)}
                </option>
              ))}
            </select>
          </label>
        )}
        {admin && p.hdmi_assignment && (
          <label className="flex flex-col gap-1.5 text-sm">
            <span className="font-medium">{t("hdmi")}</span>
            <select
              className="min-h-11 rounded-tile border border-line bg-bg px-3"
              value={p.hdmi_assignment}
              onChange={(e) => pro(device, "/hdmi", { assignment: e.target.value })}
            >
              {Array.from(new Set(["HDMI_IN_BUTTON_NONE", p.hdmi_assignment])).map((v) => (
                <option key={v} value={v}>
                  {v === "HDMI_IN_BUTTON_NONE" ? t("hdmiNone") : v.replace("HDMI_IN_BUTTON_", "")}
                </option>
              ))}
            </select>
          </label>
        )}
      </div>
    </Card>
  );
}

function RangeRow({ label, r, onCommit }: { label: string; r?: Range; onCommit: (v: number) => void }) {
  if (!r) return null;
  return (
    <div className="flex items-center gap-3">
      <span className="label w-16">{label}</span>
      <div className="flex-1">
        <Slider label={label} value={r.value} min={r.min} max={r.max} step={r.step} onCommit={onCommit} />
      </div>
      <span className="num w-10 text-right text-sm text-muted">{r.value}</span>
    </div>
  );
}
