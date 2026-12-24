// The one ordered list of the app's navigation. The sidebar and the phone's
// bottom bar are filters of it, so the two cannot name, order or draw a
// destination differently.
//
// The list carries data and no colour. A rainbow position is an entry's rank
// among the entries a surface shows, so each surface counts its rows as it
// renders them. A position stored here would stay put when an entry is hidden,
// and the rows after it would leave a gap in the palette.
//
// Settings and pins come in as arguments and nothing is fetched, so chrome
// built on the list renders together with the layout. For the same reason the
// module imports types and glyphs only and spells its routes out: the API
// client stays out of everything that merely draws the navigation.
import type { ComponentType } from "react";
import type { Settings } from "./api";
import type { TranslationKey } from "./i18n";
import type { NavPins } from "./navPins";
import { IconArchive } from "../components/glyphs";
import {
  IconTabApps,
  IconAnomalies,
  IconDashboard,
  IconFileImage,
  IconFleet,
  IconGear,
  IconTabRecovery,
  IconTabStorage,
} from "../components/navGlyphs";

/** The figures an entry can carry beside its name: what needs the person, and
 *  the open findings. */
export type NavCountKind = "attention" | "anomalies";

export interface NavDestination {
  to: string;
  labelKey: TranslationKey;
  icon: ComponentType;
  count?: NavCountKind;
  sidebar: boolean;
  /** Stands at the foot of the sidebar, below sign out, instead of in its list. */
  footer: boolean;
  /** A slot of the phone's bottom bar, which holds four at most. A phone opens
   *  everything else from Settings. */
  bar: boolean;
  /** Pages outside the destination's own path that still belong to it. */
  under?: string[];
}

/** The device a navigation is for: a server (false), the desktop app (true) or
 *  a phone. */
export type NavHost = boolean | "android";

/**
 * The whole navigation in sidebar order. A gate only flips flags and never
 * removes an entry, so every surface filters the same list and the order
 * between any two entries is the same everywhere.
 */
export function destinations(settings: Settings | null, pins: NavPins, host: NavHost = false): NavDestination[] {
  if (host === "android") return ANDROID;
  if (host) return DESKTOP;
  // Detection is a switch, not a place, so its entry goes when it is off.
  const detection = settings?.anomalyEnabled ?? false;
  return [
    { to: "/dashboard", labelKey: "nav.overview", icon: IconDashboard, count: "attention", sidebar: true, footer: false, bar: true },
    { to: "/anomalies", labelKey: "nav.anomalies", icon: IconAnomalies, count: "anomalies", sidebar: detection, footer: false, bar: false },
    { to: "/backups", labelKey: "backups.title", icon: IconArchive, sidebar: true, footer: false, bar: true },
    { to: "/restore", labelKey: "nav.restore", icon: IconTabRecovery, sidebar: true, footer: false, bar: true },
    // The Settings pages that can be pinned to the sidebar.
    { to: "/storage", labelKey: "storage.title", icon: IconTabStorage, sidebar: pins.storage, footer: false, bar: true },
    { to: "/instances", labelKey: "instances.title", icon: IconFleet, sidebar: pins.instances, footer: false, bar: false },
    { to: "/snapshots", labelKey: "hostSnap.title", icon: IconFileImage, sidebar: pins.snapshots, footer: false, bar: false },
    { to: "/settings", labelKey: "nav.settings", icon: IconGear, sidebar: true, footer: true, bar: false },
  ];
}

/** The desktop app's navigation: what the one computer backs up, bringing it
 *  back, where the backups go, the instances it belongs to, and settings.
 *  Each backup carries its own schedule, so there is no page for it. */
const DESKTOP: NavDestination[] = [
  { to: "/backups", labelKey: "desktop.navBackup", icon: IconArchive, sidebar: true, footer: false, bar: true, under: ["/disks/sets", "/disks/rescue"] },
  { to: "/restore", labelKey: "nav.restore", icon: IconTabRecovery, sidebar: true, footer: false, bar: true, under: ["/disks/restore"] },
  { to: "/storage", labelKey: "storage.title", icon: IconTabStorage, sidebar: true, footer: false, bar: true },
  { to: "/instances", labelKey: "instances.title", icon: IconFleet, sidebar: true, footer: false, bar: true },
  { to: "/settings", labelKey: "nav.settings", icon: IconGear, sidebar: true, footer: true, bar: false },
];

/** The phone's navigation: its folders, its apps, bringing them back, where
 *  the backups go, and settings. */
const ANDROID: NavDestination[] = [
  { to: "/backups", labelKey: "desktop.navBackup", icon: IconArchive, sidebar: true, footer: false, bar: true },
  { to: "/apps", labelKey: "android.nav.apps", icon: IconTabApps, sidebar: true, footer: false, bar: true, under: ["/apps/templates"] },
  { to: "/restore", labelKey: "nav.restore", icon: IconTabRecovery, sidebar: true, footer: false, bar: true },
  { to: "/storage", labelKey: "storage.title", icon: IconTabStorage, sidebar: true, footer: false, bar: true },
  { to: "/settings", labelKey: "nav.settings", icon: IconGear, sidebar: true, footer: true, bar: false },
];

export function sidebarDestinations(settings: Settings | null, pins: NavPins, host: NavHost = false): NavDestination[] {
  return destinations(settings, pins, host).filter((d) => d.sidebar);
}

const NO_PINS: NavPins = { storage: false, instances: false, snapshots: false };

/** barDestinations are the bar's slots, the same whatever is pinned or switched on. */
export function barDestinations(host: NavHost = false): NavDestination[] {
  return destinations(null, NO_PINS, host).filter((d) => d.bar);
}

/** onDestination reports whether a path is the destination or a page below it,
 *  which is how a link to it decides that it is the current one. The welcome
 *  page of a new install stands in for the overview. */
export function onDestination(pathname: string, d: NavDestination): boolean {
  if (pathname === "/welcome") return d.to === "/dashboard";
  return [d.to, ...(d.under ?? [])].some((root) => pathname === root || pathname.startsWith(`${root}/`));
}
