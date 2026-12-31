// The list of what is new names elements, links, rows and tabs by words the
// pages carry in their markup. This reads the sources to hold both sides
// together: a renamed mark leaves a dot that never shows, and nothing fails.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { ENTRY_TABS } from "./entry";
import { en } from "./i18n";
import { destinations } from "./navModel";
import { CHANGES, placed, RELEASES } from "./whatsNew";
import { newer } from "./whatsNewStore";

const SRC = join(dirname(fileURLToPath(import.meta.url)), "..");
const NOTES = join(SRC, "..", "..", ".github", "release-notes");
const PLACED = CHANGES.filter(placed);

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return sources(path);
    return /\.tsx?$/.test(name) && !/\.test\.tsx?$/.test(name) ? [path] : [];
  });
}

const CODE = sources(SRC).map((path) => readFileSync(path, "utf8"));
const found = (pattern: RegExp) => new Set(CODE.flatMap((source) => [...source.matchAll(pattern)].map((m) => m[1])));

// A card takes its mark as a prop, and a group of cards one such prop per
// card, such as flowNewId; an entry of a column has it among its attributes, and every
// other element takes the attribute.
const MARKED = found(/(?:data-new=|"data-new": |[nN]ewId(?:=|: ))"([^"$]+)"/g);
// A way that only some rows carry is written as a condition, and every
// string in it is a way.
const WAYS = new Set(
  [...found(/(?:data-new-way=|"data-new-way": )("[^"$]+"|\{[^}]*\}|[^,{}"]+"[^"$]+"[^,}]*)/g)].flatMap((attr) => [...attr.matchAll(/"([^"$]+)"/g)].flatMap((m) => m[1].split(" ")))
);
// A link on the way is written with the path it leads to.
const LINKED = found(/\bto[=:]\s*\{?[`"](\/[^`"$]*)[`"]/g);
// A window's strip of tabs names them where it lists them.
const WINDOW_TABS = found(/\{ id: "(\w+)", label: t\("[\w.]+"\), icon:/g);
const SETTINGS_PAGES = found(/\{ id: "(\w+)", label: "[\w.]+", icon:/g);
const TILE_NAMES = new Map(CODE.flatMap((source) => [...source.matchAll(/\{ id: "(\w+)", label: "([\w.]+)", icon:/g)].map((m) => [m[1], m[2]])));

describe("what is new", () => {
  it("names each release once, newest first", () => {
    const versions = RELEASES.map((release) => release.version);
    for (const version of versions) expect(version).toMatch(/^\d+\.\d+\.\d+$/);
    expect(versions.every((version, i) => i === 0 || newer(versions[i - 1], version))).toBe(true);
  });

  it("names a settings page like its tile", () => {
    for (const change of PLACED) {
      const tile = TILE_NAMES.get(/^\/settings\/(\w+)/.exec(change.page)?.[1] ?? "");
      if (tile) expect(change.where, change.id).toContain(tile);
    }
  });

  // Every release from 10.1.0 on gets a dot for each new feature its notes
  // list under Added.
  it("gives every feature a release adds a change of its own", () => {
    const short: string[] = [];
    for (const name of readdirSync(NOTES)) {
      const version = /^v(\d+\.\d+\.\d+)\.md$/.exec(name)?.[1];
      if (!version || newer("10.1.0", version)) continue;
      const added = /^## .*Added\s*\n([\s\S]*?)(?=^## |(?![\s\S]))/m.exec(readFileSync(join(NOTES, name), "utf8"))?.[1] ?? "";
      const features = added.split("\n").filter((l) => l.startsWith("- ")).length;
      const changes = CHANGES.filter((change) => change.since === version).length;
      if (changes < features) short.push(`${version}: ${features} added, ${changes} listed`);
    }
    expect(short).toEqual([]);
  });

  it("marks every change with a page on an element that page really carries", () => {
    const missing = PLACED.map((change) => change.id).filter((id) => !MARKED.has(id));
    expect(missing).toEqual([]);
  });

  it("leaves no mark in a page that no change stands behind", () => {
    const known = new Set(PLACED.map((change) => change.id));
    expect([...MARKED].filter((id) => !known.has(id))).toEqual([]);
  });

  it("gives every change an id of its own", () => {
    const ids = CHANGES.map((change) => change.id);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("leads to every change over links, rows and tabs that exist", () => {
    const rail = new Set(destinations(null, { storage: true, instances: true }).map((d) => d.to));
    const reachable = (path: string) =>
      rail.has(path) || LINKED.has(path) || (path.startsWith("/settings/") && SETTINGS_PAGES.has(path.slice("/settings/".length)));
    const broken: string[] = [];
    for (const change of PLACED) {
      expect(change.way.length, change.id).toBeGreaterThan(0);
      for (const step of change.way) {
        if (typeof step !== "string") {
          if (!WAYS.has(step.within) || !((ENTRY_TABS as readonly string[]).includes(step.tab) || WINDOW_TABS.has(step.tab))) broken.push(`${change.id}: tab ${step.tab} in ${step.within}`);
        } else if (step.startsWith("/")) {
          if (!reachable(step)) broken.push(`${change.id}: ${step}`);
        } else if (!WAYS.has(step)) {
          broken.push(`${change.id}: ${step}`);
        }
      }
    }
    expect(broken).toEqual([]);
  });

  it("leads a change on the Replica card to a ZFS entry with a replica and its Settings tab", () => {
    const card = readFileSync(join(SRC, "components", "zfs", "replica", "ReplicaCard.tsx"), "utf8");
    const onCard = [...card.matchAll(/(?:data-new|newId)="([^"$]+)"/g)].map((m) => m[1]);
    expect(onCard).toContain("zfs-replica-source-keep");
    for (const id of onCard) {
      expect(PLACED.find((change) => change.id === id)?.way, id).toEqual(["/backups", "zfs-replica", { within: "entry-tabs", tab: "settings" }]);
    }
  });

  it("leads a change on the card for a busy app to a container and its Settings tab", () => {
    const card = readFileSync(join(SRC, "components", "containers", "DeferralCard.tsx"), "utf8");
    const onCard = [...card.matchAll(/(?:data-new|newId)="([^"$]+)"/g)].map((m) => m[1]);
    expect(onCard).toEqual(["deferral-preset", "deferral-net", "deferral-retry"]);
    for (const id of onCard) {
      expect(PLACED.find((change) => change.id === id)?.way, id).toEqual(["/backups", "container", { within: "entry-tabs", tab: "settings" }]);
    }
  });

  it("leads the system junk over Add and the choice of a folder into the folder form", () => {
    expect(PLACED.find((change) => change.id === "files-junk")?.way).toEqual(["/backups", "add-entry", "add-folder"]);
  });

  it("leads Simultaneous connections only over the rows of locations that have the setting", () => {
    expect(PLACED.find((change) => change.id === "location-connections")?.way).toEqual(["/settings", "/settings/storage", "/storage", "network"]);
  });

  it("leads Replicate now to a ZFS entry with a replica", () => {
    expect(PLACED.find((change) => change.id === "zfs-replicate-now")?.way).toEqual(["/backups", "zfs-replica"]);
  });

  it("starts every way in the navigation", () => {
    const rail = new Set(destinations(null, { storage: true, instances: true }).map((d) => d.to));
    expect(PLACED.filter((change) => !rail.has(change.way[0] as string)).map((change) => change.id)).toEqual([]);
  });

  it("sends the list to an address that names no single entry", () => {
    expect(PLACED.filter((change) => (change.go ?? change.page).includes(":")).map((change) => change.id)).toEqual([]);
  });

  it("says each change in a sentence and names the page of one that has a page", () => {
    for (const change of CHANGES) expect(en[change.text], change.id).toMatch(/\.$/);
    for (const change of PLACED) expect(change.where.length, change.id).toBeGreaterThan(0);
  });
});
