import { useEffect, useState, type FormEvent } from "react";
import { BellRing, Moon, Trash2 } from "lucide-react";
import { del, get, post, type Device } from "../api";
import { useLive } from "../live";
import { useT } from "../i18n";
import { Button, Card, Empty, IconButton, inputClass, run, toast } from "../ui";

interface Timer {
  id: number;
  kind: "sleep" | "alarm";
  device_id: string;
  at?: string;
  time?: string;
  days?: number[];
  preset?: number;
  volume?: number;
}

const DAYS = [1, 2, 3, 4, 5, 6, 7];

export function Timers({ device }: { device: Device }) {
  const { t, lang } = useT();
  const live = useLive();
  const [timers, setTimers] = useState<Timer[]>([]);
  const [time, setTime] = useState("07:00");
  const [days, setDays] = useState<number[]>([1, 2, 3, 4, 5]);
  const [preset, setPreset] = useState(1);
  const [volume, setVolume] = useState(20);
  const [fade, setFade] = useState(5);

  const load = () => run(() => get<Timer[]>("/timers")).then((l) => l && setTimers(l));

  useEffect(() => {
    load();
  }, []);

  const sleep = async (minutes: number) => {
    const at = new Date(Date.now() + minutes * 60_000).toISOString();
    if (await run(() => post("/timers", { kind: "sleep", device_id: device.device_id, at, fade: Math.min(5, minutes) }))) {
      toast(`${device.name}: ${t("sleepIn")} ${minutes} min`);
      load();
    }
  };

  const alarm = async (e: FormEvent) => {
    e.preventDefault();
    if (await run(() => post("/timers", { kind: "alarm", device_id: device.device_id, time, days, preset, volume, fade }))) load();
  };

  const remove = async (id: number) => {
    await run(() => del(`/timers/${id}`));
    load();
  };

  const dayName = (d: number) => new Date(2026, 10, 8 + d).toLocaleDateString(lang, { weekday: "short" });
  const name = (id: string) => live.devices[id]?.name ?? id;

  return (
    <Card title={t("timers")}>
      <div className="flex flex-wrap items-center gap-2">
        <Moon size={16} className="text-muted" />
        <span className="text-sm">{t("sleepTimer")}</span>
        {[15, 30, 60, 90].map((m) => (
          <Button key={m} onClick={() => sleep(m)}>
            {m} min
          </Button>
        ))}
      </div>

      <form onSubmit={alarm} className="mt-4 flex flex-col gap-2 border-t border-line pt-4 text-sm">
        <div className="flex items-center gap-2">
          <BellRing size={16} className="text-muted" />
          <span>{t("alarmFor")} {device.name}</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input type="time" className={`${inputClass} w-32`} value={time} onChange={(e) => setTime(e.target.value)} required />
          <label className="flex items-center gap-1">
            {t("preset")}
            <select className={`${inputClass} w-20`} value={preset} onChange={(e) => setPreset(Number(e.target.value))}>
              {[1, 2, 3, 4, 5, 6].map((n) => (
                <option key={n}>{n}</option>
              ))}
            </select>
          </label>
          <label className="flex items-center gap-1">
            {t("volume")}
            <input type="number" min={5} max={60} className={`${inputClass} w-20`} value={volume} onChange={(e) => setVolume(Number(e.target.value))} />
          </label>
          <label className="flex items-center gap-1">
            {t("fadeIn")}
            <select className={`${inputClass} w-24`} value={fade} onChange={(e) => setFade(Number(e.target.value))}>
              {[0, 2, 5, 10, 15].map((m) => (
                <option key={m} value={m}>
                  {m === 0 ? t("off") : `${m} min`}
                </option>
              ))}
            </select>
          </label>
        </div>
        <div className="flex flex-wrap gap-1">
          {DAYS.map((d) => (
            <button
              type="button"
              key={d}
              onClick={() => setDays((x) => (x.includes(d) ? x.filter((y) => y !== d) : [...x, d].sort()))}
              className={`min-h-9 rounded-full px-3 ${days.includes(d) ? "bg-accent text-on-accent" : "bg-surface2"}`}
            >
              {dayName(d)}
            </button>
          ))}
        </div>
        <div>
          <Button type="submit" variant="primary" disabled={days.length === 0}>
            {t("alarmCreate")}
          </Button>
        </div>
      </form>

      <div className="mt-4 border-t border-line pt-4">
        {timers.length === 0 ? (
          <Empty>{t("noTimers")}</Empty>
        ) : (
          <ul className="flex flex-col gap-1 text-sm">
            {timers.map((x) => (
              <li key={x.id} className="flex items-center gap-2 rounded-tile bg-bg px-3 py-1">
                {x.kind === "sleep" ? <Moon size={16} /> : <BellRing size={16} />}
                <span className="flex-1">
                  {x.kind === "sleep"
                    ? `${name(x.device_id)} · ${t("off")} ${new Date(x.at ?? "").toLocaleTimeString(lang, { hour: "2-digit", minute: "2-digit" })}`
                    : `${x.time} · ${name(x.device_id)} · ${(x.days ?? []).map(dayName).join(" ")} · ${t("preset")} ${x.preset} · ${x.volume ?? ""}`}
                </span>
                <IconButton label={t("delete")} onClick={() => remove(x.id)} className="bg-transparent!">
                  <Trash2 size={16} />
                </IconButton>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Card>
  );
}
