// The navigation registry's data contract: one ordered list, gates that flip
// flags without removing entries, the sidebar and the bar as filters of it, and
// no colour anywhere in it.
import { describe, expect, it } from "vitest";
import type { Settings } from "./api";
import { ENTRY_LIST_PATH } from "./backupEntry";
import { en } from "./i18n";
import {
  barDestinations,
  destinations,
  onDestination,
  sidebarDestinations,
  type NavDestination,
} from "./navModel";
import type { NavPins } from "./navPins";

// The registry reads one settings field. The pins decide the other two gates.
const DETECTION_OFF = { anomalyEnabled: false } as Settings;
const DETECTION_ON = { anomalyEnabled: true } as Settings;
const UNPINNED: NavPins = { storage: false, instances: false, snapshots: false };
const PINNED: NavPins = { storage: true, instances: true, snapshots: true };

const ORDER = ["/dashboard", "/anomalies", "/backups", "/restore", "/storage", "/instances", "/snapshots", "/settings"];
const BAR = ["/dashboard", "/backups", "/restore", "/storage"];

const routes = (list: NavDestination[]) => list.map((d) => d.to);

describe("destinations, the one ordered registry", () => {
  it("holds every entry in sidebar order, all of them shown with every gate open", () => {
    const all = destinations(DETECTION_ON, PINNED);
    expect(routes(all)).toEqual(ORDER);
    expect(all.every((d) => d.sidebar)).toBe(true);
  });

  it("sends Backups to the list of entries", () => {
    const backups = destinations(null, PINNED).find((d) => d.labelKey === "backups.title");
    expect(backups?.to).toBe(ENTRY_LIST_PATH);
  });

  it("names every route once", () => {
    const all = routes(destinations(DETECTION_ON, PINNED));
    expect(new Set(all).size).toBe(all.length);
  });

  it("hands out the full list with every gate closed, with only the flags changed", () => {
    const all = destinations(DETECTION_OFF, UNPINNED);
    expect(routes(all)).toEqual(ORDER);
    expect(routes(all.filter((d) => d.sidebar))).toEqual(["/dashboard", "/backups", "/restore", "/settings"]);
  });

  it("treats settings that have not loaded as detection off", () => {
    expect(destinations(null, UNPINNED)).toEqual(destinations(DETECTION_OFF, UNPINNED));
  });

  it("labels every entry with a key the English table defines", () => {
    for (const d of destinations(DETECTION_ON, PINNED)) {
      expect(en[d.labelKey], `${d.to} carries the label key "${d.labelKey}"`).toBeDefined();
    }
  });

  it("reads Overview, Anomalies, Backups, Restore, Storage locations, Instances, Snapshots, Settings in English", () => {
    const labels = destinations(DETECTION_ON, PINNED).map((d) => en[d.labelKey]);
    expect(labels).toEqual(["Overview", "Anomalies", "Backups", "Restore", "Storage locations", "Instances", "Snapshots", "Settings"]);
  });

  it("puts only Settings at the foot of the sidebar, as the last entry", () => {
    const all = destinations(DETECTION_ON, PINNED);
    expect(routes(all.filter((d) => d.footer))).toEqual(["/settings"]);
    expect(all[all.length - 1].footer).toBe(true);
  });

  it("gives Overview the count of what needs the person and Anomalies the open findings", () => {
    const counted = destinations(DETECTION_ON, PINNED)
      .filter((d) => d.count)
      .map((d) => [d.to, d.count]);
    expect(counted).toEqual([
      ["/dashboard", "attention"],
      ["/anomalies", "anomalies"],
    ]);
  });
});

