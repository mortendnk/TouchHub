import { useEffect, useState } from "react";
import { Bluetooth, BluetoothSearching, Clock, History, Info, Speaker as SpeakerIcon, Trash2, Wifi } from "lucide-react";
import { get, hasFeature, patch, type Device, type RecentItem, type Settings } from "../api";
import { sortedDevices, useLive } from "../live";
import { useIsAdmin } from "../session";
import { useT } from "../i18n";
import { Badge, Button, Card, Dialog, Empty, Field, inputClass, run, toast } from "../ui";
import { control, sourceLabel } from "./NowPlaying";

// Settings are read when the card opens and after every change; the live
// device state (events) carries the rest.
function useSettings(device: Device) {
  const [s, setS] = useState<Settings | null>(null);
  const load = () => run(() => get<Settings>(`/devices/${device.device_id}/settings`)).then((x) => x && setS(x));

  useEffect(() => {
    setS(null);
    if (device.online) load();
    // Reload when the source list or the playing source changes (pairing, AUX name).
  }, [device.device_id, device.online, device.now_playing?.source, JSON.stringify(device.sources)]);

  return { s, setS, load };
}

// Only speakers with a Bluetooth source get the card (not the ST30 Series I).
export function BluetoothCard({ device }: { device: Device }) {
  return hasFeature(device, "bluetooth") ? <BluetoothInner device={device} /> : null;
}

function BluetoothInner({ device }: { device: Device }) {
  const { t } = useT();
  const admin = useIsAdmin();
  const { s, load } = useSettings(device);
  const [confirm, setConfirm] = useState(false);

  const bt = s?.bluetooth;
  const pairing = device.now_playing?.source === "BLUETOOTH" && !bt?.ready;

  const act = async (action: "pair" | "select" | "clear") => {
    const next = await control(device, "/bluetooth", { action });
    if (next) {
      if (action === "clear") toast(t("btCleared"));
      load();
    }
  };

  return (
    <Card title={t("bluetooth")} actions={bt?.ready ? <Badge tone="ok">{t("btReady")}</Badge> : <Badge>{t("btNone")}</Badge>}>
      {pairing && <p className="mb-3 rounded-tile bg-accent-soft p-3 text-sm">{t("btPairing")}</p>}
      <div className="flex flex-wrap gap-2">
        <Button variant="primary" onClick={() => act("pair")} disabled={!device.online}>
          <BluetoothSearching size={18} />
          {t("btPair")}
        </Button>
        {bt?.ready && (
          <Button onClick={() => act("select")} disabled={bt.active}>
            <Bluetooth size={18} />
            {t("btSelect")}
          </Button>
        )}
        {admin && (
          <Button variant="ghost" onClick={() => setConfirm(true)} disabled={!device.online}>
            <Trash2 size={18} />
            {t("btClear")}
          </Button>
        )}
      </div>
      {bt?.mac && <p className="mt-3 text-xs text-muted">MAC {bt.mac}</p>}
      <Dialog open={confirm} title={t("btClear")} onClose={() => setConfirm(false)}>
        <p className="mb-4 text-sm">{t("btClearConfirm")}</p>
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirm(false)}>
            {t("cancel")}
          </Button>
          <Button
            variant="danger"
            onClick={() => {
              setConfirm(false);
              act("clear");
            }}
          >
            {t("btClear")}
          </Button>
        </div>
      </Dialog>
    </Card>
  );
}

