// What the storage pages read out of a storage location: who uses it, how full
// it is, and which of its settings a section holds for itself.

import type {
  FollowedSetting,
  OffsiteDomain,
  RetentionKeep,
  StorageLocation,
  StorageLocationCapacity,
  StorageLocationSection,
} from "./api";
import { hostPath } from "./hostPath";
import { FORECAST_CAP_WEEKS, FORECAST_WARN_WEEKS, humanBytes } from "./forecast";
import type { useT } from "./i18n";
import type { KeepCounts } from "./keepPlan";
import { formatList } from "./placement";
import { DOMAIN_LABEL } from "./sectionLabels";

type T = ReturnType<typeof useT>["t"];

export { DOMAIN_LABEL };

export function locationRoute(id: string): string {
  return `/storage/${encodeURIComponent(id)}`;
}

function ownFolder(location: StorageLocation): boolean {
  return location.object === "path" && location.kind === "local";
}

/** namedLocal calls the sections' own folder on this host Local, as the
 *  placement buttons do, unless it was given a name. Several such folders keep
 *  their own names to tell them apart, so `all` is the whole list they are
 *  counted in. */
export function namedLocal(t: T, locations: StorageLocation[], all = locations): StorageLocation[] {
  if (all.filter(ownFolder).length !== 1) return locations;
  return locations.map((location) => (ownFolder(location) && !location.renamed ? { ...location, name: t("placement.segLocal") } : location));
}

// The part of an address that tells two places apart: the server it is on,
// or else its last folder.
function placeHint(where: string): string {
  const server = /:\/\/(?:[^@/]*@)?([^/:]+)/.exec(where);
  if (server) return server[1];
  const parts = where.split(/[/:]/).filter(Boolean);
  return parts[parts.length - 1] ?? where;
}

/** distinctNames adds to each of two or more locations with the same name
 *  where it is, so a list that shows them side by side can tell them apart. */
export function distinctNames(locations: StorageLocation[]): StorageLocation[] {
  const named = (location: StorageLocation) => location.name.trim().toLowerCase();
  return locations.map((location) => {
    const same = locations.filter((other) => named(other) === named(location));
    if (same.length < 2) return location;
    const hint = placeHint(location.where);
    const clear = same.filter((other) => placeHint(other.where) === hint).length === 1;
    return { ...location, name: `${location.name} · ${clear ? hint : location.where}` };
  });
}

/** isOwnFolder says whether a section is its own folder at a location: a home
 *  that is neither a named repository nor a target's direct one. */
export function isOwnFolder(section: StorageLocationSection): boolean {
  return section.use === "home" && !section.repoId && !section.targetId;
}

/** ownFolderSection is a section's own folder at a location. */
export function ownFolderSection(location: StorageLocation, domain: string): StorageLocationSection | undefined {
  return location.sections.find((s) => s.domain === domain && isOwnFolder(s));
}

/** localName is what the storage pages call a section's own folder, read off
 *  the list namedLocal named: Local while it is the only folder on this host,
 *  the name of the storage location it lies in, its own name otherwise, and
 *  Local until the list is in. */
export function localName(t: T, locations: StorageLocation[], domain: string): string {
  const at = locations.find((location) => ownFolderSection(location, domain));
  return at?.name ?? t("placement.segLocal");
}

/** shownWhere is where a location or one of its sections lies, as the person
 *  reads it: a folder on the computer as the computer writes it in the
 *  desktop app, anything else as the server names it. */
export function shownWhere(where: string, backend: string, desktop: boolean): string {
  return desktop && backend === "local" ? hostPath("", where) : where;
}

/** The domains that keep backups at the location, each once, in the order the
 *  server lists their sections. */
export function sectionDomains(location: StorageLocation): OffsiteDomain[] {
  return [...new Set(location.sections.map((section) => section.domain))];
}

/** Which sections keep backups at a location, as one line. A section that is
 *  switched off there does not count, and one whose only part there is an own
 *  folder that takes no new backups reads as off. */
export function usedByText(t: T, lang: string, location: StorageLocation): string {
  const inUse = location.sections.filter((section) => section.enabled);
  const domains = [...new Set(inUse.map((section) => section.domain))].map((domain) => {
    const label = t(DOMAIN_LABEL[domain]);
    const off = inUse.every((section) => section.domain !== domain || section.off);
    return off ? t("placement.off").replace("{name}", () => label) : label;
  });
  return domains.length > 0 ? t("dest.usedBy").replace("{domains}", () => formatList(lang, domains)) : t("dest.unused");
}

