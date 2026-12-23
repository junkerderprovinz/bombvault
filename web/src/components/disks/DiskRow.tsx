import type { ReactNode } from "react";

import { hasBitLocker, type Disk } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { Badge } from "../Badge";
import { IconCheck, IconFlash, IconLocal } from "../navGlyphs";
import { PartitionBar, PartitionLegend } from "./PartitionBar";

export const FIELD = "rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus";

/** diskLine names a disk the way it can be told apart from the others: its
 *  bus, its size and its serial number. */
export function diskLine(disk: Disk, t: (key: "disks.serial") => string): string {
  return [disk.bus, humanBytes(disk.bytes), t("disks.serial").replace("{serial}", disk.serial)].join(" · ");
}

/**
 * DiskRow is one disk with its partitions. It is a choice when onPick is
 * given: a check in a list of disks to image, or one target among several. A
 * disk that cannot be picked says why in `refusal`.
 */
export function DiskRow({
  disk,
  picked = false,
  onPick,
  radio = false,
  refusal,
  badges,
}: {
  disk: Disk;
  picked?: boolean;
  onPick?: () => void;
  /** One disk of several is picked, not any number. */
  radio?: boolean;
  refusal?: string;
  badges?: ReactNode;
}) {
  const { t } = useT();
  const head = (
    <span className="flex w-full flex-wrap items-center gap-x-3 gap-y-1">
      <span
        className="glim-row-glyph flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 text-accentGlyph [&_svg]:h-[18px] [&_svg]:w-[18px]"
      >
        {picked && !radio ? <IconCheck /> : disk.removable ? <IconFlash /> : <IconLocal />}
      </span>
      <span className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5 text-start">
        <span className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-semibold text-stone-text">{disk.model}</span>
          {disk.system && (
            <Badge tone="neutral" size="small" title={t("disks.systemDiskTip")}>
              {t("disks.systemDisk")}
            </Badge>
          )}
          {disk.partitions.length === 0 && (
            <Badge tone="neutral" size="small">
              {t("disks.emptyDisk")}
            </Badge>
          )}
          {hasBitLocker(disk) && (
            <Badge tone="neutral" size="small" title={t("disks.bitlockerTip")}>
              {t("disks.bitlocker")}
            </Badge>
          )}
          {badges}
        </span>
        <span dir="ltr" className="text-start text-xs tabular-nums text-stone-textMuted">
          {diskLine(disk, t)}
        </span>
      </span>
    </span>
  );
  const body = (
    <>
      {head}
      <PartitionBar disk={disk} />
      {disk.partitions.length > 0 && <PartitionLegend disk={disk} />}
      {refusal && <span className="text-xs text-statusWarn">{refusal}</span>}
    </>
  );
  if (!onPick) return <div className="flex flex-col gap-3 py-3">{body}</div>;
  return (
    <button
      type="button"
      role={radio ? "radio" : "checkbox"}
      aria-checked={picked}
      aria-label={disk.model}
      data-disk={disk.id}
      disabled={!!refusal}
      onClick={onPick}
      className={`flex w-full flex-col gap-3 rounded-control p-3 text-start outline-offset-2 transition-colors glim-field-focus ${
        picked ? "bg-accentSoft" : "enabled:hover:bg-hover"
      } disabled:cursor-not-allowed disabled:opacity-70`}
    >
      {body}
    </button>
  );
}
