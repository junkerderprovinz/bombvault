// Copying a disk straight onto another from the app, for a move to a bigger
// SSD. The disk Windows runs from cannot be the target while it runs, so that
// copy goes through the rescue stick.
import { type CSSProperties } from "react";
import { useNavigate } from "react-router-dom";

import { BackButton } from "../components/BackButton";
import { useDiskData } from "../components/disks/diskData";
import { CloneWizard } from "../components/disks/CloneWizard";
import { ImagerCard } from "../components/disks/ImagerCard";
import { IconLocal } from "../components/navGlyphs";
import { PageTitle } from "../components/PageTitle";
import { hueVars } from "../lib/appearance";
import { useT } from "../lib/i18n";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { hueCounter } from "./settings/shared";

export function DiskClone() {
  const { t } = useT();
  const navigate = useNavigate();
  const { data, reload } = useDiskData();
  const nextHue = hueCounter();

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle back="/backups">{t("disks.clone.title")}</PageTitle>
      <div style={hueVars(0) as CSSProperties} className="glim-hue flex flex-wrap items-center gap-x-4 gap-y-3">
        <span className="flex flex-none items-center gap-2">
          <BackButton to="/backups" label={t("desktop.navBackup")} />
          <span className="glim-row-glyph flex h-10 w-10 flex-none items-center justify-center rounded-control bg-stone-surface2 [&_svg]:h-5 [&_svg]:w-5">
            <IconLocal />
          </span>
        </span>
        <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
          <span className="text-status font-semibold text-stone-text max-md:hidden">{t("disks.clone.title")}</span>
          <span className="text-sm text-stone-textMuted">{t("disks.clone.line")}</span>
        </div>
      </div>
      <ImagerCard onReady={reload} />
      {!data ? <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p> : <CloneWizard place="app" disks={data.disks} nextHue={nextHue} onFinish={() => navigate("/backups")} />}
    </div>
  );
}