export function Recents({ device }: { device: Device }) {
  const { t, lang } = useT();
  const [items, setItems] = useState<RecentItem[] | null>(null);

  useEffect(() => {
    if (!device.online) {
      setItems(null);
      return;
    }
    run(() => get<RecentItem[]>(`/devices/${device.device_id}/recents`)).then((x) => setItems(x ?? []));
  }, [device.device_id, device.online, device.now_playing?.location, device.now_playing?.source]);

  const play = (it: RecentItem) => control(device, "/recents/play", { index: it.index });

  return (
    <Card title={t("recents")}>
      {!items || items.length === 0 ? (
        <Empty>{t("recentsEmpty")}</Empty>
      ) : (
        <ul className="flex max-h-80 flex-col gap-1 overflow-y-auto">
          {items.slice(0, 15).map((it) => (
            <li key={it.index}>
              <button
                onClick={() => play(it)}
                disabled={!it.playable || !device.online}
                className="flex w-full items-center gap-3 rounded-tile p-2 text-left hover:bg-surface2 disabled:opacity-50 disabled:hover:bg-transparent"
              >
                <History size={16} className="shrink-0 text-muted" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium">{it.name || sourceLabel(it.source, it.source_account, t("internetRadio"))}</span>
                  <span className="block text-xs text-muted">
                    {sourceLabel(it.source, undefined, t("internetRadio"))} ·{" "}
                    {new Date(it.played_at).toLocaleString(lang, { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" })}
                    {!it.playable && ` · ${t("recentsGone")}`}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

export function SpeakerSettings({ device }: { device: Device }) {
  const { t } = useT();
  const { s, setS } = useSettings(device);
  const [aux, setAux] = useState("");

  useEffect(() => setAux(s?.aux_name ?? ""), [s?.aux_name]);

  const change = async (body: Record<string, unknown>, done?: string) => {
    const next = await run(() => patch<Settings>(`/devices/${device.device_id}/settings`, body));
    if (next) {
      setS(next);
      toast(done ?? t("saved"));
    }
  };


  return (
    <Card title={t("speakerSettings")}>
      {!s ? (
        <Empty>{t("connecting")}</Empty>
      ) : (
        <div className="flex flex-col gap-4 text-sm">
          {s.clock && (
            <section className="flex flex-col gap-2">
              <div className="flex items-center gap-2">
                <Clock size={16} className="text-muted" />
                <label className="flex flex-1 items-center justify-between gap-3">
                  <span className="font-medium">{t("clockDisplay")}</span>
                  <input type="checkbox" className="h-5 w-5 accent-[var(--color-accent)]" checked={s.clock.enabled} onChange={(e) => change({ clock_enabled: e.target.checked })} />
                </label>
              </div>
              <div className="flex flex-wrap items-center gap-2 pl-6">
                <select className={`${inputClass} w-auto`} aria-label={t("clockFormat")} value={s.clock.format} onChange={(e) => change({ clock_format: e.target.value })}>
                  <option value="24">24 h</option>
                  <option value="12">12 h</option>
                  <option value="auto">{t("clockAuto")}</option>
                </select>
                <label className="flex items-center gap-2">
                  {t("brightness")}
                  <select className={`${inputClass} w-24`} value={Math.round(s.clock.brightness / 10) * 10} onChange={(e) => change({ clock_brightness: Number(e.target.value) })}>
                    {[10, 20, 30, 40, 50, 60, 70, 80, 90, 100].map((b) => (
                      <option key={b} value={b}>
                        {b} %
                      </option>
                    ))}
                  </select>
                </label>
                <Button onClick={() => change({ sync_clock: true }, t("clockSynced"))}>{t("clockSync")}</Button>
              </div>
              {s.clock.device_time && (
                <p className="pl-6 text-xs text-muted">
                  {t("speakerTime")}: {s.clock.device_time}
                </p>
              )}
            </section>
          )}

          {s.auto_off !== undefined && (
            <label className="flex items-center justify-between gap-3">
              <span>
                <span className="block font-medium">{t("autoOff")}</span>
                <span className="block text-xs text-muted">{t("autoOffHint")}</span>
              </span>
              <input type="checkbox" className="h-5 w-5 accent-[var(--color-accent)]" checked={s.auto_off} onChange={(e) => change({ auto_off: e.target.checked })} />
            </label>
          )}

          <label className="flex items-center justify-between gap-3">
            <span>
              <span className="block font-medium">{t("startVolume")}</span>
              <span className="block text-xs text-muted">{t("startVolumeHint")}</span>
            </span>
            <select className={`${inputClass} w-24`} value={s.start_volume ?? 0} onChange={(e) => change({ start_volume: Number(e.target.value) })}>
              {[0, 5, 10, 15, 20, 25, 30, 40].map((v) => (
                <option key={v} value={v}>
                  {v === 0 ? t("off") : v}
                </option>
              ))}
            </select>
          </label>

          {s.aux_name !== undefined && (
            <form
              className="flex items-end gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                change({ aux_name: aux });
              }}
            >
              <div className="flex-1">
                <Field label={t("auxName")}>
                  <input className={inputClass} value={aux} maxLength={32} onChange={(e) => setAux(e.target.value)} />
                </Field>
              </div>
              <Button type="submit" disabled={!aux.trim() || aux === s.aux_name}>
                {t("save")}
              </Button>
            </form>
          )}

          <details className="rounded-tile bg-bg p-3">
            <summary className="flex cursor-pointer items-center gap-2 font-medium">
              <Info size={16} className="text-muted" /> Info
            </summary>
            <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-xs">
              {s.network && (
                <>
                  <dt className="text-muted">
                    <Wifi size={12} className="inline" /> {t("network")}
                  </dt>
                  <dd>
                    {s.network.wired ? t("wiredNetwork") : `${s.network.ssid} · ${t("signal")} ${s.network.signal} · ${s.network.frequency_mhz} MHz`}
                  </dd>
                  <dt className="text-muted">IP / MAC</dt>
                  <dd className="num">
                    {s.network.ip} · {s.network.mac}
                  </dd>
                </>
              )}
              {s.components.map((c) => (
                <div key={c.category} className="contents">
                  <dt className="text-muted">{c.category}</dt>
                  <dd className="num break-all">
                    {c.version}
                    {c.serial ? ` · ${c.serial}` : ""}
                  </dd>
                </div>
              ))}
            </dl>
          </details>
        </div>
      )}
    </Card>
  );
}

// Stereo pair: two SoundTouch 10 play left and right.
export function StereoCard({ device }: { device: Device }) {
  const { t } = useT();
  const live = useLive();
  const [pair, setPair] = useState<{ paired: boolean; left?: string; right?: string } | null>(null);
  const others = sortedDevices(live).filter((d) => d.device_id !== device.device_id && hasFeature(d, "stereo_pair"));
  const [right, setRight] = useState("");

  const load = () => run(() => get<{ paired: boolean; left?: string; right?: string }>(`/devices/${device.device_id}/stereo`)).then((p) => p && setPair(p));

  useEffect(() => {
    if (hasFeature(device, "stereo_pair") && device.online) load();
  }, [device.device_id, device.online]);

  if (!hasFeature(device, "stereo_pair")) return null;

  const name = (id?: string) => (id && live.devices[id]?.name) || id || "";

  return (
    <Card title={t("stereo")}>
      {pair?.paired ? (
        <div className="flex flex-wrap items-center gap-3 text-sm">
          <span>
            {t("stereoLeft")}: {name(pair.left)} · {t("stereoRight")}: {name(pair.right)}
          </span>
          <Button onClick={async () => (await control(device, "/stereo")) && load()}>{t("stereoUnpair")}</Button>
        </div>
      ) : others.length === 0 ? (
        <Empty>{t("stereoNeedsTwo")}</Empty>
      ) : (
        <div className="flex flex-wrap items-end gap-2 text-sm">
          <Field label={`${t("stereoRight")} (${device.name} = ${t("stereoLeft")})`}>
            <select className={inputClass} value={right} onChange={(e) => setRight(e.target.value)}>
              <option value="">-</option>
              {others.map((o) => (
                <option key={o.device_id} value={o.device_id}>
                  {o.name}
                </option>
              ))}
            </select>
          </Field>
          <Button variant="primary" disabled={!right} onClick={async () => (await control(device, "/stereo", { right })) && load()}>
            <SpeakerIcon size={18} /> {t("stereoPair")}
          </Button>
        </div>
      )}
    </Card>
  );
}
