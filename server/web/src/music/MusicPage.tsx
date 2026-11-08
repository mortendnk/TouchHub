import { useEffect, useRef, useState } from "react";
import { ChevronRight, Folder, FolderPlus, Music, Play, RefreshCw, SkipBack, SkipForward, Square, Trash2, Upload } from "lucide-react";
import { del, get, post, type Device } from "../api";
import { putDevice, sortedDevices, useLive } from "../live";
import { useT } from "../i18n";
import { Button, Card, Dialog, Empty, Field, IconButton, inputClass, run, toast } from "../ui";

interface Source {
  id: string;
  name: string;
  kind: "local" | "dlna";
  writable: boolean;
}

interface Item {
  id: string;
  title: string;
  container: boolean;
  artist?: string;
  album?: string;
}

interface Queue {
  active: boolean;
  position: number;
  tracks: { id: string; title: string; artist?: string }[];
}

export function MusicPage() {
  const { t } = useT();
  const live = useLive();
  const devices = sortedDevices(live).filter((d) => d.online);
  const [deviceId, setDeviceId] = useState("");
  const device = live.devices[deviceId] ?? devices[0];

  // The TouchHub folder is always there; DLNA servers follow after the search.
  const [sources, setSources] = useState<Source[]>([{ id: "local", name: "TouchHub", kind: "local", writable: true }]);
  const [source, setSource] = useState("local");
  const [path, setPath] = useState<{ id: string; title: string }[]>([]);
  const [items, setItems] = useState<Item[] | null>(null);
  const [queue, setQueue] = useState<Queue | null>(null);
  const [folderDialog, setFolderDialog] = useState(false);
  const [busy, setBusy] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  const current = path.length ? path[path.length - 1].id : "";
  const src = sources.find((s) => s.id === source);

  const loadSources = (refresh = false) =>
    run(() => get<Source[]>(`/library/sources${refresh ? "?refresh=1" : ""}`)).then((s) => s && setSources(s));

  const load = () => {
    setItems(null);
    run(() => get<Item[]>(`/library/browse?source=${encodeURIComponent(source)}&id=${encodeURIComponent(current)}`)).then((x) => setItems(x ?? []));
  };

  const loadQueue = () => {
    if (device) run(() => get<Queue>(`/devices/${device.device_id}/queue`)).then((q) => setQueue(q ?? null));
  };

  useEffect(() => {
    loadSources();
  }, []);

  useEffect(load, [source, current]);

  useEffect(loadQueue, [device?.device_id, device?.now_playing?.location, device?.now_playing?.item_name]);

  const play = async (item?: Item) => {
    if (!device) return;
    const next = await run(() => post<Device>(`/devices/${device.device_id}/library/play`, { source, container: current, item: item?.id }));
    if (next) {
      putDevice(next);
      loadQueue();
    }
  };

  const queueAction = async (action: "next" | "prev" | "stop") => {
    if (!device) return;
    const next = await run(() => post<Device>(`/devices/${device.device_id}/queue`, { action }));
    if (next) putDevice(next);
    loadQueue();
  };

  const upload = async (files: FileList | null) => {
    if (!files?.length) return;
    const form = new FormData();
    Array.from(files).forEach((f) => form.append("file", f));
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/library/upload?dir=${encodeURIComponent(current)}`, { method: "POST", body: form, credentials: "same-origin" });
      if (!res.ok) {
        const e = await res.json().catch(() => ({ error: res.statusText }));
        toast(e.error ?? res.statusText, "error");
      } else {
        toast(`${files.length} ${t("uploaded")}`);
      }
    } finally {
      setBusy(false);
      if (fileInput.current) fileInput.current.value = "";
      load();
    }
  };

  const remove = async (it: Item) => {
    if (!confirm(`${t("delete")}: ${it.title}?`)) return;
    if (await run(() => del(`/library/item?id=${encodeURIComponent(it.id)}`))) load();
  };

  const tracks = (items ?? []).filter((i) => !i.container);

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_22rem]">
      <Card
        title={t("music")}
        actions={
          <IconButton label={t("searchNetwork")} onClick={() => loadSources(true)}>
            <RefreshCw size={18} />
          </IconButton>
        }
      >
        <div className="mb-3 flex flex-wrap gap-2">
          {sources.map((s) => (
            <button
              key={s.id}
              onClick={() => {
                setSource(s.id);
                setPath([]);
              }}
              className={`min-h-9 rounded-full px-3.5 text-sm font-medium ${s.id === source ? "bg-accent text-on-accent" : "bg-surface2"}`}
            >
              {s.kind === "local" ? t("musicFolder") : s.name}
            </button>
          ))}
        </div>

        <nav aria-label={t("folder")} className="mb-3 flex flex-wrap items-center gap-1 text-sm">
          <button className="rounded px-1 hover:underline" onClick={() => setPath([])}>
            {src?.kind === "local" ? t("musicFolder") : src?.name ?? ""}
          </button>
          {path.map((p, i) => (
            <span key={p.id} className="flex items-center gap-1">
              <ChevronRight size={14} className="text-muted" />
              <button className="rounded px-1 hover:underline" onClick={() => setPath(path.slice(0, i + 1))}>
                {p.title}
              </button>
            </span>
          ))}
        </nav>

        <div className="mb-3 flex flex-wrap gap-2">
          <Button variant="primary" onClick={() => play()} disabled={!device || tracks.length === 0}>
            <Play size={18} /> {t("playFolder")}
          </Button>
          {src?.writable && (
            <>
              <Button onClick={() => fileInput.current?.click()} busy={busy}>
                <Upload size={18} /> {t("upload")}
              </Button>
              <Button variant="ghost" onClick={() => setFolderDialog(true)}>
                <FolderPlus size={18} /> {t("newFolder")}
              </Button>
              <input ref={fileInput} type="file" multiple accept="audio/*,.flac,.m4a" className="hidden" onChange={(e) => upload(e.target.files)} />
            </>
          )}
        </div>

        {items === null ? (
          <Empty>{t("connecting")}</Empty>
        ) : items.length === 0 ? (
          <Empty>{src?.writable ? t("libraryEmptyLocal") : t("libraryEmpty")}</Empty>
        ) : (
          <ul className="flex flex-col">
            {items.map((it) => (
              <li key={it.id} className="flex items-center gap-2 border-b border-line last:border-0">
                <button
                  className="flex min-h-12 min-w-0 flex-1 items-center gap-3 px-1 text-left hover:bg-surface2 disabled:opacity-50"
                  disabled={!it.container && !device}
                  onClick={() => (it.container ? setPath([...path, { id: it.id, title: it.title }]) : play(it))}
                >
                  {it.container ? <Folder size={18} className="shrink-0 text-muted" /> : <Music size={18} className="shrink-0 text-muted" />}
                  <span className="min-w-0">
                    <span className="block truncate text-sm font-medium">{it.title}</span>
                    {(it.artist || it.album) && <span className="block truncate text-xs text-muted">{[it.artist, it.album].filter(Boolean).join(" · ")}</span>}
                  </span>
                </button>
                {src?.writable && (
                  <IconButton label={`${t("delete")}: ${it.title}`} onClick={() => remove(it)} className="bg-transparent!">
                    <Trash2 size={16} />
                  </IconButton>
                )}
              </li>
            ))}
          </ul>
        )}
        {src?.kind === "local" && <p className="mt-3 text-xs text-muted">{t("libraryHint")}</p>}
      </Card>

      <div className="flex flex-col gap-4">
        <Card title={t("playOn")}>
          {devices.length === 0 ? (
            <Empty>{t("noDevices")}</Empty>
          ) : (
            <select className={inputClass} value={device?.device_id ?? ""} onChange={(e) => setDeviceId(e.target.value)} aria-label={t("playOn")}>
              {devices.map((d) => (
                <option key={d.device_id} value={d.device_id}>
                  {d.name}
                </option>
              ))}
            </select>
          )}
        </Card>

        <Card title={t("queue")}>
          {!queue?.active ? (
            <Empty>{t("queueEmpty")}</Empty>
          ) : (
            <>
              <div className="mb-3 flex gap-2">
                <IconButton label={t("prev")} onClick={() => queueAction("prev")}>
                  <SkipBack size={18} />
                </IconButton>
                <IconButton label={t("next")} onClick={() => queueAction("next")}>
                  <SkipForward size={18} />
                </IconButton>
                <IconButton label={t("queueStop")} onClick={() => queueAction("stop")}>
                  <Square size={18} />
                </IconButton>
              </div>
              <ol className="flex max-h-96 flex-col gap-1 overflow-y-auto text-sm">
                {queue.tracks.map((tr, i) => (
                  <li key={tr.id} className={`truncate rounded px-2 py-1 ${i === queue.position ? "bg-accent-soft font-semibold" : i < queue.position ? "text-muted" : ""}`}>
                    {i + 1}. {tr.artist ? `${tr.artist} - ` : ""}
                    {tr.title}
                  </li>
                ))}
              </ol>
            </>
          )}
        </Card>
      </div>

      <FolderDialog
        open={folderDialog}
        onClose={() => setFolderDialog(false)}
        onCreate={async (name) => {
          if (await run(() => post("/library/folder", { dir: current, name }))) load();
          setFolderDialog(false);
        }}
      />
    </div>
  );
}

function FolderDialog({ open, onClose, onCreate }: { open: boolean; onClose: () => void; onCreate: (name: string) => void }) {
  const { t } = useT();
  const [name, setName] = useState("");

  return (
    <Dialog open={open} title={t("newFolder")} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onCreate(name.trim());
          setName("");
        }}
        className="flex flex-col gap-4"
      >
        <Field label={t("name")}>
          <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} autoFocus maxLength={100} />
        </Field>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="submit" variant="primary" disabled={!name.trim()}>
            {t("save")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
