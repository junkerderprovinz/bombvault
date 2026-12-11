import type { CSSProperties } from "react";

import { type Disk, type DiskPartition, type PartitionRole, ROLE_ORDER } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { useT, type TranslationKey } from "../../lib/i18n";
import { Badge } from "../Badge";
import { IconKey } from "../glyphs";

export const ROLE_LABEL: Record<PartitionRole, TranslationKey> = {
  esp: "disks.role.esp",
  msr: "disks.role.msr",
  windows: "disks.role.windows",
  recovery: "disks.role.recovery",
  data: "disks.role.data",
  "linux-root": "disks.role.linuxRoot",
  "linux-boot": "disks.role.linuxBoot",
  swap: "disks.role.swap",
};

// Palette positions, which hold distinct colours in every colour mode, so a
// role keeps its colour from bar to legend and from disk to disk.
const ROLE_HUE: Record<PartitionRole, number> = {
  windows: 4,
  "linux-root": 2,
  data: 3,
  "linux-boot": 5,
  esp: 0,
  msr: 6,
  recovery: 1,
  swap: 7,
};

function roleColour(role: PartitionRole): string {
  return `var(--rb-${ROLE_HUE[role]})`;
}

/** partitionName is how a partition is called in a row or a plan: its drive
 *  letter or mount point with its role. */
export function partitionName(p: DiskPartition, t: (key: TranslationKey) => string): string {
  const role = t(ROLE_LABEL[p.role]);
  return p.mount ? `${p.mount} ${p.label ?? role}` : (p.label ?? role);
}

// A partition of a few megabytes would vanish beside a terabyte, so every
// segment keeps a sliver and the large ones give up the room.
const MIN_SHARE = 0.012;

function shares(parts: { bytes: number }[], total: number): number[] {
  const raw = parts.map((p) => p.bytes / total);
  const lifted = raw.map((s) => Math.max(s, MIN_SHARE));
  const extra = lifted.reduce((a, b) => a + b, 0) - 1;
  const big = raw.filter((s) => s > MIN_SHARE * 4).reduce((a, b) => a + b, 0);
  return lifted.map((s, i) => (raw[i] > MIN_SHARE * 4 && big > 0 ? s - (extra * raw[i]) / big : s));
}

/**
 * PartitionBar draws a disk as its partitions side by side, each as wide as
 * its share of the disk, with the used part filled. A wide segment names its
 * drive letter and size; the legend under the bar names them all.
 */
export function PartitionBar({ disk, compact = false }: { disk: Pick<Disk, "bytes" | "partitions">; compact?: boolean }) {
  const { t } = useT();
  const parts = disk.partitions;
  const free = disk.bytes - parts.reduce((n, p) => n + p.bytes, 0);
  const segments = [...parts.map((p) => ({ part: p, bytes: p.bytes })), ...(free > disk.bytes * 0.01 ? [{ part: null, bytes: free }] : [])];
  const widths = shares(segments, disk.bytes);
  return (
    <div
      role="img"
      aria-label={parts.map((p) => `${partitionName(p, t)} ${humanBytes(p.bytes)}`).join(", ")}
      data-partition-bar
      className={`flex w-full gap-0.5 overflow-hidden rounded-control ${compact ? "h-3" : "h-9"}`}
    >
      {segments.map(({ part, bytes }, i) => {
        const share = widths[i];
        if (!part) {
          return (
            <span
              key="free"
              style={{ flexBasis: `${share * 100}%` }}
              className="flex min-w-0 shrink grow-0 items-center justify-center bg-stone-surface2 text-caption text-stone-textMuted"
            >
              {!compact && share > 0.12 && t("disks.unallocated").replace("{size}", humanBytes(bytes))}
            </span>
          );
        }
        const used = part.usedBytes !== undefined ? part.usedBytes / part.bytes : 1;
        const colour = roleColour(part.role);
        return (
          <span
            key={part.id}
            data-role={part.role}
            title={`${partitionName(part, t)} · ${humanBytes(part.bytes)}`}
            style={{ flexBasis: `${share * 100}%`, "--seg": colour } as CSSProperties}
            className="relative flex min-w-0 shrink grow-0 items-center overflow-hidden bg-[color-mix(in_srgb,var(--seg)_22%,transparent)]"
          >
            <span aria-hidden="true" style={{ width: `${used * 100}%` }} className="absolute inset-y-0 start-0 bg-[color-mix(in_srgb,var(--seg)_62%,transparent)]" />
            {!compact && share > 0.14 && (
              <span className="relative flex min-w-0 items-center gap-1.5 px-2.5 text-caption font-semibold text-stone-text">
                {part.bitlocker && (
                  <span className="flex flex-none [&_svg]:h-3 [&_svg]:w-3">
                    <IconKey />
                  </span>
                )}
                <span className="truncate">
                  {partitionName(part, t)} · {humanBytes(part.bytes)}
                </span>
              </span>
            )}
          </span>
        );
      })}
    </div>
  );
}

/** PartitionLegend names each partition of a disk under its bar, with what
 *  it holds and the BitLocker mark. */
export function PartitionLegend({ disk }: { disk: Pick<Disk, "partitions"> }) {
  const { t } = useT();
  const parts = [...disk.partitions].sort((a, b) => ROLE_ORDER.indexOf(a.role) - ROLE_ORDER.indexOf(b.role));
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1.5 text-caption text-stone-textSub">
      {parts.map((p) => (
        <li key={p.id} className="inline-flex flex-wrap items-center gap-x-1.5 gap-y-0.5 whitespace-nowrap">
          <span aria-hidden="true" style={{ background: roleColour(p.role) }} className="h-2.5 w-2.5 flex-none rounded-[3px]" />
          <span className="font-medium text-stone-text">{partitionName(p, t)}</span>
          <span className="tabular-nums">
            {p.usedBytes !== undefined
              ? t("disks.usedOf").replace("{used}", humanBytes(p.usedBytes)).replace("{size}", humanBytes(p.bytes))
              : humanBytes(p.bytes)}
          </span>
          {p.fs && <span>{p.fs}</span>}
          {p.bitlocker && (
            <Badge tone="neutral" size="small" title={t("disks.bitlockerTip")}>
              {t("disks.bitlocker")}
            </Badge>
          )}
          {p.lvm && (
            <Badge tone="neutral" size="small">
              LVM
            </Badge>
          )}
        </li>
      ))}
    </ul>
  );
}
