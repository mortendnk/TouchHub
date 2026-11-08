import { useState, type FormEvent } from "react";
import { RefreshCw, Search, Trash2 } from "lucide-react";
import { del, post, type Device, type Found } from "../api";
import { putDevice, removeDevice, sortedDevices, useLive } from "../live";
import { useT, type Key } from "../i18n";
import { Badge, Button, Card, Empty, IconButton, inputClass, run, toast } from "../ui";

export const margeLabel: Record<string, Key> = {
  bose: "margeBose",
  touchhub: "margeTouchhub",
  foreign: "margeForeign",
  none: "margeNone",
};

export function Devices({ onMigrate }: { onMigrate: (host: string) => void }) {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live);
  const [host, setHost] = useState("");
  const [adding, setAdding] = useState(false);
  const [discovering, setDiscovering] = useState(false);

  const add = async (e: FormEvent) => {
    e.preventDefault();
    setAdding(true);
    const d = await run(() => post<Device>("/devices", { host: host.trim() }));
    setAdding(false);
    if (d) {
      putDevice(d);
      setHost("");
      toast(`${d.name} ${t("saved").toLowerCase()}`);
    }
  };

  const discover = async () => {
    setDiscovering(true);
    const found = await run(() => post<Found[]>("/devices/discover"));
    setDiscovering(false);
    if (found) toast(`${t("found")}: ${found.length}`);
  };

  const refresh = async (d: Device) => {
    const next = await run(() => post<Device>(`/devices/${d.device_id}/refresh`));
    if (next) putDevice(next);
  };

  const remove = async (d: Device) => {
    if (!confirm(`${d.name}: ${t("remove")}?`)) return;
    if (await run(() => del(`/devices/${d.device_id}`))) removeDevice(d.device_id);
  };

  return (
    <Card
      title={t("devices")}
      actions={
        <Button onClick={discover} busy={discovering}>
          <Search size={16} /> {discovering ? t("discovering") : t("discover")}
        </Button>
      }
    >
      {devices.length === 0 ? (
        <Empty>{t("noDevicesHint")}</Empty>
      ) : (
        <ul className="flex flex-col divide-y divide-line">
          {devices.map((d) => (
            <li key={d.device_id} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-3">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium">{d.name}</span>
                  <Badge tone={d.online ? "ok" : "danger"}>{d.online ? t("online") : t("offline")}</Badge>
                  {d.marge_state && (
                    <Badge tone={d.marge_state === "touchhub" ? "accent" : d.marge_state === "bose" ? "warn" : "muted"}>
                      {t("cloud")}: {t(margeLabel[d.marge_state] ?? "margeNone")}
                    </Badge>
                  )}
                </div>
                <p className="mt-0.5 text-xs text-muted">
                  {d.type} · {d.host} · {d.device_id} · {t("firmware")} {d.firmware?.split(" ")[0] || "?"}
                  {!d.firmware_ok && d.firmware ? " ⚠" : ""}
                </p>
              </div>
              <div className="flex items-center gap-1">
                {d.marge_state !== "touchhub" && (
                  <Button variant="primary" onClick={() => onMigrate(d.host)}>
                    {t("migrationStart")}
                  </Button>
                )}
                <IconButton label={t("refresh")} onClick={() => refresh(d)} className="bg-transparent!">
                  <RefreshCw size={16} />
                </IconButton>
                <IconButton label={t("remove")} onClick={() => remove(d)} className="bg-transparent!">
                  <Trash2 size={16} />
                </IconButton>
              </div>
            </li>
          ))}
        </ul>
      )}

      <form onSubmit={add} className="mt-4 flex gap-2 border-t border-line pt-4">
        <input
          className={inputClass}
          value={host}
          onChange={(e) => setHost(e.target.value)}
          placeholder={t("ipAddress")}
          aria-label={t("ipAddress")}
          inputMode="decimal"
        />
        <Button type="submit" busy={adding} disabled={!host.trim()}>
          {t("addDevice")}
        </Button>
      </form>
    </Card>
  );
}
