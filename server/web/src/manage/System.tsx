import { useEffect, useState, type FormEvent } from "react";
import { Copy, KeyRound, Trash2 } from "lucide-react";
import { del, get, post, type APIKey, type Health, type LogEntry, type Station } from "../api";
import { useT } from "../i18n";
import { isIOS, standalone, useInstall } from "../install";
import { Badge, Button, Card, Empty, Field, IconButton, inputClass, run, toast } from "../ui";

export function SystemInfo() {
  const { t } = useT();
  const [h, setH] = useState<Health | null>(null);
  const [addr, setAddr] = useState<AddressCheck | null>(null);

  useEffect(() => {
    run(() => get<Health>("/system/health")).then((x) => setH(x ?? null));
    // DNS check of the speakers' address; quietly left out if it fails.
    get<AddressCheck>("/system/address").then(setAddr, () => setAddr(null));
  }, []);

  if (!h) return null;

  const up = h.uptime_seconds;
  const uptime = up > 86400 ? `${Math.floor(up / 86400)} d` : up > 3600 ? `${Math.floor(up / 3600)} h` : `${Math.floor(up / 60)} min`;

  return (
    <Card title={t("system")}>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
        <dt className="text-muted">{t("version")}</dt>
        <dd className="break-all">{h.version}</dd>
        <dt className="text-muted">{t("publicUrl")}</dt>
        <dd className="break-all">{h.public_url}</dd>
        {addr && (
          <dd className="col-span-2 text-xs">
            <AddressHint a={addr} />
          </dd>
        )}
        <dt className="text-muted">{t("uptime")}</dt>
        <dd>{uptime}</dd>
        <dt className="text-muted">{t("devices")}</dt>
        <dd>
          {h.devices_online}/{h.devices} {t("online").toLowerCase()}
        </dd>
      </dl>
      <InstallHint />
      <a className="mt-3 inline-block text-sm text-accent underline" href="/api/v1/openapi.yaml" target="_blank" rel="noreferrer">
        {t("openApi")}
      </a>
    </Card>
  );
}

interface AddressCheck {
  public_url: string;
  host: string;
  is_name: boolean;
  resolves: boolean;
  local: boolean;
  suggestion?: string;
  suggestion_url?: string;
}

// Speakers keep the address they got at migration: a DNS name follows this
// server, an IP address has to be reserved in the router.
function AddressHint({ a }: { a: AddressCheck }) {
  const { t } = useT();
  if (a.is_name) {
    return a.local ? (
      <p className="rounded-tile bg-accent-soft p-2">{t("addrNameOk")}</p>
    ) : (
      <p className="rounded-tile bg-warn/15 p-2">{a.resolves ? t("addrNameElsewhere") : t("addrNameUnknown")}</p>
    );
  }
  return (
    <div className="rounded-tile bg-surface2 p-2 text-muted">
      <p>{t("addrIp")}</p>
      {a.suggestion_url && (
        <p className="mt-1">
          {t("addrSuggest")} <code className="text-text">{a.suggestion_url}</code>. {t("addrSuggestHow")}
        </p>
      )}
    </div>
  );
}

async function copy(text: string, done: string) {
  try {
    await navigator.clipboard.writeText(text);
    toast(done);
  } catch {
    /* clipboard needs https or localhost; the key stays visible */
  }
}

export function APIKeys() {
  const { t, lang } = useT();
  const [keys, setKeys] = useState<APIKey[]>([]);
  const [name, setName] = useState("");
  const [shown, setShown] = useState<{ title: string; key: string } | null>(null);

  const load = () => run(() => get<APIKey[]>("/apikeys")).then((k) => k && setKeys(k));

  useEffect(() => {
    load();
  }, []);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    const k = await run(() => post<APIKey & { key: string }>("/apikeys", { name }));
    if (k) {
      setShown({ title: k.name, key: k.key });
      setName("");
      load();
    }
  };

  const revoke = async (k: APIKey) => {
    if (!confirm(`${k.name}: ${t("revoke")}?`)) return;
    await run(() => del(`/apikeys/${k.id}`));
    load();
  };

  const rotate = async () => {
    if (!confirm(t("adminKeyRotateConfirm"))) return;
    const r = await run(() => post<{ key: string }>("/system/apikey/rotate"));
    if (r) setShown({ title: "Admin", key: r.key });
  };

  return (
    <Card title={t("apiKeys")}>
      <p className="mb-3 text-sm text-muted">{t("apiKeysIntro")}</p>

      {shown && (
        <div className="mb-4 rounded-tile border border-accent bg-accent-soft p-3 text-sm">
          <p className="font-medium">
            {t("apiKeyCreated")} <span className="text-muted">({shown.title})</span>
          </p>
          <div className="mt-2 flex items-center gap-2">
            <code className="min-w-0 flex-1 rounded bg-surface px-2 py-1.5 text-xs break-all">{shown.key}</code>
            <IconButton label={t("copy")} onClick={() => copy(shown.key, t("copied"))}>
              <Copy size={16} />
            </IconButton>
          </div>
        </div>
      )}

      {keys.length > 0 && (
        <ul className="mb-4 flex flex-col divide-y divide-line text-sm">
          {keys.map((k) => (
            <li key={k.id} className="flex items-center gap-3 py-2">
              <KeyRound size={16} className="shrink-0 text-muted" />
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{k.name}</p>
                <p className="text-xs text-muted">
                  {k.prefix}… · {t("lastUsed")}: {k.last_used ? new Date(k.last_used).toLocaleString(lang) : t("never")}
                </p>
              </div>
              <IconButton label={t("revoke")} onClick={() => revoke(k)} className="bg-transparent!">
                <Trash2 size={16} />
              </IconButton>
            </li>
          ))}
        </ul>
      )}

      <form onSubmit={create} className="flex gap-2">
        <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} placeholder={t("apiKeyName")} aria-label={t("apiKeyName")} />
        <Button type="submit" disabled={!name.trim()}>
          {t("create")}
        </Button>
      </form>
      <Button variant="ghost" className="mt-3" onClick={rotate}>
        {t("adminKeyRotate")}
      </Button>
    </Card>
  );
}

