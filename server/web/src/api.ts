// Typed client for /api/v1 (see server/internal/api/openapi.yaml).

export interface NowPlaying {
  source: string;
  source_account?: string;
  status?: string;
  standby: boolean;
  item_name?: string;
  station?: string;
  track?: string;
  artist?: string;
  album?: string;
  art_url?: string;
  location?: string;
  presetable: boolean;
  station_id?: string;
  stream_title?: string;
}

export interface Preset {
  slot: number;
  source: string;
  name: string;
  location?: string;
  station_id?: string;
  station?: { name?: string; stream_url?: string; image_url?: string; via?: string };
}

export interface SourceStatus {
  source: string;
  account?: string;
  status: string;
  label?: string;
}

export interface Device {
  device_id: string;
  name: string;
  type: string;
  host: string;
  http_port: number;
  online: boolean;
  live: boolean;
  last_seen: string;
  firmware?: string;
  firmware_ok: boolean;
  marge_url?: string;
  marge_state?: "bose" | "touchhub" | "foreign" | "none";
  profile: { key: string; name: string; features: string[] | null };
  sources: SourceStatus[] | null;
  now_playing?: NowPlaying;
  volume?: { level: number; muted: boolean };
  bass?: { level: number; min: number; max: number; default: number; available: boolean };
  presets: Preset[];
  zone?: { role: "standalone" | "master" | "member"; master?: string; members?: { device_id: string; ip?: string }[]; leader_silent?: boolean };
  telnet_reachable: boolean;
  ssh_open: boolean;
  pro?: Pro;
}

export interface Settings {
  clock?: { enabled: boolean; format: "12" | "24" | "auto"; brightness: number; time_zone?: string; device_time?: string };
  auto_off?: boolean;
  aux_name?: string;
  bluetooth?: { mac?: string; ready: boolean; active: boolean };
  network?: { ssid?: string; signal?: string; frequency_mhz?: number; ip?: string; mac?: string; wired?: boolean };
  components: { category: string; version?: string; serial?: string }[];
  start_volume?: number;
}

export interface RecentItem {
  index: number;
  name: string;
  source: string;
  source_account?: string;
  played_at: string;
  playable: boolean;
  station_id?: string;
}

export interface QuietHours {
  enabled: boolean;
  start: string;
  end: string;
  max_volume: number;
  enforce: boolean;
}

export interface Range {
  value: number;
  min: number;
  max: number;
  step: number;
}

export interface Pro {
  audio_mode?: string;
  audio_modes?: string[];
  av_sync_delay?: number;
  bass?: Range;
  treble?: Range;
  center_level?: Range;
  rear_level?: Range;
  cec_mode?: string;
  hdmi_assignment?: string;
  rear_speakers?: boolean;
  bass_module?: boolean;
}

export interface SceneAction {
  device_id: string;
  power?: boolean;
  source?: string;
  source_account?: string;
  preset?: number;
  station_id?: string;
  volume?: number;
  audio_mode?: string;
}

export interface Scene {
  id: number;
  name: string;
  actions: SceneAction[];
}

export interface SceneResult {
  ok: boolean;
  steps: { device_id: string; name: string; ok: boolean; detail?: string }[];
}

export interface Station {
  id: string;
  name: string;
  stream_url: string;
  image_url?: string;
  homepage?: string;
  country?: string;
  tags?: string;
  codec?: string;
  hls: boolean;
  source?: string;
  favorite: boolean;
  proxy_url?: string;
  stream_title?: string;
}

export interface Group {
  id: number;
  name: string;
  master_id: string;
  members: string[];
  persistent: boolean;
  active: boolean;
  formed: boolean;
}

export interface Axis {
  name: string;
  ok: boolean;
  detail: string;
}

export interface ScanResult {
  report: { device_id: string; name: string; type: string; firmware: string; marge_url: string };
  state: string;
  url_source: string;
  urls: { marge: string; bmx: string; swupdate: string; stats: string };
  methods: string[] | null;
  recommended: string;
  firmware_ok: boolean;
  notes?: string[];
}

export interface MigrationResult {
  run_id: number;
  device_id: string;
  method: string;
  status: string;
  backup_id: number;
  backup_path?: string;
  axes?: Axis[];
  imported_presets: number;
  next?: string[];
  log: string;
  error?: string;
}

export interface Backup {
  id: number;
  device_id: string;
  reason: string;
  path: string;
  created_at: string;
}

export interface LogEntry {
  time: string;
  level: string;
  message: string;
  attrs?: Record<string, string>;
}

export interface APIKey {
  id: number;
  name: string;
  prefix: string;
  created_at: string;
  last_used?: string;
}

export interface Health {
  status: string;
  version: string;
  public_url: string;
  uptime_seconds: number;
  devices: number;
  devices_online: number;
}

export interface AuthStatus {
  setup_required: boolean;
  authenticated: boolean;
  role?: "admin" | "household" | "";
  version: string;
}

export interface Found {
  device_id: string;
  name: string;
  type: string;
  marge_url: string;
  methods: string[];
  endpoint: { host: string; http_port: number };
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

let onUnauthorized: () => void = () => {};

export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch("/api/v1" + path, {
    method,
    credentials: "same-origin",
    headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  const text = await res.text();
  let data: unknown = undefined;
  try {
    data = text ? JSON.parse(text) : undefined;
  } catch {
    data = undefined;
  }

  if (!res.ok) {
    if (res.status === 401 && !path.startsWith("/auth/")) onUnauthorized();
    const msg = (data as { error?: string } | undefined)?.error ?? `HTTP ${res.status}`;
    throw new ApiError(res.status, msg);
  }

  return data as T;
}

export const get = <T>(path: string) => api<T>("GET", path);
export const post = <T>(path: string, body?: unknown) => api<T>("POST", path, body ?? {});
export const put = <T>(path: string, body?: unknown) => api<T>("PUT", path, body ?? {});
export const patch = <T>(path: string, body?: unknown) => api<T>("PATCH", path, body ?? {});
export const del = <T>(path: string) => api<T>("DELETE", path);

export const stationArt = (id: string) => `/api/v1/stations/${encodeURIComponent(id)}/art`;

export function hasFeature(d: Device, f: string) {
  return (d.profile.features ?? []).includes(f);
}
