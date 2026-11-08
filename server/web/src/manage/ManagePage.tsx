import { useState } from "react";
import { useT, type Key } from "../i18n";
import { navigate } from "../session";
import { Card } from "../ui";
import { Access } from "./Access";
import { AppSetup } from "./AppSetup";
import { FirmwareCard } from "./Advanced";
import { Devices } from "./Devices";
import { Backups, Migration } from "./Migration";
import { QuietHours } from "./QuietHours";
import { Webhooks } from "./Webhooks";
import { APIKeys, CustomStream, Logs, Password, SystemInfo } from "./System";

const TABS: { id: string; label: Key }[] = [
  { id: "speakers", label: "tabSpeakers" },
  { id: "access", label: "tabAccess" },
  { id: "system", label: "tabSystem" },
];

// Verwalten, admin only: speakers (adding, migration, backups), access and
// security, system and maintenance.
export function ManagePage({ tab }: { tab?: string }) {
  const { t } = useT();
  const current = TABS.some((x) => x.id === tab) ? tab : "speakers";
  const [host, setHost] = useState("");

  return (
    <div className="flex flex-col gap-4">
      <nav aria-label={t("manage")} className="flex flex-wrap gap-2">
        {TABS.map((x) => (
          <a
            key={x.id}
            href={`/manage/${x.id}`}
            onClick={(e) => {
              e.preventDefault();
              navigate(`/manage/${x.id}`);
            }}
            aria-current={current === x.id ? "page" : undefined}
            className={`min-h-9 rounded-full px-4 py-2 text-sm font-medium ${current === x.id ? "bg-accent text-on-accent" : "bg-surface2"}`}
          >
            {t(x.label)}
          </a>
        ))}
      </nav>

      {current === "speakers" && (
        <div className="grid gap-4 xl:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-4">
            <Devices
              onMigrate={(h) => {
                setHost(h);
                document.getElementById("migration")?.scrollIntoView({ behavior: "smooth" });
              }}
            />
            <Card title={t("backups")}>
              <Backups />
            </Card>
          </div>
          <div id="migration" className="flex min-w-0 flex-col gap-4">
            <Migration host={host} setHost={setHost} />
            <FirmwareCard />
          </div>
        </div>
      )}

      {current === "access" && (
        <div className="grid gap-4 xl:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-4">
            <Access />
            <Password />
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            <AppSetup />
            <APIKeys />
          </div>
        </div>
      )}

      {current === "system" && (
        <div className="grid gap-4 xl:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-4">
            <SystemInfo />
            <QuietHours />
            <CustomStream />
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            <Webhooks />
            <Logs />
          </div>
        </div>
      )}
    </div>
  );
}
