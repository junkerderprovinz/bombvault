// Writing an image back onto a disk from the app. The disk Windows runs from
// cannot be written while it runs, so here an image goes onto another disk,
// such as a new SSD, and the rescue stick restores the system disk itself.
import { useCallback, type CSSProperties } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";

import { BackButton } from "../components/BackButton";
import { useDiskData } from "../components/disks/diskData";
import { ImagerCard } from "../components/disks/ImagerCard";
import { RestoreWizard } from "../components/disks/RestoreWizard";
import { IconRestore } from "../components/navGlyphs";
import { PageTitle } from "../components/PageTitle";
import { hueVars } from "../lib/appearance";
import { listDiskImages, type DiskSet } from "../lib/disks";
import { useT } from "../lib/i18n";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { hueCounter } from "./settings/shared";

export function DiskRestore() {
  const { t } = useT();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const { data, reload } = useDiskData();
  const nextHue = hueCounter();
  // The Restore page lists the images too, so the way back leads where the
  // person came from.
  const set = params.get("from") === "restore" ? null : params.get("set");
  const back = set ? { to: `/disks/sets/${encodeURIComponent(set)}`, label: data?.sets.find((s) => s.id === set)?.name ?? t("desktop.navBackup") } : { to: "/restore", label: t("nav.restore") };
  const loadImages = useCallback((set: DiskSet) => listDiskImages(set.id).then((r) => r.images ?? []), []);

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle back={back.to}>{t("disks.restoreTitle")}</PageTitle>
      <div style={hueVars(0) as CSSProperties} className="glim-hue flex flex-wrap items-center gap-x-4 gap-y-3">
        <span className="flex flex-none items-center gap-2">
          <BackButton to={back.to} label={back.label} />
          <span className="glim-row-glyph flex h-10 w-10 flex-none items-center justify-center rounded-control bg-stone-surface2 [&_svg]:h-5 [&_svg]:w-5">
            <IconRestore />
          </span>
        </span>
        <div className="flex min-w-0 flex-1 basis-64 flex-col gap-0.5">
          <span className="text-status font-semibold text-stone-text max-md:hidden">{t("disks.restoreTitle")}</span>
          <span className="text-sm text-stone-textMuted">{t("disks.restoreLine")}</span>
        </div>
      </div>
      <ImagerCard onReady={reload} />
      {!data ? (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : (
        <RestoreWizard
          place="app"
          sets={data.sets.filter((s) => s.lastImage > 0)}
          loadImages={loadImages}
          disks={data.disks}
          startSet={params.get("set") ?? undefined}
          startImage={params.get("image") ?? undefined}
          nextHue={nextHue}
          onFinish={() => navigate(back.to)}
        />
      )}
    </div>
  );
}
