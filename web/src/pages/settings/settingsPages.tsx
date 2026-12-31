import { useEffect, useState, type ReactNode } from "react";
import type { TranslationKey } from "../../lib/i18n";
import {
  IconFileImage,
  IconFleet,
  IconLive,
  IconNotifications,
  IconSchedules,
  IconTabApps,
  IconTabGeneral,
  IconTabIntegrity,
  IconTabLook,
  IconTabRecovery,
  IconTabSecurity,
  IconTabStorage,
  IconTabSystem,
} from "../../components/navGlyphs";
import { IconInfo, IconLink } from "../../components/glyphs";
import { ADOPTED_EVENT, save as saveDisplayPrefs } from "../../lib/displayPrefs";

// Each Settings page lives at /settings/<id>. The ids are part of bookmarks
// and support answers, so a page that is renamed keeps its id.
export type SettingsPageId =
  | "general"
  | "look"
  | "schedules"
  | "storage"
  | "restore"
  | "notifications"
  | "integrity"
  | "security"
  | "instances"
  | "snapshots"
  | "pairing"
  | "integrations"
  | "apps"
  | "system"
  | "info";

/** The group a page stands in, under its title in the list without cards. */
export type TileGroup = "app" | "backup" | "access" | "about";

export interface SettingsPageDef {
  id: SettingsPageId;
  label: TranslationKey;
  icon: ReactNode;
  group: TileGroup;
  /** The tile's name in the desktop app, where the page holds something else. */
  desktopLabel?: TranslationKey;
}

/** The default order of the tiles, group by group. A reader can drag them
 *  into their own. */
export const SETTINGS_PAGES: SettingsPageDef[] = [
  { id: "general", label: "settings.tab.general", icon: <IconTabGeneral />, group: "app" },
  { id: "look", label: "settings.tab.look", icon: <IconTabLook />, group: "app" },
  { id: "notifications", label: "settings.tab.notifications", icon: <IconNotifications />, group: "app" },
  { id: "schedules", label: "settings.schedule", icon: <IconSchedules />, group: "backup" },
  { id: "storage", label: "storage.title", icon: <IconTabStorage />, group: "backup" },
  { id: "restore", label: "activityLog.typeRestore", icon: <IconTabRecovery />, group: "backup" },
  { id: "integrity", label: "activityLog.typeVerify", icon: <IconTabIntegrity />, group: "backup" },
  { id: "snapshots", label: "hostSnap.title", icon: <IconFileImage />, group: "backup" },
  { id: "instances", label: "instances.title", icon: <IconFleet />, group: "backup" },
  { id: "security", label: "settings.tab.security", icon: <IconTabSecurity />, group: "access" },
  { id: "pairing", label: "pairing.title", icon: <IconLink />, group: "access" },
  { id: "integrations", label: "settings.tab.integrations", icon: <IconLive />, group: "access" },
  { id: "apps", label: "settings.tab.apps", icon: <IconTabApps />, group: "access" },
  { id: "system", label: "settings.tab.system", icon: <IconTabSystem />, group: "about" },
  { id: "info", label: "activityLog.glyphInfo", icon: <IconInfo />, group: "about" },
];

// The pages the desktop app leaves out, as they serve a server: its sections,
// the plans of those sections, which the desktop app keeps at each backup,
// host snapshots, the connections to other programs and apps, and the
// settings of a server's instances.
const NOT_ON_DESKTOP = new Set<SettingsPageId>(["general", "schedules", "snapshots", "integrations", "apps", "instances"]);

/** hasPage tells whether the settings page at path is there, which every other
 *  path is too. */
export function hasPage(path: string, desktop: boolean): boolean {
  return !desktop || ![...NOT_ON_DESKTOP].some((id) => path === `/settings/${id}`);
}

/** shownPages are the pages Settings offers, all of them on a server. In the
 *  desktop app a page that holds something else there carries its own name. */
export function shownPages<P extends SettingsPageDef>(pages: readonly P[], desktop: boolean): P[] {
  if (!desktop) return [...pages];
  return pages.filter((p) => !NOT_ON_DESKTOP.has(p.id)).map((p) => (p.desktopLabel ? { ...p, label: p.desktopLabel } : p));
}

export const GROUP_TITLE: Record<TileGroup, TranslationKey> = {
  app: "settings.group.app",
  backup: "settings.group.backup",
  access: "settings.group.access",
  about: "settings.group.about",
};

/** groupTiles puts the pages in their groups, each group once where its first
 *  page comes and its pages in their order. */
export function groupTiles(pages: readonly SettingsPageDef[]): { group: TileGroup; pages: SettingsPageDef[] }[] {
  const groups = new Map<TileGroup, SettingsPageDef[]>();
  for (const page of pages) groups.set(page.group, [...(groups.get(page.group) ?? []), page]);
  return [...groups].map(([group, pages]) => ({ group, pages }));
}

const FALLBACK_PAGE: SettingsPageId = "general";

export function isSettingsPage(id: string | undefined): id is SettingsPageId {
  return SETTINGS_PAGES.some((p) => p.id === id);
}