// A gate that moved a second entry would shift that entry's rank, and with it
// the colour of every row behind it.
describe("each gate flips exactly its own entry", () => {
  const closed = destinations(DETECTION_OFF, UNPINNED);

  function changed(after: NavDestination[]): string[] {
    expect(routes(after)).toEqual(routes(closed));
    return routes(after.filter((d, i) => d.sidebar !== closed[i].sidebar));
  }

  it("detection shows Anomalies in the sidebar", () => {
    const after = destinations(DETECTION_ON, UNPINNED);
    expect(changed(after)).toEqual(["/anomalies"]);
  });

  it("pinning the storage locations shows them in the sidebar", () => {
    const after = destinations(DETECTION_OFF, { ...UNPINNED, storage: true });
    expect(changed(after)).toEqual(["/storage"]);
  });

  it("pinning Instances shows them in the sidebar", () => {
    const after = destinations(DETECTION_OFF, { ...UNPINNED, instances: true });
    expect(changed(after)).toEqual(["/instances"]);
  });

  it("pinning Snapshots shows them in the sidebar", () => {
    const after = destinations(DETECTION_OFF, { ...UNPINNED, snapshots: true });
    expect(changed(after)).toEqual(["/snapshots"]);
  });
});

describe("sidebarDestinations, the rail's rows", () => {
  it("is the registry filtered to the entries the sidebar shows", () => {
    expect(routes(sidebarDestinations(DETECTION_ON, PINNED))).toEqual(ORDER);
    expect(routes(sidebarDestinations(DETECTION_ON, UNPINNED))).toEqual([
      "/dashboard",
      "/anomalies",
      "/backups",
      "/restore",
      "/settings",
    ]);
    expect(routes(sidebarDestinations(DETECTION_OFF, { storage: true, instances: false, snapshots: false }))).toEqual([
      "/dashboard",
      "/backups",
      "/restore",
      "/storage",
      "/settings",
    ]);
  });
});

describe("barDestinations, the bottom bar's slots", () => {
  it("is Overview, Backups, Restore and Storage locations on a server, in sidebar order", () => {
    expect(routes(barDestinations())).toEqual(BAR);
  });

  it.each([[true], ["android"]] as const)("holds four at most and never Settings on the host %s", (host) => {
    const bar = routes(barDestinations(host));
    expect(bar.length).toBeGreaterThan(1);
    expect(bar.length).toBeLessThanOrEqual(4);
    expect(bar).not.toContain("/settings");
    expect(bar).toEqual(routes(destinations(null, PINNED, host)).filter((to) => bar.includes(to)));
  });
});

describe("registry shape", () => {
  it("carries no hue or colour field, because a colour follows the rank a surface renders", () => {
    for (const d of destinations(DETECTION_ON, PINNED)) {
      const hueish = Object.keys(d).filter((k) => /hue|colou?r/i.test(k));
      expect(hueish, `${d.to} carries colour data: ${hueish.join(", ")}`).toEqual([]);
    }
  });

  it("gives every entry a glyph component", () => {
    for (const d of destinations(DETECTION_ON, PINNED)) {
      expect(typeof d.icon, `${d.to} has no glyph`).toBe("function");
    }
  });
});

describe("onDestination", () => {
  const storage = destinations(null, PINNED).find((d) => d.to === "/storage")!;

  it("holds for the destination and the pages below it", () => {
    expect(onDestination("/storage", storage)).toBe(true);
    expect(onDestination("/storage/local", storage)).toBe(true);
  });

  it("does not hold for a route that merely starts with the same letters", () => {
    expect(onDestination("/storages", storage)).toBe(false);
    expect(onDestination("/settings/storage", storage)).toBe(false);
  });

  it("counts the welcome page of a new install as the overview", () => {
    const overview = destinations(null, PINNED).find((d) => d.to === "/dashboard")!;
    expect(onDestination("/welcome", overview)).toBe(true);
    expect(onDestination("/welcome", storage)).toBe(false);
  });

  it("gives the desktop app's disk pages to the backups and to the restore", () => {
    const desktop = destinations(null, PINNED, true);
    const owner = (path: string) => desktop.filter((d) => onDestination(path, d)).map((d) => d.to);
    expect(owner("/disks/sets/system")).toEqual(["/backups"]);
    expect(owner("/disks/rescue")).toEqual(["/backups"]);
    expect(owner("/disks/restore")).toEqual(["/restore"]);
  });
});
