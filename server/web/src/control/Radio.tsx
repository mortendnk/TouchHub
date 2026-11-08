import { useEffect, useState, type FormEvent } from "react";
import { ListPlus, Play, Search, Star } from "lucide-react";
import { get, patch, post, stationArt, type Device, type Station } from "../api";
import { putDevice, useLive } from "../live";
import { useT } from "../i18n";
import { Button, Card, Empty, IconButton, StationLogo, inputClass, run } from "../ui";
import { SlotPicker } from "./Presets";

const COUNTRIES = ["", "DE", "AT", "CH", "GB", "US", "FR", "NL", "DK", "IT", "ES"];

// stored makes sure a search result exists on the server and returns it.
async function stored(st: Station): Promise<Station | undefined> {
  return run(() => post<Station>("/stations", st));
}

export function Radio({ device }: { device: Device }) {
  const { t } = useT();
  const live = useLive();
  const [tab, setTab] = useState<"favorites" | "search">("favorites");
  const [favorites, setFavorites] = useState<Station[]>([]);
  const [query, setQuery] = useState("");
  const [country, setCountry] = useState("");
  const [tag, setTag] = useState("");
  const [results, setResults] = useState<Station[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [assign, setAssign] = useState<Station | null>(null);

  useEffect(() => {
    run(() => get<Station[]>("/stations?favorites=true")).then((l) => setFavorites(l ?? []));
  }, [live.stationsRev]);

  const search = async (e: FormEvent) => {
    e.preventDefault();
    if (!query && !country && !tag) return;
    setBusy(true);
    const q = new URLSearchParams({ limit: "40" });
    if (query) q.set("name", query);
    if (country) q.set("country", country);
    if (tag) q.set("tag", tag);
    const list = await run(() => get<Station[]>(`/radio/search?${q}`));
    setResults(list ?? []);
    setBusy(false);
  };

  const play = async (st: Station) => {
    const s = await stored(st);
    if (!s) return;
    const next = await run(() => post<Device>(`/devices/${device.device_id}/play`, { station_id: s.id }));
    if (next) putDevice(next);
  };

  const toggleFavorite = async (st: Station) => {
    const s = await stored({ ...st, favorite: !st.favorite });
    if (!s) return;
    if (s.favorite !== !st.favorite) await run(() => patch(`/stations/${s.id}`, { favorite: !st.favorite }));
    setResults((r) => r?.map((x) => (x.id === st.id ? { ...x, favorite: !st.favorite } : x)) ?? r);
  };

  const toPreset = async (st: Station) => {
    const s = await stored(st);
    if (s) setAssign(s);
  };

  const list = tab === "favorites" ? favorites : (results ?? []);

  return (
    <Card
      title={t("radio")}
      actions={
        <div className="flex rounded-full bg-surface2 p-1 text-sm">
          {(["favorites", "search"] as const).map((k) => (
            <button
              key={k}
              onClick={() => setTab(k)}
              className={`min-h-9 rounded-full px-3.5 font-medium ${tab === k ? "bg-surface shadow-sm" : "text-muted"}`}
            >
              {k === "favorites" ? t("favorites") : t("search")}
            </button>
          ))}
        </div>
      }
    >
      {tab === "search" && (
        <form onSubmit={search} className="mb-4 flex flex-col gap-2 sm:flex-row">
          <input
            className={inputClass}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("searchPlaceholder")}
            aria-label={t("search")}
            enterKeyHint="search"
          />
          <div className="flex gap-2">
            <select className={`${inputClass} sm:w-24`} value={country} onChange={(e) => setCountry(e.target.value)} aria-label={t("country")}>
              {COUNTRIES.map((c) => (
                <option key={c} value={c}>
                  {c || t("country")}
                </option>
              ))}
            </select>
            <input className={`${inputClass} sm:w-32`} value={tag} onChange={(e) => setTag(e.target.value)} placeholder={t("tag")} aria-label={t("tag")} />
            <Button type="submit" variant="primary" busy={busy} aria-label={t("search")}>
              <Search size={18} />
            </Button>
          </div>
        </form>
      )}

      {list.length === 0 ? (
        <Empty>{tab === "favorites" ? t("noFavorites") : results === null ? t("searchPlaceholder") : t("noResults")}</Empty>
      ) : (
        <ul className="flex flex-col divide-y divide-line">
          {list.map((st) => {
            const playing = device.now_playing?.station_id === st.id && !device.now_playing.standby;
            return (
              <li key={st.id} className="flex items-center gap-3 py-2">
                <StationLogo src={tab === "favorites" && st.image_url ? stationArt(st.id) : st.image_url} name={st.name} size={44} />
                <div className="min-w-0 flex-1">
                  <p className={`truncate font-medium ${playing ? "text-accent" : ""}`}>{st.name}</p>
                  <p className="truncate text-xs text-muted">
                    {(playing && device.now_playing?.stream_title) || [st.country, st.codec, st.tags?.split(",").slice(0, 2).join(", ")].filter(Boolean).join(" · ")}
                  </p>
                </div>
                <IconButton label={st.favorite ? t("removeFavorite") : t("addFavorite")} onClick={() => toggleFavorite(st)} className="bg-transparent!">
                  <Star size={18} className={st.favorite ? "fill-accent text-accent" : ""} />
                </IconButton>
                <IconButton label={t("presetAssign")} onClick={() => toPreset(st)} className="bg-transparent!">
                  <ListPlus size={18} />
                </IconButton>
                <IconButton label={`${t("playOn")} ${device.name}`} onClick={() => play(st)} active={playing}>
                  <Play size={18} />
                </IconButton>
              </li>
            );
          })}
        </ul>
      )}
      <SlotPicker device={device} station={assign} onDone={() => setAssign(null)} />
    </Card>
  );
}
