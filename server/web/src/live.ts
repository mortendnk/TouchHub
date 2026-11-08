// Live state: devices and stream titles kept current by /api/v1/events.
import { useSyncExternalStore } from "react";
import type { Device } from "./api";

interface Snapshot {
  devices: Record<string, Device>;
  connected: boolean;
  // Bumped on groups.changed / stations.changed so views can refetch.
  groupsRev: number;
  stationsRev: number;
  migrationsRev: number;
}

let snap: Snapshot = {
  devices: {},
  connected: false,
  groupsRev: 0,
  stationsRev: 0,
  migrationsRev: 0,
};
const listeners = new Set<() => void>();

function set(next: Partial<Snapshot>) {
  snap = { ...snap, ...next };
  listeners.forEach((l) => l());
}

export function putDevice(d: Device) {
  set({ devices: { ...snap.devices, [d.device_id]: d } });
}

export function removeDevice(id: string) {
  const next = { ...snap.devices };
  delete next[id];
  set({ devices: next });
}

let ws: WebSocket | null = null;
let retry = 0;
let stopped = true;

export function connect() {
  stopped = false;
  open();
}

export function disconnect() {
  stopped = true;
  ws?.close();
  ws = null;
}

function open() {
  if (stopped || ws) return;
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const sock = new WebSocket(`${proto}//${location.host}/api/v1/events`);
  ws = sock;

  sock.onopen = () => {
    retry = 0;
    set({ connected: true });
  };
  sock.onmessage = (m) => {
    try {
      const e = JSON.parse(m.data as string) as {
        type: string;
        device_id?: string;
        data?: unknown;
      };
      switch (e.type) {
        case "device.state":
          putDevice(e.data as Device);
          break;
        case "groups.changed":
          set({ groupsRev: snap.groupsRev + 1 });
          break;
        case "stations.changed":
          set({ stationsRev: snap.stationsRev + 1 });
          break;
        case "migration.finished":
          set({ migrationsRev: snap.migrationsRev + 1 });
          break;
      }
    } catch {
      /* ignore malformed */
    }
  };
  sock.onclose = () => {
    ws = null;
    set({ connected: false });
    if (stopped) return;
    retry = Math.min(retry + 1, 6);
    setTimeout(open, 500 * 2 ** retry);
  };
}

export function useLive(): Snapshot {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => snap,
  );
}

export function sortedDevices(s: Snapshot): Device[] {
  return Object.values(s.devices).sort((a, b) => a.name.localeCompare(b.name) || a.device_id.localeCompare(b.device_id));
}

// The speaker the user works with, shared by all pages and the player bar.
function storedSelection(): string {
  try {
    return localStorage.getItem("th.speaker") ?? "";
  } catch {
    return "";
  }
}

let selected = storedSelection();
const selListeners = new Set<() => void>();

export function selectDevice(id: string) {
  selected = id;
  try {
    localStorage.setItem("th.speaker", id);
  } catch {
    /* storage blocked */
  }
  selListeners.forEach((l) => l());
}

/**
 * The speakers that play what speaker id plays: the leading one of its
 * multiroom zone first, then the members.
 */
export function playSet(s: Snapshot, id: string): string[] {
  for (const d of Object.values(s.devices)) {
    if (d.zone?.role !== "master") continue;
    const members = (d.zone.members ?? []).map((m) => m.device_id).filter((m) => m !== d.device_id);
    // A silent leader only sends an input (TV, AUX) and is not listed.
    if (d.device_id === id || members.includes(id)) return d.zone.leader_silent ? members : [d.device_id, ...members];
  }
  const own = s.devices[id]?.zone;
  if (own?.role === "member" && own.master) return [own.master, id];
  return [id];
}

/** Returns the chosen speaker, else the first online one. */
export function useSelected(): Device | undefined {
  const live = useLive();
  const id = useSyncExternalStore(
    (l) => {
      selListeners.add(l);
      return () => selListeners.delete(l);
    },
    () => selected,
  );
  const list = sortedDevices(live);
  return live.devices[id] ?? list.find((d) => d.online) ?? list[0];
}
