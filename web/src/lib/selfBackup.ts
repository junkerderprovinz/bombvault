import type { TimelinePlace, TimelineRow } from "./api";

const MAX_PILLS = 30;

/** The bar of kept backups: how many pills, how many are filled, and whether the next one waits dashed. */
export function pillBar(kept: number, keep: number, on: boolean): { slots: number; filled: number; next: boolean } {
  if (keep <= 0) return { slots: Math.min(kept, MAX_PILLS), filled: Math.min(kept, MAX_PILLS), next: false };
  const slots = Math.min(keep, MAX_PILLS);
  const filled = Math.min(slots, keep > MAX_PILLS ? Math.round((kept / keep) * slots) : kept);
  return { slots, filled, next: on && filled < slots };
}

/** How many of the timeline's backups the home place holds. */
export function keptBackups(places: TimelinePlace[], rows: TimelineRow[]): number {
  const home = places.find((p) => p.kind === "home");
  if (!home) return 0;
  return rows.filter((r) => r.places.some((m) => m.place === home.place)).length;
}
