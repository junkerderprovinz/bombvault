import { describe, expect, it } from "vitest";
import { componentText } from "@glimstone/core";
import { de, en } from "../../lib/i18n";
import { buildItems, fold, search } from "./SettingsSearch";
import { SETTINGS_PAGES } from "./settingsPages";

const item = (name: string, prose = "", tier = 2) => ({ foldedName: fold(name), foldedProse: fold(prose), tier, name });

describe("fold", () => {
  it("drops case and accents, so a plain keyboard finds umlauts", () => {
    expect(fold("Zeitpläne")).toBe("zeitplane");
    expect(fold("Größe")).toBe("grosse");
  });
});

describe("search", () => {
  const items = [
    item("Backup CPU"),
    item("Snapshot retention", "How long backups are kept"),
    item("Retention", "", 0),
    item("Off-site retention"),
  ];

  it("finds nothing for an empty query", () => {
    expect(search(items, "  ")).toEqual([]);
  });

  it("wants every word of the query", () => {
    expect(search(items, "snapshot keep").map((h) => h.item.name)).toEqual([]);
    expect(search(items, "snapshot kept").map((h) => h.item.name)).toEqual(["Snapshot retention"]);
  });

  it("ranks a name that starts with the word above one that only contains it", () => {
    expect(search(items, "reten")[0].item.name).toBe("Retention");
  });

  it("ranks every name match above a match in an explanation", () => {
    const prose = search([item("Snapshot retention", "backups are kept"), item("Kept copies")], "kept");
    expect(prose.map((h) => [h.item.name, h.inHint])).toEqual([
      ["Kept copies", false],
      ["Snapshot retention", true],
    ]);
  });
});

