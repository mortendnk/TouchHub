import { useEffect, useState } from "react";
import { CheckCircle2, CircleAlert, XCircle } from "lucide-react";
import { get, post, type Axis, type Backup, type MigrationResult, type ScanResult } from "../api";
import { sortedDevices, useLive } from "../live";
import { useT, type Key } from "../i18n";
import { Badge, Button, Card, Dialog, Empty, Field, inputClass, run } from "../ui";

const stateLabel: Record<string, Key> = { bose: "stateBose", touchhub: "stateTouchhub", foreign: "stateForeign", none: "stateNone" };

export function Migration({ host, setHost }: { host: string; setHost: (h: string) => void }) {
  const { t } = useT();
  const devices = sortedDevices(useLive());
  const [scan, setScan] = useState<ScanResult | null>(null);
  const [result, setResult] = useState<MigrationResult | null>(null);
  const [axes, setAxes] = useState<Axis[] | null>(null);
  const [busy, setBusy] = useState<"" | "scan" | "start" | "verify" | "revert">("");
  const [confirming, setConfirming] = useState(false);
  const [reverting, setReverting] = useState(false);

  useEffect(() => {
    setScan(null);
    setResult(null);
    setAxes(null);
  }, [host]);

  const doScan = async () => {
    setBusy("scan");
    setResult(null);
    setAxes(null);
    setScan((await run(() => post<ScanResult>("/migration/scan", { host }))) ?? null);
    setBusy("");
  };

  const doStart = async () => {
    setConfirming(false);
    setBusy("start");
    const r = await run(() => post<MigrationResult>("/migration/start", { host }));
    setBusy("");
    if (r) {
      setResult(r);
      setAxes(r.axes ?? null);
      rescan();
    }
  };

  // Refresh the scan card quietly so it shows the new state.
  const rescan = async () => {
    const s = await run(() => post<ScanResult>("/migration/scan", { host }));
    if (s) setScan(s);
  };

  const doVerify = async () => {
    setBusy("verify");
    setAxes((await run(() => post<Axis[]>("/migration/verify", { host }))) ?? null);
    setBusy("");
  };

  return (
    <Card title={t("migration")}>
      <p className="mb-4 text-sm text-muted">{t("migrationIntro")}</p>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
        <div className="flex-1">
          <Field label={t("migrationTarget")}>
            <input className={inputClass} list="migration-hosts" value={host} onChange={(e) => setHost(e.target.value)} placeholder={t("ipAddress")} />
            <datalist id="migration-hosts">
              {devices.map((d) => (
                <option key={d.device_id} value={d.host}>
                  {d.name}
                </option>
              ))}
            </datalist>
          </Field>
        </div>
        <Button onClick={doScan} busy={busy === "scan"} disabled={!host || busy !== ""}>
          {t("migrationScan")}
        </Button>
      </div>

      {scan && (
        <div className="mt-4 rounded-tile border border-line bg-bg p-4 text-sm">
          <p className="font-semibold">
            {scan.report.name} <span className="font-normal text-muted">· {scan.report.type}</span>
          </p>
          <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
            <dt className="text-muted">{t("migrationState")}</dt>
            <dd>
              <Badge tone={scan.state === "touchhub" ? "ok" : scan.state === "bose" ? "warn" : "muted"}>{t(stateLabel[scan.state] ?? "stateNone")}</Badge>
            </dd>
            <dt className="text-muted">{t("firmware")}</dt>
            <dd>
              {scan.report.firmware.split(" ")[0]} {!scan.firmware_ok && <Badge tone="danger">⚠</Badge>}
            </dd>
            <dt className="text-muted">Marge</dt>
            <dd className="break-all">{scan.urls.marge || "–"}</dd>
            <dt className="text-muted">{t("migrationMethods")}</dt>
            <dd>{(scan.methods ?? []).join(", ") || "–"}</dd>
          </dl>
          {(scan.notes ?? []).map((n) => (
            <p key={n} className="mt-2 text-xs text-muted">
              {n}
            </p>
          ))}
          {scan.recommended === "usb" && <p className="mt-3 rounded-tile bg-warn/10 p-3 text-warn">{t("migrationUSB")}</p>}
          <div className="mt-4 flex flex-wrap gap-2">
            {scan.state !== "touchhub" && scan.firmware_ok && scan.recommended !== "usb" && (
              <Button variant="primary" onClick={() => setConfirming(true)} busy={busy === "start"} disabled={busy !== ""}>
                {t("migrationStart")}
              </Button>
            )}
            {scan.state === "touchhub" && (
              <Button onClick={doVerify} busy={busy === "verify"} disabled={busy !== ""}>
                {t("migrationVerify")}
              </Button>
            )}
            <Button variant="ghost" onClick={() => setReverting(true)} disabled={busy !== ""}>
              {t("migrationRevert")}
            </Button>
          </div>
        </div>
      )}

      {busy === "start" && <p className="mt-4 animate-pulse text-sm text-muted">{t("migrationRunning")}</p>}

      {(result || axes) && (
        <div className="mt-4 rounded-tile border border-line bg-bg p-4 text-sm">
          {result && (
            <p className="mb-2 font-semibold">
              {t("migrationResult")}:{" "}
              <Badge tone={result.status === "succeeded" ? "ok" : "danger"}>{result.status}</Badge>{" "}
              <span className="font-normal text-muted">
                {t("migrationMethod")} {result.method || "–"}
              </span>
            </p>
          )}
          <ul className="flex flex-col gap-1">
            {(axes ?? []).map((a) => (
              <li key={a.name} className="flex items-start gap-2">
                {a.ok ? <CheckCircle2 size={18} className="mt-px shrink-0 text-ok" /> : <XCircle size={18} className="mt-px shrink-0 text-danger" />}
                <span className="w-20 shrink-0 font-medium">{a.name}</span>
                <span className="min-w-0 break-words text-muted">{a.detail}</span>
              </li>
            ))}
          </ul>
          {result?.error && (
            <p className="mt-2 flex gap-2 text-danger">
              <CircleAlert size={18} className="shrink-0" /> {result.error}
            </p>
          )}
          {(result?.next ?? []).map((n) => (
            <p key={n} className="mt-1 text-muted">
              → {n}
            </p>
          ))}
          {result?.log && (
            <details className="mt-3">
              <summary className="cursor-pointer text-muted">{t("migrationLog")}</summary>
              <pre className="mt-2 max-h-64 overflow-auto rounded-tile bg-surface2 p-3 text-xs whitespace-pre-wrap">{result.log}</pre>
            </details>
          )}
        </div>
      )}

      <Dialog open={confirming} title={t("migrationStart")} onClose={() => setConfirming(false)}>
        <p className="text-sm">{t("migrationConfirm")}</p>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirming(false)}>
            {t("cancel")}
          </Button>
          <Button variant="primary" onClick={doStart}>
            {t("migrationStart")}
          </Button>
        </div>
      </Dialog>

      <RevertDialog
        open={reverting}
        host={host}
        deviceId={scan?.report.device_id}
        onClose={() => setReverting(false)}
        onDone={(r) => {
          setResult(r);
          setAxes(r.axes ?? null);
          rescan();
        }}
        setBusy={(b) => setBusy(b ? "revert" : "")}
      />
    </Card>
  );
}