/** A page that was dissolved, and the name its tile carried. */
export interface FormerPage {
  label: TranslationKey;
  /** Where its cards went, as a page id with an optional #anchor. */
  to: string;
}

/**
 * The pages earlier versions had and where their cards live. Their addresses
 * still open the right page, and the search finds them by their old names.
 */
export const FORMER_PAGES: Record<string, FormerPage> = {
  retention: { label: "settings.tab.retention", to: "storage#retention" },
  offsite: { label: "settings.tab.offsite", to: "storage#offsite" },
  cloud: { label: "settings.tab.cloud", to: "storage#cloud" },
  containers: { label: "nav.containers", to: "schedules#order" },
};

/** The names of pages that kept their id and changed their tile's name. */
export const FORMER_NAMES: { label: TranslationKey; page: SettingsPageId }[] = [
  { label: "settings.tab.storage", page: "storage" },
  { label: "settings.tab.schedules", page: "schedules" },
  { label: "settings.tab.integrity", page: "integrity" },
];

/**
 * Where the hashes of the tabbed Settings page lead: a tab to its page, a card
 * to the page holding it plus its anchor. Links in release notes, issue
 * answers and older builds still carry them.
 */
export const LEGACY_HASH: Record<string, string> = {
  general: "general",
  look: "look",
  storage: "storage",
  schedules: "schedules",
  offsite: FORMER_PAGES.offsite.to,
  notifications: "notifications",
  integrity: "integrity",
  system: "system",
  anomalies: "integrity#anomalies",
  pairing: "pairing",
};

/**
 * redirectFor says where an address that names no page of its own leads, as a
 * page id with an optional #anchor, and null for one that stays: a page, or
 * /settings alone, which is the list of pages. /settings with an old hash
 * opens the card the hash names. A dissolved page leads to where its cards
 * went.
 */
export function redirectFor(param: string | undefined, hash: string): string | null {
  if (isSettingsPage(param)) return null;
  if (param === undefined) return LEGACY_HASH[hash.replace(/^#/, "")] ?? null;
  return FORMER_PAGES[param]?.to ?? FALLBACK_PAGE;
}

/** orderPages lays the pages out in the reader's saved order. A page the saved
 *  order does not know yet goes after the ones it does, in its default place.
 *  Info stays the last tile wherever the saved order put it. */
export function orderPages(saved: readonly string[]): SettingsPageDef[] {
  const known = saved.filter(isSettingsPage);
  const rank = (id: SettingsPageId) => {
    if (id === "info") return Number.MAX_SAFE_INTEGER;
    const at = known.indexOf(id);
    return at === -1 ? known.length + SETTINGS_PAGES.findIndex((p) => p.id === id) : at;
  };
  return [...SETTINGS_PAGES].sort((a, b) => rank(a.id) - rank(b.id));
}

/** afterLook puts what is not a page of its own behind Appearance, and leaves a group without it alone. */
export function afterLook<T extends { id: string }>(rows: readonly T[], extra: readonly T[]): T[] {
  return rows.flatMap((row) => (row.id === "look" ? [row, ...extra] : [row]));
}

const ORDER_KEY = "bombvault.settingsOrder";
const ORDER_EVENT = "bv:settings-order";
const LAST_KEY = "bombvault.settingsPage";

export function readOrder(): string[] {
  try {
    const raw = localStorage.getItem(ORDER_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed) ? parsed.filter((v): v is string => typeof v === "string") : [];
  } catch {
    return [];
  }
}

export function writeOrder(ids: string[]): void {
  window.dispatchEvent(new CustomEvent(ORDER_EVENT, { detail: ids }));
  try {
    localStorage.setItem(ORDER_KEY, JSON.stringify(ids));
  } catch {
    // Without storage the order lasts until the page reloads.
    return;
  }
  saveDisplayPrefs();
}

/** useSettingsOrder is the saved order of the tiles, kept in step with a
 *  tile moved by hand and with the row that resets it. */
export function useSettingsOrder(): string[] {
  const [order, setOrder] = useState(readOrder);
  useEffect(() => {
    const changed = (e: Event) => setOrder((e as CustomEvent<string[]>).detail);
    const adopted = () => setOrder(readOrder());
    window.addEventListener(ORDER_EVENT, changed);
    window.addEventListener(ADOPTED_EVENT, adopted);
    return () => {
      window.removeEventListener(ORDER_EVENT, changed);
      window.removeEventListener(ADOPTED_EVENT, adopted);
    };
  }, []);
  return order;
}

export function readLastPage(): SettingsPageId {
  try {
    const last = localStorage.getItem(LAST_KEY) ?? undefined;
    return isSettingsPage(last) ? last : FALLBACK_PAGE;
  } catch {
    return FALLBACK_PAGE;
  }
}

export function writeLastPage(id: SettingsPageId): void {
  try {
    localStorage.setItem(LAST_KEY, id);
  } catch {
    // Without storage /settings opens General.
  }
}
