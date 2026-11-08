import { useEffect, useState, type FormEvent } from "react";
import { Moon } from "lucide-react";
import { get, put, type QuietHours as QH } from "../api";
import { useT } from "../i18n";
import { Badge, Button, Card, Field, inputClass, run, toast } from "../ui";

interface Answer {
  quiet_hours: QH;
  active: boolean;
  max_volume_now: number;
}

export function QuietHours() {
  const { t } = useT();
  const [a, setA] = useState<Answer | null>(null);
  const [q, setQ] = useState<QH | null>(null);

  useEffect(() => {
    run(() => get<Answer>("/system/quiet-hours")).then((x) => {
      if (x) {
        setA(x);
        setQ(x.quiet_hours);
      }
    });
  }, []);

  if (!q) return null;

  const save = async (e: FormEvent) => {
    e.preventDefault();
    const next = await run(() => put<Answer>("/system/quiet-hours", q));
    if (next) {
      setA(next);
      setQ(next.quiet_hours);
      toast(t("saved"));
    }
  };

  return (
    <Card
      title={
        <span className="flex items-center gap-2">
          <Moon size={18} /> {t("quietHours")}
        </span>
      }
      actions={a?.active && <Badge tone="accent">{`${t("quietNow")} ${a.max_volume_now}`}</Badge>}
    >
      <p className="mb-4 text-sm text-muted">{t("quietHoursHint")}</p>
      <form onSubmit={save} className="flex flex-col gap-4 text-sm">
        <label className="flex items-center justify-between gap-3">
          <span className="font-medium">{t("quietEnabled")}</span>
          <input type="checkbox" className="h-5 w-5" checked={q.enabled} onChange={(e) => setQ({ ...q, enabled: e.target.checked })} />
        </label>
        <div className="grid grid-cols-3 gap-3">
          <Field label={t("quietFrom")}>
            <input type="time" className={inputClass} value={q.start} onChange={(e) => setQ({ ...q, start: e.target.value })} required />
          </Field>
          <Field label={t("quietTo")}>
            <input type="time" className={inputClass} value={q.end} onChange={(e) => setQ({ ...q, end: e.target.value })} required />
          </Field>
          <Field label={t("quietMax")}>
            <input
              type="number"
              min={0}
              max={100}
              className={inputClass}
              value={q.max_volume}
              onChange={(e) => setQ({ ...q, max_volume: Number(e.target.value) })}
              required
            />
          </Field>
        </div>
        <label className="flex items-center justify-between gap-3">
          <span>{t("quietEnforce")}</span>
          <input type="checkbox" className="h-5 w-5" checked={q.enforce} onChange={(e) => setQ({ ...q, enforce: e.target.checked })} />
        </label>
        <div>
          <Button type="submit" variant="primary">
            {t("save")}
          </Button>
        </div>
      </form>
    </Card>
  );
}
