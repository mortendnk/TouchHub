import { useEffect, useState } from "react";
import { Play, Trash2, Tv } from "lucide-react";
import { del, get, post, type Scene, type SceneResult } from "../api";
import { useLive } from "../live";
import { useT } from "../i18n";
import { useIsAdmin } from "../session";
import { Button, Card, Empty, IconButton, run, toast } from "../ui";

export function Scenes() {
  const { t } = useT();
  const admin = useIsAdmin();
  const live = useLive();
  const [scenes, setScenes] = useState<Scene[]>([]);
  const [busy, setBusy] = useState<number | null>(null);

  const load = () => run(() => get<Scene[]>("/scenes")).then((s) => s && setScenes(s));

  useEffect(() => {
    load();
  }, [live.scenesRev]);

  const hasTV = Object.values(live.devices).some((d) => (d.profile.features ?? []).includes("tv"));
  const hasTVScene = scenes.some((s) => s.actions.some((a) => a.source === "PRODUCT" && a.source_account === "TV"));

  const runScene = async (s: Scene) => {
    setBusy(s.id);
    const res = await run(() => post<SceneResult>(`/scenes/${s.id}/run`));
    setBusy(null);
    if (!res) return;
    if (res.ok) toast(`${s.name}: ${t("sceneDone")}`);
    else
      toast(
        `${t("sceneFailed")}: ${res.steps
          .filter((x) => !x.ok)
          .map((x) => `${x.name} ${x.detail ?? ""}`)
          .join("; ")}`,
        "error",
      );
  };

  const remove = async (s: Scene) => {
    if (!confirm(`${s.name}: ${t("delete")}?`)) return;
    await run(() => del(`/scenes/${s.id}`));
    load();
  };

  return (
    <Card title={t("scenes")}>
      {scenes.length === 0 ? (
        <Empty>{t("noScenes")}</Empty>
      ) : (
        <ul className="flex flex-col gap-2">
          {scenes.map((s) => (
            <li key={s.id} className="flex items-center gap-3 rounded-tile border border-line bg-bg p-2 pl-3">
              <span className="min-w-0 flex-1 truncate font-medium">{s.name}</span>
              {admin && (
                <IconButton label={t("delete")} onClick={() => remove(s)} className="bg-transparent!">
                  <Trash2 size={16} />
                </IconButton>
              )}
              <Button variant="primary" busy={busy === s.id} onClick={() => runScene(s)}>
                <Play size={16} /> {t("sceneRun")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {admin && hasTV && !hasTVScene && (
        <div className="mt-3 rounded-tile bg-surface2 p-3 text-sm">
          <p className="text-muted">{t("sceneTvHint")}</p>
          <Button className="mt-2" onClick={() => run(() => post("/scenes/tv-mode", {})).then(load)}>
            <Tv size={16} /> {t("sceneTv")}
          </Button>
        </div>
      )}
    </Card>
  );
}