export function Password() {
  const { t } = useT();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (await run(() => post("/auth/password", { current, new: next }))) {
      setCurrent("");
      setNext("");
      toast(t("passwordChanged"));
    }
  };

  return (
    <Card title={t("passwordChange")}>
      <form onSubmit={submit} className="flex flex-col gap-3">
        <Field label={t("passwordCurrent")}>
          <input type="password" autoComplete="current-password" className={inputClass} value={current} onChange={(e) => setCurrent(e.target.value)} />
        </Field>
        <Field label={t("passwordNew")} hint={t("passwordMin")}>
          <input type="password" autoComplete="new-password" minLength={8} className={inputClass} value={next} onChange={(e) => setNext(e.target.value)} />
        </Field>
        <div>
          <Button type="submit" disabled={!current || next.length < 8}>
            {t("save")}
          </Button>
        </div>
      </form>
    </Card>
  );
}

export function CustomStream() {
  const { t } = useT();
  const [url, setUrl] = useState("");
  const [name, setName] = useState("");
  const [image, setImage] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const st = await run(() => post<Station>("/stations", { stream_url: url, name, image_url: image, favorite: true }));
    if (st) {
      toast(`${st.name}: ${t("saved")}`);
      setUrl("");
      setName("");
      setImage("");
    }
  };

  return (
    <Card title={t("stream")}>
      <p className="mb-3 text-sm text-muted">{t("streamIntro")}</p>
      <form onSubmit={submit} className="flex flex-col gap-3">
        <Field label={t("streamUrl")}>
          <input type="url" required className={inputClass} value={url} onChange={(e) => setUrl(e.target.value)} placeholder="http://…" />
        </Field>
        <Field label={t("streamName")}>
          <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t("streamImage")}>
          <input type="url" className={inputClass} value={image} onChange={(e) => setImage(e.target.value)} />
        </Field>
        <div>
          <Button type="submit" variant="primary" disabled={!url}>
            {t("save")}
          </Button>
        </div>
      </form>
    </Card>
  );
}

export function Logs() {
  const { t } = useT();
  const [logs, setLogs] = useState<LogEntry[]>([]);

  const load = () => run(() => get<LogEntry[]>("/system/logs?limit=200")).then((l) => l && setLogs(l));

  useEffect(() => {
    load();
  }, []);

  const tone = (l: string) => (l === "ERROR" ? "danger" : l === "WARN" ? "warn" : "muted");

  return (
    <Card title={t("logs")} actions={<Button onClick={load}>{t("refresh")}</Button>}>
      {logs.length === 0 ? (
        <Empty>–</Empty>
      ) : (
        <ul className="max-h-96 overflow-y-auto font-mono text-xs">
          {logs.map((l, i) => (
            <li key={i} className="flex gap-2 border-b border-line/60 py-1">
              <span className="shrink-0 text-muted">{new Date(l.time).toLocaleTimeString()}</span>
              <Badge tone={tone(l.level)}>{l.level}</Badge>
              <span className="min-w-0 break-words">
                {l.message}{" "}
                <span className="text-muted">
                  {Object.entries(l.attrs ?? {})
                    .map(([k, v]) => `${k}=${v}`)
                    .join(" ")}
                </span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

function InstallHint() {
  const { t } = useT();
  const install = useInstall();

  if (standalone()) return null;

  let text = t("installHintBrowser");
  if (!isSecureContext) text = t("installHintHttps");
  else if (isIOS()) text = t("installHintIOS");

  return (
    <div className="mt-4 rounded-tile bg-surface2 p-3 text-sm">
      <p className="font-medium">{t("install")}</p>
      {install.canPrompt ? (
        <Button variant="primary" className="mt-2" onClick={install.prompt}>
          {t("install")}
        </Button>
      ) : (
        <p className="mt-1 text-muted">{text}</p>
      )}
    </div>
  );
}
