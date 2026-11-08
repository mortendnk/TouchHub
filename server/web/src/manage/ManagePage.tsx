import { useState } from "react";
import { useT } from "../i18n";
import { Card } from "../ui";
import { Devices } from "./Devices";
import { Backups, Migration } from "./Migration";
import { APIKeys, CustomStream, Logs, Password, SystemInfo } from "./System";
import { AppSetup } from "./AppSetup";
import { QuietHours } from "./QuietHours";
import { DeviceTools, FirmwareCard } from "./Advanced";

export function ManagePage() {
  const { t } = useT();
  const [host, setHost] = useState("");

  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <div className="flex min-w-0 flex-col gap-4">
        <Devices
          onMigrate={(h) => {
            setHost(h);
            document.getElementById("migration")?.scrollIntoView({ behavior: "smooth" });
          }}
        />
        <div id="migration">
          <Migration host={host} setHost={setHost} />
        </div>
        <Card title={t("backups")}>
          <Backups />
        </Card>
        <DeviceTools />
        <FirmwareCard />
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        <SystemInfo />
        <QuietHours />
        <AppSetup />
        <CustomStream />
        <APIKeys />
        <Password />
        <Logs />
      </div>
    </div>
  );
}