describe("the settings index in English", () => {
  const items = buildItems((k) => en[k], SETTINGS_PAGES, "en");
  const where = (query: string) =>
    search(items, query)
      .filter((h) => !h.inHint)
      .map((h) => `${h.item.page}: ${h.item.cardName ?? ""}`);
  const copyCards = (hits: string[]) => hits.filter((h) => h === `storage: ${en["offsite.copies.title"]}`);

  it("leads the yearly rule to the off-site copies", () => {
    const hits = where("keep yearly");
    expect(copyCards(hits)).toHaveLength(1);
    expect(hits.every((h) => h.startsWith("storage: "))).toBe(true);
  });

  it("leads to the list of what is new, a button of the Version card, by its name and by the button inside", () => {
    const named = search(items, "new").filter((h) => !h.inHint && h.item.page === "info");
    expect(named.map((h) => h.item.name)).toContain(en["whatsNew.title"]);
    expect(where("mark all as seen")).toEqual([`info: ${en["about.version"]}`]);
  });

  it("leads compression to the off-site copies", () => {
    const hits = where("compression");
    expect(copyCards(hits)).toHaveLength(1);
  });

  it("finds the preview on the card for how long backups are kept", () => {
    expect(where(en["retentionPreview.title"])).toEqual([`storage: ${en["storage.keep.title"]}`]);
  });

  it("finds a row by the words behind its (i)", () => {
    const hit = search(items, "calendar years").find((h) => h.item.page === "storage");
    expect(hit?.inHint).toBe(true);
    expect(hit?.item.name).toBe(en["settings.retentionYearly"]);
  });

  it("leads the idle limits to the Schedule page", () => {
    const top = search(items, "idle before backup")[0];
    expect(top.item.page).toBe("schedules");
    expect(top.item.name).toBe(en["idle.title"]);
    expect(where("traffic below")).toEqual([`schedules: ${en["idle.title"]}`]);
    expect(where("for at least")).toContain(`schedules: ${en["idle.title"]}`);
  });

  it("leads what stands on the Storage locations page to the row that opens it", () => {
    const row = (query: string) =>
      search(items, query)
        .filter((h) => h.item.page === "storage" && h.item.tier === 1)
        .map((h) => h.item.name);
    for (const query of ["streaming", "media servers", "how long to keep", "add storage location", "rules per section"]) {
      expect(row(query), query).toContain(en["storage.title"]);
    }
  });

  it("finds the idle rows by the words behind their (i)", () => {
    const cpu = search(items, "docker stats").find((h) => h.item.page === "schedules");
    expect(cpu?.inHint).toBe(true);
    expect(cpu?.item.name).toBe(en["unitFields.idleCpu"]);
  });

  it("leads the API tokens, Home Assistant and the mDNS switch to the Integrations page", () => {
    expect(search(items, "api tokens")[0].item.page).toBe("integrations");
    expect(where("token name")).toEqual([`integrations: ${en["api.title"]}`]);
    expect(where("mqtt broker")).toContain(`integrations: ${en["integrations.services"]}`);
    expect(where("buttons start backups")).toEqual([`integrations: ${en["integrations.services"]}`]);
    expect(where("topic prefix")).toEqual([`integrations: ${en["integrations.services"]}`]);
    expect(where("announce on the local network")).toEqual([`integrations: ${en["integrations.services"]}`]);
  });

  it("finds the API, Home Assistant and mDNS rows by the words behind their (i)", () => {
    const header = search(items, "x-api-key").find((h) => h.item.cardName === en["api.title"]);
    expect(header?.inHint).toBe(true);
    expect(header?.item.name).toBe(en["api.addressLabel"]);
    const port = search(items, "8883").find((h) => h.item.page === "integrations");
    expect(port?.item.name).toBe(en["ha.tls"]);
    const local = search(items, "bombvault.local").filter((h) => h.item.page === "integrations");
    expect(local.map((h) => h.item.name)).toContain(en["mdns.enable"]);
  });

  it("leads what moved to the tile that holds it", () => {
    expect(where(en["settings.restoreFolder"])).toEqual([`restore: ${en["tile.restore.folders"]}`]);
    expect(where(en["recovery.title"])).toContain(`restore: ${en["tile.restore.emergency"]}`);
    expect(where(en["settings.registryHost"])).toEqual([`restore: ${en["settings.registriesTitle"]}`]);
    expect(where(en["unitFields.cacheLimit"])).toEqual([`system: ${en["tile.system.performance"]}`]);
    expect(where(componentText("en").autoBackupCard.guarded)).toEqual([`system: ${en["settingsCopies.title"]}`]);
    expect(where(en["settings.restartHealthWait"])).toEqual([`schedules: ${en["schedules.order"]}`]);
    expect(where(en["settings.pruneImageAfterUpdate"])).toEqual([`schedules: ${en["nav.containers"]}`]);
    expect(where(en["settings.dbDumps"])).toEqual([`general: ${en["settings.domains"]}`]);
    expect(search(items, en["settings.offsiteLimits"])[0].item.page).toBe("storage");
    expect(where(en["settings.instanceName"])).toEqual([`pairing: ${en["instances.thisInstance"]}`]);
    expect(where(en["pull.title"])).toContain(`instances: ${en["tile.instances.modules"]}`);
    expect(where(en["tile.info.bugReport"])).toEqual([`info: ${en["tile.info.help"]}`]);
  });

  it("leads every row of the Security page to the card it stands on", () => {
    const { signInSwitch, encryptionCard } = componentText("en");
    for (const row of [en["signin.password"], en["signin.tile.twoFactor.title"], en["signin.tile.passkeys.title"], signInSwitch.label, en["signin.address.label"]])
      expect(where(row), row).toContain(`security: ${signInSwitch.title}`);
    for (const row of [encryptionCard.codes, en["tile.crypt.toggle"], en["recovery.title"]])
      expect(where(row), row).toContain(`security: ${encryptionCard.title}`);
  });

  it("finds a card GlimStone draws by its title in the reader's language", () => {
    const german = buildItems((k) => de[k], SETTINGS_PAGES, "de");
    expect(search(german, "Verschlüsselung")[0].item).toMatchObject({ page: "security", name: componentText("de").encryptionCard.title });
    expect(search(items, "bombvault opens for everyone").map((h) => h.item.name)).toContain(componentText("en").signInSwitch.label);
  });

  it("leads the sign-in screen to the Appearance card, in the reader's language", () => {
    expect(where("sign-in screen")).toEqual([`look: ${en["tile.look.title"]}`]);
    const german = buildItems((k) => de[k], SETTINGS_PAGES, "de");
    expect(search(german, "Anmeldebildschirm")[0].item).toMatchObject({ page: "look", cardName: de["tile.look.title"] });
  });

  it("finds a page by the name its tile carried before, and says where that went", () => {
    const former = (query: string) => search(items, query).find((h) => h.item.former);
    expect(former("off-site")?.item).toMatchObject({ page: "storage", to: "storage#offsite", name: en["settings.tab.offsite"] });
    expect(former("retention")?.item).toMatchObject({ page: "storage", to: "storage#retention" });
    expect(former("cloud access")?.item).toMatchObject({ page: "storage", to: "storage#cloud" });
    expect(former("containers")?.item).toMatchObject({ page: "schedules", to: "schedules#order" });
    expect(former("integrity")?.item.page).toBe("integrity");
    expect(former("schedules")?.item.page).toBe("schedules");
    expect(search(items, "off-site")[0].item.former).toBe(true);
  });
});
