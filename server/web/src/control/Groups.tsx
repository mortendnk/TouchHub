import { useEffect, useState, type FormEvent } from "react";
import { Link2, Plus, Radio as Broadcast, Trash2, Unlink } from "lucide-react";
import { del, get, post, type Device, type Group } from "../api";
import { sortedDevices, useLive } from "../live";
import { useT } from "../i18n";
import { useIsAdmin } from "../session";
import { Badge, Button, Card, Dialog, Empty, Field, IconButton, Slider, inputClass, run, toast } from "../ui";
import { control } from "./NowPlaying";

export function Groups({ device }: { device?: Device }) {
  const { t } = useT();
  const admin = useIsAdmin();
  const live = useLive();
  const devices = sortedDevices(live);
  const [groups, setGroups] = useState<Group[]>([]);
  const [editing, setEditing] = useState(false);

  const load = () => run(() => get<Group[]>("/groups")).then((g) => g && setGroups(g));

  useEffect(() => {
    load();
    // Zone changes arrive as device.state events; refresh the formed flags.
  }, [live.groupsRev, Object.values(live.devices).map((d) => `${d.zone?.role ?? ""}${d.zone?.members?.length ?? 0}`).join()]);

  const name = (id: string) => live.devices[id]?.name ?? id;

  const act = async (g: Group, what: "apply" | "dissolve") => {
    const next = await run(() => post<Group>(`/groups/${g.id}/${what}`));
    if (next) load();
  };

  const remove = async (g: Group) => {
    await run(() => del(`/groups/${g.id}`));
    load();
  };

  return (
    <Card
      title={t("groups")}
      actions={
        devices.length >= 2 && (
          <>
            {device && (
              <IconButton
                label={`${t("partyAll")}: ${device.name}`}
                disabled={!device.online}
                onClick={async () => {
                  if (await control(device, "/party")) toast(t("partyDone"));
                }}
              >
                <Broadcast size={18} />
              </IconButton>
            )}
            {admin && (
              <IconButton label={t("groupNew")} onClick={() => setEditing(true)}>
                <Plus size={18} />
              </IconButton>
            )}
          </>
        )
      }
    >
      {devices.length < 2 ? (
        <Empty>{t("needTwoDevices")}</Empty>
      ) : groups.length === 0 ? (
        <Empty>{t("noGroups")}</Empty>
      ) : (
        <ul className="flex flex-col gap-3">
          {groups.map((g) => (
            <li key={g.id} className="rounded-tile border border-line bg-bg p-3">
              <div className="flex items-center gap-2">
                <p className="min-w-0 flex-1 truncate font-medium">{g.name}</p>
                <Badge tone={g.formed ? "ok" : "muted"}>{g.formed ? t("groupFormed") : t("groupNotFormed")}</Badge>
              </div>
              <p className="mt-1 text-sm text-muted">
                <span className="font-medium text-text">{name(g.master_id)}</span> + {g.members.map(name).join(", ")}
              </p>
              {g.formed && (
                <div className="mt-2 flex items-center gap-3">
                  <span className="label">{t("groupVolume")}</span>
                  <div className="flex-1">
                    <Slider
                      label={t("groupVolume")}
                      value={live.devices[g.master_id]?.volume?.level ?? 0}
                      onCommit={(level) => run(() => post(`/groups/${g.id}/volume`, { level }))}
                    />
                  </div>
                </div>
              )}
              {g.formed && <MemberVolumes ids={[g.master_id, ...g.members]} />}
              <div className="mt-2 flex flex-wrap gap-2">
                {g.formed ? (
                  <Button onClick={() => act(g, "dissolve")}>
                    <Unlink size={16} /> {t("groupDissolve")}
                  </Button>
                ) : (
                  <Button variant="primary" onClick={() => act(g, "apply")}>
                    <Link2 size={16} /> {t("groupApply")}
                  </Button>
                )}
                {admin && (
                  <Button variant="ghost" onClick={() => remove(g)} aria-label={t("groupDelete")}>
                    <Trash2 size={16} />
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
      <AdhocZones groupMasters={groups.filter((g) => g.formed).map((g) => g.master_id)} />
      <GroupDialog open={editing} onClose={() => setEditing(false)} onSaved={load} />
    </Card>
  );
}

function GroupDialog({ open, onClose, onSaved }: { open: boolean; onClose: () => void; onSaved: () => void }) {
  const { t } = useT();
  const devices = sortedDevices(useLive());
  const [name, setName] = useState("");
  const [master, setMaster] = useState("");
  const [members, setMembers] = useState<string[]>([]);
  const [persistent, setPersistent] = useState(true);

  useEffect(() => {
    if (open) {
      setName("");
      setMaster(devices[0]?.device_id ?? "");
      setMembers([]);
      setPersistent(true);
    }
  }, [open]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const g = await run(() => post<Group>("/groups", { name, master_id: master, members, persistent }));
    if (g) {
      onSaved();
      onClose();
    }
  };

  return (
    <Dialog open={open} title={t("groupNew")} onClose={onClose}>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field label={t("groupName")}>
          <input className={inputClass} value={name} onChange={(e) => setName(e.target.value)} required />
        </Field>
        <Field label={t("groupMaster")}>
          <select className={inputClass} value={master} onChange={(e) => setMaster(e.target.value)}>
            {devices.map((d) => (
              <option key={d.device_id} value={d.device_id}>
                {d.name}
              </option>
            ))}
          </select>
        </Field>
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1.5 text-sm font-medium">{t("groupMembers")}</legend>
          {devices
            .filter((d) => d.device_id !== master)
            .map((d) => (
              <label key={d.device_id} className="flex min-h-11 items-center gap-3 rounded-tile bg-bg px-3">
                <input
                  type="checkbox"
                  className="h-5 w-5 accent-[var(--accent)]"
                  checked={members.includes(d.device_id)}
                  onChange={(e) => setMembers((m) => (e.target.checked ? [...m, d.device_id] : m.filter((x) => x !== d.device_id)))}
                />
                <span>{d.name}</span>
              </label>
            ))}
        </fieldset>
        <label className="flex items-center gap-3 text-sm">
          <input type="checkbox" className="h-5 w-5 accent-[var(--accent)]" checked={persistent} onChange={(e) => setPersistent(e.target.checked)} />
          {t("groupPersistent")}
        </label>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="submit" variant="primary" disabled={!name || members.length === 0}>
            {t("create")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

// One slider per speaker of a zone (the Bose app had this too).
function MemberVolumes({ ids }: { ids: string[] }) {
  const { t } = useT();
  const live = useLive();

  return (
    <details className="mt-2">
      <summary className="cursor-pointer text-sm text-muted">{t("memberVolumes")}</summary>
      <div className="mt-1 flex flex-col gap-1">
        {ids.map((id) => {
          const d = live.devices[id];
          if (!d) return null;
          return (
            <div key={id} className="flex items-center gap-3">
              <span className="w-28 truncate text-sm">{d.name}</span>
              <div className="flex-1">
                <Slider label={`${t("volume")} ${d.name}`} value={d.volume?.level ?? 0} onCommit={(level) => control(d, "/volume", { level })} disabled={!d.volume} />
              </div>
              <span className="num w-7 text-right text-sm">{d.volume?.level ?? "–"}</span>
            </div>
          );
        })}
      </div>
    </details>
  );
}

// Zones that are not a stored group, e.g. after "play everywhere".
function AdhocZones({ groupMasters }: { groupMasters: string[] }) {
  const { t } = useT();
  const live = useLive();
  const masters = Object.values(live.devices).filter((d) => d.zone?.role === "master" && !groupMasters.includes(d.device_id));

  if (masters.length === 0) return null;

  return (
    <div className="mt-3 flex flex-col gap-3">
      {masters.map((m) => {
        const ids = [m.device_id, ...(m.zone?.members ?? []).map((x) => x.device_id).filter((id) => id !== m.device_id)];
        return (
          <div key={m.device_id} className="rounded-tile border border-accent bg-accent-soft p-3">
            <div className="flex items-center gap-2">
              <p className="min-w-0 flex-1 truncate text-sm font-medium">
                {t("activeZone")}: {ids.map((id) => live.devices[id]?.name ?? id).join(" + ")}
              </p>
            </div>
            <MemberVolumes ids={ids} />
          </div>
        );
      })}
    </div>
  );
}