export function keepCounts(keep: RetentionKeep): KeepCounts {
  return [keep.keepLast, keep.keepDaily, keep.keepWeekly, keep.keepMonthly, keep.keepYearly];
}

export function retentionKeep(counts: KeepCounts): RetentionKeep {
  const [keepLast, keepDaily, keepWeekly, keepMonthly, keepYearly] = counts;
  return { keepLast, keepDaily, keepWeekly, keepMonthly, keepYearly };
}

/** A target's direct repository carries the target's settings, so the home it
 *  is says nothing its copy does not. */
function mirrorsCopy(section: StorageLocationSection): boolean {
  return section.use === "home" && !!section.targetId;
}

/** The sections that hold `setting` themselves instead of taking the
 *  location's value. */
export function deviating(location: StorageLocation, setting: FollowedSetting): StorageLocationSection[] {
  return location.sections.filter((section) => section.own.includes(setting) && !mirrorsCopy(section));
}

/** canFollow reports whether the server gives a section its location's value
 *  for `setting` back, or for everything it holds itself when no setting is
 *  named. A target made from a destination can follow it. The copy a domain's
 *  off-site settings describe follows only for retention, since those settings
 *  rewrite the rest on every save. A domain with a local rule of its own goes
 *  back to the shared one, or to the rule of the location its own folder lies
 *  in. */
export function canFollow(location: StorageLocation, section: StorageLocationSection, setting?: FollowedSetting): boolean {
  if (location.object === "destination") {
    if (isOwnFolder(section)) return !setting || setting === "retention";
    return section.use === "copy" && !!section.targetId && (!section.primary || setting === "retention");
  }
  return (location.object === "path" || location.object === "repo") && section.use === "home";
}

export type Fill =
  | { state: "measured"; share: number; weeks?: number; warn: boolean }
  /** The backend reports no room at all. */
  | { state: "unsupported" }
  /** Nobody has asked the remote yet. */
  | { state: "unmeasured" };

/** fillOf reads how full a location is. `weeks` is the forecast in whole
 *  weeks, capped one past FORECAST_CAP_WEEKS for "more than a year". */
export function fillOf(capacity: StorageLocationCapacity): Fill {
  const { usedBytes, totalBytes, weeksToFull } = capacity;
  if (usedBytes === undefined || !totalBytes) {
    return { state: capacity.unsupported ? "unsupported" : "unmeasured" };
  }
  const share = Math.min(1, Math.max(0, usedBytes / totalBytes));
  if (weeksToFull === undefined) return { state: "measured", share, warn: false };
  const weeks = weeksToFull > FORECAST_CAP_WEEKS ? FORECAST_CAP_WEEKS + 1 : Math.max(1, Math.round(weeksToFull));
  return { state: "measured", share, weeks, warn: weeksToFull < FORECAST_WARN_WEEKS };
}

export interface Space {
  used: number;
  free: number;
  total: number;
  /** The used part of the whole, from 0 to 1. */
  share: number;
}

/** spaceOf reads the used and free room of a measured volume, or null where
 *  the size of the place is not known. */
export function spaceOf({ usedBytes, totalBytes, freeBytes }: StorageLocationCapacity): Space | null {
  if (usedBytes === undefined || !totalBytes) return null;
  const free = Math.max(0, freeBytes ?? totalBytes - usedBytes);
  return { used: usedBytes, free, total: totalBytes, share: Math.min(1, Math.max(0, usedBytes / totalBytes)) };
}

/** How much a location holds: what is used of its volume where that was
 *  measured, else what its repositories held at their last sample. */
export function amountText(t: T, capacity: StorageLocationCapacity): string {
  const { usedBytes, totalBytes, storedBytes } = capacity;
  if (usedBytes !== undefined && totalBytes) {
    return t("storage.usedOf").replace("{used}", humanBytes(usedBytes)).replace("{total}", humanBytes(totalBytes));
  }
  return storedBytes === undefined ? "" : humanBytes(storedBytes);
}

/** The rclone remote an address like rclone:name:folder goes through. */
export function rcloneRemote(where: string): string | null {
  const match = /^rclone:([^:]+):/.exec(where.trim());
  return match ? match[1] : null;
}

/** Which kind of stored credentials a backend signs in with. Every other
 *  backend keeps its login in the rclone.conf or uses an SSH key. */
export function credentialKind(backend: string): "s3" | "rest" | null {
  return backend === "s3" || backend === "rest" ? backend : null;
}
