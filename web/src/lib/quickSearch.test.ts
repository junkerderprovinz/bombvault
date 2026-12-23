import { describe, expect, it } from "vitest";
import { de, en, type TranslationKey } from "./i18n";
import type { BackupItem } from "./api";
import { buildQuickItems, searchQuick, withinTypos, type QuickInput } from "./quickSearch";
import { SETTINGS_PAGES } from "../pages/settings/settingsPages";
import { destinations } from "./navModel";

const tEn = (k: TranslationKey) => en[k];
const tDe = (k: TranslationKey) => de[k] ?? en[k];

function item(over: Partial<BackupItem>): BackupItem {
  return { kind: "container", key: "plex", name: "plex", included: true, paused: false, lastBackup: 100, ...over } as BackupItem;
}

function input(over: Partial<QuickInput> = {}): QuickInput {
  return {
    t: tEn,
    lang: "en",
    pages: destinations({ anomalyEnabled: true } as never, { storage: false, instances: false, snapshots: false } as never),
    settingsPages: SETTINGS_PAGES,
    items: [item({}), item({ kind: "vm", key: "win11", name: "Windows 11" }), item({ kind: "config", key: "config", name: "config" })],
    ...over,
  };
}

const labels = (query: string, over?: Partial<QuickInput>, t = tEn) =>
  searchQuick(buildQuickItems(input({ t, ...over })), query).hits.map((h) => h.label);

const entryLabels = (query: string, over?: Partial<QuickInput>) =>
  searchQuick(buildQuickItems(input(over)), query).hits.filter((h) => h.kind === "entry").map((h) => h.label);

describe("withinTypos", () => {
  it("forgives one slip in a word of four or more letters", () => {
    expect(withinTypos("plez", "plex")).toBe(true);
    expect(withinTypos("plxe", "plex")).toBe(true);
    expect(withinTypos("setings", "settings")).toBe(true);
  });
  it("is strict with short words", () => {
    expect(withinTypos("plx", "plex")).toBe(false);
    expect(withinTypos("vn", "vm")).toBe(false);
  });
  it("stays out of unrelated words", () => {
    expect(withinTypos("backup", "restore")).toBe(false);
  });
});

describe("entries", () => {
  it("offers open, back up now and restore for a name", () => {
    expect(entryLabels("plex")).toEqual(["plex: Open", "plex: Back up now", "plex: Restore"]);
  });

  it("narrows to one action when its words are typed too", () => {
    expect(entryLabels("plex restore")).toEqual(["plex: Restore"]);
    expect(entryLabels("plex back")).toEqual(["plex: Back up now"]);
  });

  it("finds a name through a small typo", () => {
    expect(labels("plez")).toContain("plex: Open");
  });

  it("offers no backup for what is gone and no restore for what has none", () => {
    const gone = item({ key: "zzgone", name: "zzgone", installed: false, lastBackup: 0 });
    expect(entryLabels("zzgone", { items: [gone] })).toEqual(["zzgone: Open"]);
  });

  it("offers no backup for a kind that is switched off", () => {
    expect(entryLabels("plex", { items: [item({ kindDisabled: true })] })).toEqual(["plex: Open", "plex: Restore"]);
  });

  it("names the flash drive and the self-backup the way the pages do", () => {
    expect(entryLabels(en["backups.name.config"])).toContain(`${en["backups.name.config"]}: Open`);
  });

  it("leaves out BombVault's own container", () => {
    expect(entryLabels("zzself", { items: [item({ key: "zzself", name: "zzself", self: true })] })).toEqual([]);
  });

  it("sends restore to the entry with its newest backup asked for", () => {
    const hit = searchQuick(buildQuickItems(input()), "plex restore").hits[0];
    expect(hit.target).toEqual({ do: "go", to: "/backups/container/plex?restore=newest" });
  });

  it("starts a backup from the back up now action", () => {
    const hit = searchQuick(buildQuickItems(input()), "plex back up").hits[0];
    expect(hit.target).toMatchObject({ do: "backUp", item: { key: "plex" } });
  });
});

describe("pages and settings", () => {
  it("finds a page by its name", () => {
    const hit = searchQuick(buildQuickItems(input()), "anomalies").hits[0];
    expect(hit.target).toEqual({ do: "go", to: "/anomalies" });
  });

  it("leaves out Anomalies while detection is off", () => {
    const pages = destinations({ anomalyEnabled: false } as never, { storage: false, instances: false, snapshots: false } as never);
    const hits = searchQuick(buildQuickItems(input({ pages })), "anomalies").hits;
    expect(hits.some((h) => h.kind === "page")).toBe(false);
  });

  it("finds settings through the settings search index", () => {
    const hits = searchQuick(buildQuickItems(input()), "encryption").hits;
    expect(hits.some((h) => h.kind === "setting" && h.target.do === "go" && h.target.to.startsWith("/settings/"))).toBe(true);
  });

  it("carries the card and row a setting result marks", () => {
    const hit = searchQuick(buildQuickItems(input()), "encryption").hits.find((h) => h.kind === "setting" && h.target.do === "go" && h.target.jump?.card);
    expect(hit).toBeDefined();
  });

  it("forgives a typo in a settings name", () => {
    expect(searchQuick(buildQuickItems(input()), "notifcations").hits.length).toBeGreaterThan(0);
  });
});

describe("actions and languages", () => {
  it("offers a full backup and the recovery kit", () => {
    expect(labels("back up everything")).toContain(en["overview.pass.title"]);
    const kit = searchQuick(buildQuickItems(input()), "recovery kit").hits.find((h) => h.target.do === "go" && h.target.to.startsWith("/restore"));
    expect(kit?.target).toEqual({ do: "go", to: "/restore?emergency=access&way=kit" });
  });

  it("matches the labels of the chosen language", () => {
    expect(labels("einstellungen", {}, tDe)).toContain(de["nav.settings"]);
    expect(labels("jetzt sichern", {}, tDe)).toContain(`plex: ${de["containers.backupNow"]}`);
  });

  it("ignores accents and case", () => {
    expect(labels("ZEITPLANE", {}, tDe).length).toBeGreaterThan(0);
  });

  it("suggests pages and actions before anything is typed", () => {
    const hits = searchQuick(buildQuickItems(input()), "").hits;
    expect(hits.length).toBeGreaterThan(0);
    expect(hits.every((h) => h.kind === "page" || h.kind === "action")).toBe(true);
  });

  it("caps what it returns and reports the full count", () => {
    const found = searchQuick(buildQuickItems(input()), "e", 5);
    expect(found.hits).toHaveLength(5);
    expect(found.total).toBeGreaterThan(5);
  });
});
