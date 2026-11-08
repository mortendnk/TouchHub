import { useEffect, useState, type FormEvent } from "react";
import { Users } from "lucide-react";
import { get, put } from "../api";
import { useT } from "../i18n";
import { Button, Card, Field, inputClass, run, toast } from "../ui";

interface AccessState {
  household: boolean;
  networks: string[];
  detected: string[];
  active: string[];
}

// Who may use TouchHub without logging in.
export function Access() {
  const { t } = useT();
  const [a, setA] = useState<AccessState | null>(null);
  const [household, setHousehold] = useState(true);
  const [networks, setNetworks] = useState("");

  const apply = (x: AccessState) => {
    setA(x);
    setHousehold(x.household);
    setNetworks(x.networks.join("\n"));
  };

  useEffect(() => {
    run(() => get<AccessState>("/system/access")).then((x) => x && apply(x));
  }, []);

  if (!a) return null;

  const save = async (e: FormEvent) => {
    e.preventDefault();
    const list = networks.split(/[\s,]+/).filter(Boolean);
    const next = await run(() => put<AccessState>("/system/access", { household, networks: list }));
    if (next) {
      apply(next);
      toast(t("saved"));
    }
  };

  return (
    <Card
      title={
        <span className="flex items-center gap-2">
          <Users size={18} /> {t("access")}
        </span>
      }
    >
      <p className="mb-4 text-sm text-muted">{t("accessHint")}</p>
      <form onSubmit={save} className="flex flex-col gap-4 text-sm">
        <label className="flex items-center justify-between gap-3">
          <span className="font-medium">{t("accessHousehold")}</span>
          <input type="checkbox" className="h-5 w-5" checked={household} onChange={(e) => setHousehold(e.target.checked)} />
        </label>
        <Field label={t("accessNetworks")} hint={`${t("accessDetected")}: ${a.detected.join(", ")}`}>
          <textarea
            className={`${inputClass} min-h-20 py-2 font-mono text-sm`}
            value={networks}
            placeholder={a.detected.filter((n) => !n.startsWith("127.")).join("\n")}
            onChange={(e) => setNetworks(e.target.value)}
          />
        </Field>
        <p className="rounded-tile bg-surface2 p-3 text-xs">
          {t("accessActive")}: {a.household ? a.active.join(", ") : t("accessOff")}
        </p>
        <p className="text-xs text-muted">{t("accessProxy")}</p>
        <div>
          <Button type="submit" variant="primary">
            {t("save")}
          </Button>
        </div>
      </form>
    </Card>
  );
}
