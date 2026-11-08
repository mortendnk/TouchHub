import { useEffect, useState } from "react";
import { Plus, Send, Trash2, Webhook } from "lucide-react";
import { get, post, put } from "../api";
import { useT } from "../i18n";
import { Button, Card, IconButton, inputClass, run, toast } from "../ui";

interface Hook {
  url: string;
  events: string[];
}

// Outgoing webhooks for Home Assistant, Node-RED and co.
export function Webhooks() {
  const { t } = useT();
  const [hooks, setHooks] = useState<Hook[] | null>(null);
  const [events, setEvents] = useState<string[]>([]);

  useEffect(() => {
    run(() => get<{ webhooks: Hook[]; events: string[] }>("/system/webhooks")).then((x) => {
      if (x) {
        setHooks(x.webhooks);
        setEvents(x.events);
      }
    });
  }, []);

  if (!hooks) return null;

  const update = (i: number, h: Partial<Hook>) => setHooks(hooks.map((x, j) => (j === i ? { ...x, ...h } : x)));

  const save = async () => {
    const next = await run(() => put<{ webhooks: Hook[] }>("/system/webhooks", { webhooks: hooks.filter((h) => h.url.trim()) }));
    if (next) {
      setHooks(next.webhooks);
      toast(t("saved"));
    }
  };

  const test = async () => {
    const r = await run(() => post<{ sent: number }>("/system/webhooks/test"));
    if (r) toast(`${t("webhookSent")} ${r.sent}`);
  };

  return (
    <Card
      title={
        <span className="flex items-center gap-2">
          <Webhook size={18} /> {t("webhooks")}
        </span>
      }
    >
      <p className="mb-3 text-sm text-muted">{t("webhooksHint")}</p>
      <ul className="flex flex-col gap-3">
        {hooks.map((h, i) => (
          <li key={i} className="rounded-tile border border-line bg-bg p-3">
            <div className="flex items-center gap-2">
              <input className={inputClass} value={h.url} placeholder="http://homeassistant.local:8123/api/webhook/…" onChange={(e) => update(i, { url: e.target.value })} />
              <IconButton label={t("delete")} onClick={() => setHooks(hooks.filter((_, j) => j !== i))} className="bg-transparent!">
                <Trash2 size={16} />
              </IconButton>
            </div>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {events.map((ev) => {
                const on = h.events.includes(ev);
                return (
                  <button
                    key={ev}
                    onClick={() => update(i, { events: on ? h.events.filter((x) => x !== ev) : [...h.events, ev] })}
                    className={`min-h-8 rounded-full px-3 text-xs font-medium ${on ? "bg-accent text-on-accent" : "bg-surface2"}`}
                  >
                    {ev}
                  </button>
                );
              })}
            </div>
            {h.events.length === 0 && <p className="mt-1 text-xs text-muted">{t("allEvents")}</p>}
          </li>
        ))}
      </ul>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button onClick={() => setHooks([...hooks, { url: "", events: [] }])}>
          <Plus size={16} /> {t("webhookAdd")}
        </Button>
        <Button variant="primary" onClick={save}>
          {t("save")}
        </Button>
        <Button variant="ghost" onClick={test} disabled={hooks.length === 0}>
          <Send size={16} /> {t("webhookTest")}
        </Button>
      </div>
    </Card>
  );
}