function RevertDialog({
  open,
  host,
  deviceId,
  onClose,
  onDone,
  setBusy,
}: {
  open: boolean;
  host: string;
  deviceId?: string;
  onClose: () => void;
  onDone: (r: MigrationResult) => void;
  setBusy: (b: boolean) => void;
}) {
  const { t } = useT();
  const [target, setTarget] = useState<"backup" | "bose">("backup");
  const [restore, setRestore] = useState(true);

  const submit = async () => {
    onClose();
    setBusy(true);
    const r = await run(() => post<MigrationResult>("/migration/revert", { host, revert: { target, restore_presets: target === "backup" && restore } }));
    setBusy(false);
    if (r) onDone(r);
  };

  return (
    <Dialog open={open} title={t("migrationRevert")} onClose={onClose}>
      <fieldset className="flex flex-col gap-2 text-sm">
        <legend className="mb-2 font-medium">{t("migrationRevertTo")}</legend>
        {(["backup", "bose"] as const).map((v) => (
          <label key={v} className="flex min-h-11 items-center gap-3 rounded-tile bg-bg px-3">
            <input type="radio" name="target" checked={target === v} onChange={() => setTarget(v)} className="h-5 w-5 accent-[var(--accent)]" />
            {v === "backup" ? t("migrationRevertBackup") : t("migrationRevertBose")}
          </label>
        ))}
        {target === "backup" && (
          <label className="mt-1 flex items-center gap-3">
            <input type="checkbox" checked={restore} onChange={(e) => setRestore(e.target.checked)} className="h-5 w-5 accent-[var(--accent)]" />
            {t("migrationRestorePresets")}
          </label>
        )}
      </fieldset>
      {deviceId && <Backups deviceId={deviceId} />}
      <div className="mt-5 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t("cancel")}
        </Button>
        <Button variant="danger" onClick={submit}>
          {t("migrationRevert")}
        </Button>
      </div>
    </Dialog>
  );
}

export function Backups({ deviceId }: { deviceId?: string }) {
  const { t, lang } = useT();
  const live = useLive();
  const [list, setList] = useState<Backup[]>([]);

  useEffect(() => {
    run(() => get<Backup[]>(`/backups${deviceId ? `?device_id=${deviceId}` : ""}`)).then((l) => setList(l ?? []));
  }, [deviceId, live.migrationsRev]);

  if (list.length === 0) return deviceId ? null : <Empty>{t("noBackups")}</Empty>;

  return (
    <ul className="mt-4 flex flex-col gap-1 text-sm">
      {list.slice(0, deviceId ? 5 : 50).map((b) => (
        <li key={b.id} className="flex flex-wrap gap-x-3 rounded-tile bg-bg px-3 py-2">
          <span className="num font-medium">#{b.id}</span>
          <span>{live.devices[b.device_id]?.name ?? b.device_id}</span>
          <span className="text-muted">{b.reason}</span>
          <span className="ml-auto text-muted">{new Date(b.created_at).toLocaleString(lang)}</span>
        </li>
      ))}
    </ul>
  );
}
