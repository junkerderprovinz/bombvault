// The pictures of the user documentation, each in the dark and the light
// theme, taken from the demo server in demo.ts. They write files and take a
// few minutes, so they are made on request and skipped in the gate:
//
//   node e2e/ensure-binary.mjs
//   DOCS_SHOTS=../docs/assets/screenshots npx playwright test docs-pictures --project=desktop-1280
//
// Pages are found by test id and role, and buttons by their translation key,
// so DOCS_LANG=de renders the same pictures in another language.
import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { dirname, join } from "node:path";

import { settle } from "./entries";
import {
  AWAITING_DECISION,
  CRITICAL,
  FRESH_DOMAINS,
  FRESH_LOCAL,
  INFO,
  WARNING,
  ZFS_APPDATA,
  freshItems,
  night,
  progress,
  stageDemo,
  stageRestores,
  words,
  type Demo,
} from "./demo";
import {
  stageAccessKeys,
  stageDumps,
  stageExcludes,
  stageExport,
  stageFileSearch,
  stageHostSSH,
  stageLostServer,
  stagePools,
  stageSettingsCopies,
  stageSharedRepo,
  stageSignIn,
  stageSnapshotPlans,
  stageToolImport,
} from "./manual";
import { JOINER, NODE, stageNodes } from "./nodes";

const SHOTS = process.env.DOCS_SHOTS;
const LANG = process.env.DOCS_LANG ?? "en";
const t = words(LANG);

const DESKTOP = { width: 1440, height: 900 };
const PHONE = { width: 390, height: 844 };
// High enough for a card or window to show whole where 900 px would cut it off.
const TALL = { width: 1440, height: 1500 };
const THEMES = ["dark", "light"] as const;
type Theme = (typeof THEMES)[number];

/** A part of the page to keep. Tight keeps only what is drawn in it, for a
 *  head that spans the page but fills a corner of it. */
type Part = Locator | { tight: Locator };

/**
 * picture runs one shot in both themes, each in a context of its own so no
 * stored look carries over, and writes <name>-<theme>.png. The shot returns
 * the part of the page to keep, or nothing for the whole viewport.
 */
function picture(
  name: string,
  viewport: { width: number; height: number },
  shot: (page: Page) => Promise<Part | void>,
  demo: Omit<Demo, "theme"> = {},
) {
  test(name, async ({ browser }, testInfo) => {
    test.skip(!SHOTS || testInfo.project.name !== "desktop-1280", "only when a folder for the pictures is named");
    test.setTimeout(120_000);
    for (const theme of THEMES) {
      const page = await open(browser, viewport, theme);
      await stageDemo(page, { ...demo, theme, lang: LANG });
      const part = await shot(page);
      // The pointer would leave a hover or a tooltip on whatever it clicked last.
      await page.mouse.move(0, 0);
      await settle(page);
      // A sheet or window starts to slide a frame after it mounts.
      await page.waitForTimeout(400);
      await settle(page);
      const path = join(SHOTS!, `${name}-${theme}.png`);
      mkdirSync(dirname(path), { recursive: true });
      await page.screenshot({ path, animations: "disabled", clip: part ? await around(part) : undefined });
      await page.context().close();
    }
  });
}

async function open(browser: Browser, viewport: { width: number; height: number }, theme: Theme): Promise<Page> {
  const context = await browser.newContext({ viewport, colorScheme: theme, reducedMotion: "reduce" });
  return context.newPage();
}

/** The box around a part with a margin of the page around it. A card's
 *  heading badge stands above its edge, so the box takes in every element
 *  drawn inside and not just the part's own. */
async function around(part: Part) {
  const tight = "tight" in part;
  const el = tight ? part.tight : part;
  await el.evaluate((node) => node.scrollIntoView({ block: "center" }));
  await settle(el.page());
  const box = await el.evaluate((node, onlyDrawn) => {
    const drawn = [node, ...node.querySelectorAll("*")].filter(
      (e) => !onlyDrawn || e.tagName === "svg" || (e.children.length === 0 && !e.closest("svg") && e.textContent?.trim()),
    );
    // A line of text fills its block, so what it draws is measured by a range.
    const measure = (e: Element) => {
      if (!onlyDrawn || e.tagName === "svg") return e.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(e);
      return range.getBoundingClientRect();
    };
    const rects = drawn.map(measure).filter((r) => r.width > 0 && r.height > 0);
    const own = node.getBoundingClientRect();
    return {
      left: Math.min(...rects.map((r) => r.left)),
      top: Math.min(...rects.map((r) => r.top)),
      right: Math.min(Math.max(...rects.map((r) => r.right)), own.right),
      bottom: Math.max(...rects.map((r) => r.bottom)),
      width: window.innerWidth,
      height: window.innerHeight,
    };
  }, tight);
  const pad = 16;
  const x = Math.max(0, Math.floor(box.left - pad));
  const y = Math.max(0, Math.floor(box.top - pad));
  return { x, y, width: Math.min(box.width, Math.ceil(box.right + pad)) - x, height: Math.min(box.height, Math.ceil(box.bottom + pad)) - y };
}

const card = (page: Page, key: string) => page.locator(`[data-search-card="${t(key)}"]`);
const dialog = (page: Page) => page.getByRole("dialog").last();

async function scrollTo(target: Locator, block: ScrollLogicalPosition = "start"): Promise<void> {
  await target.evaluate((el, at) => el.scrollIntoView({ block: at }), block);
}

// Overview and first start

async function overview(page: Page): Promise<void> {
  await page.goto("/dashboard");
  await page.getByTestId("protection-row").first().waitFor();
  await page.getByTestId("target-row").first().waitFor();
}

picture("overview/home", DESKTOP, overview);

const FIRST_START: Omit<Demo, "theme"> = {
  items: freshItems(),
  runs: [],
  findings: [],
  locations: [FRESH_LOCAL],
  nextAt: night(-1, -60),
  domains: FRESH_DOMAINS,
  settings: {
    filesEnabled: false,
    zfsEnabled: false,
    configEnabled: false,
    everythingSchedule: "off",
    vmsSchedule: "off",
    zfsOffsiteSchedule: "off",
    recoveryKitAck: false,
  },
};

picture(
  "getting-started/welcome",
  DESKTOP,
  async (page) => {
    await page.goto("/");
    await expect(page).toHaveURL(/\/welcome$/);
    await expect(page.getByTestId("welcome-found")).toBeVisible();
  },
  FIRST_START,
);

picture(
  "getting-started/first-steps",
  DESKTOP,
  async (page) => {
    await page.goto("/dashboard");
    const steps = page.getByTestId("first-steps").locator("li[data-state]");
    await expect(steps.nth(1)).toHaveAttribute("data-state", "next");
  },
  {
    ...FIRST_START,
    items: freshItems(true),
    settings: { ...FIRST_START.settings, containersSchedule: "daily 02:00" },
    stored: { "bombvault.firstSteps.sectionsChosen": "1", "bombvault.firstSteps.included": "container" },
  },
);

picture("getting-started/status-ring", DESKTOP, async (page) => {
  await progress(page, [{ key: "container:immich", phase: "backup", percent: 42, active: true, step: "read" }]);
  await overview(page);
  const head = page.getByTestId("status-head");
  await expect(head.getByRole("img").first()).toBeVisible();
  return { tight: head };
});

picture("getting-started/settings-rail", DESKTOP, async (page) => {
  await page.goto("/settings/general");
  await expect(page.locator("[data-settings-content]")).toBeVisible();
});

picture("getting-started/phone-more", PHONE, async (page) => {
  await overview(page);
  await page.locator('.glim-page-head a[href$="/settings"]').click();
  await expect(page.locator(".glim-settings-nav").first()).toBeVisible();
});

picture(
  "offsite/copy-decision",
  DESKTOP,
  async (page) => {
    await overview(page);
    const decision = page.getByTestId("need-copy-decision");
    await expect(decision).toBeVisible();
    return page.locator(".glim-notch-card").filter({ has: decision }).last();
  },
  { locations: AWAITING_DECISION, findings: [] },
);

picture("overview/customize", DESKTOP, async (page) => {
  await overview(page);
  await page.getByTestId("page-actions").getByRole("button", { name: t("dashboard.customize") }).click();
  await expect(page.getByTestId("hidden-cards")).toBeVisible();
});

picture("overview/protection-window", DESKTOP, async (page) => {
  await overview(page);
  await page.locator("[data-testid='protection-row'][data-domain='containers'] button").first().click();
  await expect(dialog(page)).toBeVisible();
});

// Backups

const rows = (page: Page) => page.getByTestId("backup-row");

async function backups(page: Page): Promise<void> {
  await page.goto("/backups");
  await expect(rows(page).first()).toBeVisible();
}

picture("backups/list", DESKTOP, backups);
picture("backups/list-phone", PHONE, backups);

picture("backups/bulk", DESKTOP, async (page) => {
  await backups(page);
  await rows(page).filter({ hasText: "nextcloud" }).click({ modifiers: ["ControlOrMeta"] });
  await rows(page).filter({ hasText: "mariadb" }).click({ modifiers: ["ControlOrMeta"] });
  await expect(page.getByTestId("bulk-bar")).toBeVisible();
});

async function entry(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.waitForTimeout(800);
}

picture("backups/entry-backups", DESKTOP, async (page) => {
  await entry(page, "/backups/container/immich");
  await expect(page.getByTestId("entry-backup").first()).toBeVisible();
});

picture("backups/entry-settings", DESKTOP, async (page) => {
  await entry(page, "/backups/container/plex?tab=settings");
});

picture("backups/entry-verify", DESKTOP, async (page) => {
  await entry(page, "/backups/container/immich?tab=verify");
  const sizes = card(page, "breakdown.title");
  await expect(sizes.getByRole("button").first()).toBeVisible();
  await scrollTo(sizes);
});

picture("backups/app-busy", DESKTOP, async (page) => {
  await entry(page, "/backups/container/plex?tab=settings");
  return card(page, "deferral.title");
});

picture("restore/database-dumps", TALL, async (page) => {
  await stageDumps(page);
  await entry(page, "/backups/container/mariadb");
  await page.getByRole("tab", { name: t("dbdump.listTitle"), exact: true }).click();
  return card(page, "dbdump.listTitle");
});

picture("backups/excludes", TALL, async (page) => {
  await stageExcludes(page);
  await entry(page, "/backups/container/plex?tab=settings");
  const excludes = card(page, "excludes.title");
  await expect(excludes.getByTestId("exclude-preview-row")).toHaveCount(3);
  return excludes;
});

picture("backups/export", TALL, async (page) => {
  await stageExport(page);
  await entry(page, "/backups/container/plex");
  await page.getByTestId("entry-backup-actions").first().getByRole("button").first().click();
  await page.getByRole("menuitem", { name: t("entry.export.action"), exact: true }).click();
  await expect(dialog(page).getByTestId("export-preview")).toBeVisible();
  return dialog(page);
});

// Restore

const restoreRows = (page: Page) => page.getByTestId("rail-row");
// While entries are being picked, each tile is a checkbox.
const entryTile = (page: Page, name: string, role: "button" | "checkbox" = "button") =>
  page.getByTestId("restore-entries").getByRole(role, { name: new RegExp(`^${name} `) });

async function restorePage(page: Page): Promise<void> {
  await page.goto("/restore");
  await expect(restoreRows(page).first()).toBeVisible();
}

// The Containers tile and two backups on the rail leave room for the Stacks
// card under them.
picture(
  "restore/page",
  DESKTOP,
  async (page) => {
    await restorePage(page);
    await page.getByRole("button", { name: new RegExp(`^${t("nav.containers")}`) }).first().click();
    await expect(page.getByTestId("stacks")).toBeVisible();
  },
  { backupsShown: 2 },
);
picture("restore/page-phone", PHONE, restorePage);

picture("restore/window-what", DESKTOP, async (page) => {
  await restorePage(page);
  await entryTile(page, "Documents").click();
  await restoreRows(page).first().getByRole("button", { name: t("snapshots.restore") }).click();
  const win = dialog(page);
  await win.getByRole("tab", { name: t("restore.mode.files") }).click();
  for (const folder of ["/documents/taxes", "/documents/insurance"]) {
    await win.getByTitle(folder, { exact: true }).locator("..").getByRole("button").first().click();
  }
  for (const file of ["/documents/taxes/2025", "/documents/insurance/home-policy.pdf"]) {
    await win.getByRole("checkbox", { name: file, exact: true }).click();
  }
});

picture("restore/window-replace", DESKTOP, async (page) => {
  await restorePage(page);
  await entryTile(page, "immich").click();
  // The page rolls to the entry's backups, and a click on the way lands on another row.
  await page.waitForTimeout(800);
  await restoreRows(page).first().getByRole("button", { name: t("snapshots.restore") }).click();
  const win = dialog(page);
  await win.getByRole("radio", { name: new RegExp(`^${t("restoreWindow.replace")}`) }).click();
  await scrollTo(win.getByText(t("restoreWindow.happens"), { exact: true }));
});

picture("restore/several", DESKTOP, async (page) => {
  await stageRestores(page);
  await restorePage(page);
  await page.getByRole("button", { name: t("backups.select") }).click();
  for (const name of ["plex", "immich", "nextcloud", "vaultwarden"]) await entryTile(page, name, "checkbox").click();
  await page.getByTestId("bulk-bar").getByRole("button", { name: t("snapshots.restore") }).click();
  const win = dialog(page);
  await progress(page, [{ key: "container:nextcloud", phase: "restore", percent: 58, active: true }]);
  await win.getByRole("button", { name: new RegExp(`^${t("snapshots.restore")} · `) }).click();
  await expect(win.getByText(t("restoreMany.done"), { exact: true })).toBeVisible({ timeout: 15_000 });
  await expect(win.getByText(t("restoreMany.running"), { exact: true })).toBeVisible();
});

picture("restore/find-file", TALL, async (page) => {
  await stageFileSearch(page);
  await restorePage(page);
  const search = card(page, "fileSearch.title");
  await search.getByPlaceholder(t("fileSearch.placeholder")).fill("policy.pdf");
  await search.getByRole("button", { name: t("fileSearch.search"), exact: true }).click();
  await expect(search.getByText("home-policy.pdf").first()).toBeVisible();
  return search;
});

picture("restore/import-jobs", TALL, async (page) => {
  await stageToolImport(page);
  await restorePage(page);
  await page.getByRole("button", { name: new RegExp(`^${t("toolImport.title")}`) }).click();
  const win = dialog(page);
  await win.locator("input[type=file]").setInputFiles({ name: "family-photos.json", mimeType: "application/json", buffer: Buffer.from("{}") });
  await win.getByRole("button", { name: t("toolImport.read") }).click();
  await expect(win.getByText("Family photos").first()).toBeVisible();
  return win;
});

// Storage locations

const location = (id: string) => `/storage/${encodeURIComponent(id)}`;

picture("storage/locations", DESKTOP, async (page) => {
  await page.goto("/storage");
  await expect(card(page, "storage.title").getByRole("link").first()).toBeVisible();
});

async function addLocation(page: Page, kind: string): Promise<Locator> {
  await page.goto("/storage");
  await card(page, "storage.add.title").getByRole("button", { name: new RegExp(`^${t(kind)}`) }).click();
  const win = dialog(page);
  await expect(win.locator(".glim-provider-pick button").first()).toBeVisible();
  return win;
}

picture("storage/add-providers", DESKTOP, async (page) => {
  await addLocation(page, "dest.group.cloud");
});

picture("storage/add-signin", DESKTOP, async (page) => {
  const win = await addLocation(page, "storage.add.groupServer");
  await win.locator(".glim-provider-pick button").filter({ hasText: "rest-server" }).click();
  // Name, address, user name and password, in the order the form asks.
  const fields = win.locator("input:not([type=search])");
  await fields.nth(0).fill("Offsite NAS");
  await fields.nth(1).fill("https://offsite-nas.home.arpa:8000/tower");
  await fields.nth(2).fill("tower");
  await fields.nth(3).fill("correct-horse-battery-staple");
  await win.getByRole("button", { name: t("offsite.test") }).click();
  await win.getByRole("button", { name: t("storage.add.change") }).click();
});

picture("storage/location-page", DESKTOP, async (page) => {
  await page.goto(location("destination:b2"));
  await expect(card(page, "own.card")).toBeVisible();
});

picture("storage/location-page-phone", PHONE, async (page) => {
  await page.goto(location("destination:b2"));
  await expect(card(page, "own.card")).toBeVisible();
});

picture("storage/keep", DESKTOP, async (page) => {
  await page.goto(location("destination:b2"));
  return card(page, "storage.keep.title");
});

picture("storage/signins", DESKTOP, async (page) => {
  await page.goto("/settings/storage");
  const signIns = card(page, "signIns.title");
  await expect(signIns.getByText("Backblaze B2").first()).toBeVisible();
  return signIns;
});

picture("storage/move-own-folder", DESKTOP, async (page) => {
  await page.goto(location("destination:b2"));
  await card(page, "own.card").getByRole("button").last().click();
  const win = dialog(page);
  // The window offers every section with an own folder elsewhere. Flash and
  // Folders stay picked: B2 holds a copy of both, so it has the most to say.
  for (const section of ["nav.containers", "nav.vms", "nav.zfs", "nav.config"]) {
    await win.getByRole("switch", { name: t(section), exact: true }).click();
  }
  const happens = win.getByText(t("own.what"), { exact: true });
  await expect(happens).toBeVisible();
  await page.waitForTimeout(800);
  await scrollTo(happens);
});

picture("storage/protection", TALL, async (page) => {
  await page.goto(location("target:t-nas-containers"));
  return card(page, "storage.protected");
});

// Settings

picture("schedule/week", DESKTOP, async (page) => {
  await page.goto("/settings/schedules");
  await expect(card(page, "schedules.plans")).toBeVisible();
});

picture("notifications/gotify", DESKTOP, async (page) => {
  await page.goto("/settings/notifications");
  await page.locator("[data-channel='gotify']").getByRole("button", { name: t("common.edit") }).click();
  await expect(dialog(page)).toBeVisible();
});

picture("offsite/pairing", DESKTOP, async (page) => {
  await page.goto("/settings/pairing");
  await expect(page.getByTestId("members")).toBeVisible();
});

async function settingsCard(page: Page, area: string, found: Locator): Promise<Locator> {
  await page.goto(`/settings/${area}`);
  await expect(found).toBeVisible();
  return found;
}

picture("security/sign-in", TALL, async (page) => {
  await stageSignIn(page);
  return settingsCard(page, "security", page.locator("[data-signin-card='signIn']"));
});

picture("security/encryption", TALL, async (page) => {
  await stageSignIn(page);
  return settingsCard(page, "security", page.locator("[data-signin-card='encryption']"));
});

picture("security/recovery-kit", TALL, async (page) => settingsCard(page, "restore", card(page, "tile.restore.emergency")));

picture("settings/snapshots", TALL, async (page) => {
  await stageSnapshotPlans(page);
  const plans = await settingsCard(page, "snapshots", page.locator("[data-new='settings-snapshots']"));
  await expect(plans.getByText("tank/projects").first()).toBeVisible();
  return plans;
});

picture(
  "settings/export-import",
  TALL,
  async (page) => {
    await stageSettingsCopies(page);
    return settingsCard(page, "system", card(page, "settingsCopies.title"));
  },
  { settings: { copiesOn: true, copiesEveryDays: 1, copiesAt: "03:00", copiesKeep: 7, copiesFolder: "" } },
);

picture("integrations/mcp-clients", TALL, async (page) => {
  await stageAccessKeys(page);
  const clients = await settingsCard(page, "integrations", card(page, "mcp.clientsTitle"));
  await clients.getByRole("button", { name: t("mcp.chooseClient") }).click();
  return dialog(page);
});

picture("integrations/mcp-key", TALL, async (page) => {
  await stageAccessKeys(page);
  const clients = await settingsCard(page, "integrations", card(page, "mcp.clientsTitle"));
  await clients.getByRole("button", { name: t("mcp.details") }).first().click();
  await expect(dialog(page).getByText("start_backup")).toBeVisible();
  return dialog(page);
});

picture("integrations/api-tokens", TALL, async (page) => {
  await stageAccessKeys(page);
  const tokens = await settingsCard(page, "integrations", card(page, "api.title"));
  await expect(tokens.getByText("Home Assistant")).toBeVisible();
  // The card builds the address from the page's own, which is the harness here.
  await tokens.getByLabel(t("api.addressLabel")).evaluate((field: HTMLInputElement) => (field.value = "https://tower:3443/api/v1/"));
  return tokens;
});

picture("integrations/host-ssh", TALL, async (page) => {
  await stageHostSSH(page);
  const ssh = await settingsCard(page, "integrations", card(page, "vm.ssh.title"));
  await ssh.getByRole("button", { name: t("vm.ssh.test") }).click();
  return ssh;
});

const instance = (page: Page, key: string) => page.locator(`#bv-main [data-instance="${key}"]`);

picture("offsite/instances", DESKTOP, async (page) => {
  await page.goto("/instances");
  await expect(page.getByTestId("net-picture")).toBeVisible();
  await expect(instance(page, "self")).toBeVisible();
});

picture("offsite/emergency", DESKTOP, async (page) => {
  await page.goto("/restore?emergency=access");
  await expect(dialog(page).getByRole("radio").first()).toBeVisible();
});

picture("offsite/recovery-code", DESKTOP, async (page) => {
  await page.goto("/instances");
  await instance(page, "self").getByRole("button", { name: t("keeper.window.title"), exact: true }).click();
  await dialog(page).getByRole("button", { name: t("keeper.own.newCode") }).click();
  await dialog(page).getByRole("button", { name: t("keeper.own.newCode") }).click();
  await expect(page.getByTestId("recovery-code")).toBeVisible();
});

picture("offsite/receiver", TALL, async (page) => {
  await page.goto("/instances");
  await instance(page, "self").getByRole("button", { name: t("receiver.server.title"), exact: true }).click();
  await expect(dialog(page).getByText("/mnt/user/restic").first()).toBeVisible();
  return dialog(page);
});

picture("offsite/shared-repository", TALL, async (page) => {
  await stageSharedRepo(page);
  await page.goto("/instances");
  await instance(page, "shared:own").getByRole("button", { name: t("fleet.details"), exact: true }).click();
  await expect(dialog(page).getByText("office").first()).toBeVisible();
  return dialog(page);
});

picture("offsite/emergency-restore", TALL, async (page) => {
  await stageLostServer(page);
  await page.goto("/restore?emergency=restore");
  await expect(dialog(page).getByTestId("emergency-pick").first()).toBeVisible();
  return dialog(page);
});

picture("zfs/replica", DESKTOP, async (page) => {
  await entry(page, `/backups/zfs/${ZFS_APPDATA}?tab=settings`);
  const replica = page.locator(".glim-notch-card").filter({ has: page.getByText(t("zfs.replica.title"), { exact: true }) });
  await expect(replica).toBeVisible();
  await scrollTo(replica);
});

picture(
  "anomalies/page",
  DESKTOP,
  async (page) => {
    await page.goto("/anomalies");
    await expect(page.locator("#bv-main li[id^='finding-']").first()).toBeVisible();
  },
  { findings: [CRITICAL, WARNING, INFO] },
);

// The list takes a share of the height, so a lower window has no empty rows.
picture("zfs/add", { width: 1440, height: 800 }, async (page) => {
  await stagePools(page);
  await backups(page);
  await page.getByRole("button", { name: t("folders.add"), exact: true }).click();
  await dialog(page).getByRole("button", { name: new RegExp(`^${t("backups.add.dataset")}`) }).click();
  const win = dialog(page);
  await win.getByRole("switch", { name: `${t("zfs.add.asItem")} tank/projects`, exact: true }).click();
  await win.getByRole("switch", { name: "tank/projects/renders", exact: true }).click();
  return win;
});

// Nodes

const nodeCard = (page: Page) => instance(page, `node:${NODE.id}`);

async function addNode(page: Page): Promise<Locator> {
  await stageNodes(page);
  await page.goto("/instances");
  await page.getByRole("button", { name: t("instances.add"), exact: true }).first().click();
  const win = page.getByRole("dialog", { name: t("instances.add"), exact: true });
  await page.getByRole("button", { name: t("nodes.next") }).click();
  await win.getByRole("button", { name: t("pairing.show") }).click();
  return win;
}

// joined waits until the server has joined with the phrase and goes on to
// the plan step.
async function joined(page: Page, win: Locator) {
  await expect(win.getByTestId("node-join")).toHaveText(t("nodes.joined").replace("{name}", JOINER.server.name), { timeout: 15_000 });
  await page.getByRole("button", { name: t("nodes.next") }).click();
}

picture("nodes/card", DESKTOP, async (page) => {
  await stageNodes(page);
  await page.goto("/instances");
  await expect(nodeCard(page)).toContainText(t("instances.connected"));
  return nodeCard(page);
});

picture("nodes/add-placement", DESKTOP, async (page) => {
  await joined(page, await addNode(page));
  await page.getByLabel(t("nodes.address")).fill("https://backup.tower.example.org");
  await expect(page.getByRole("group", { name: t("nodes.startAt") })).toHaveText("03:00");
});

picture("nodes/add-keep", DESKTOP, async (page) => {
  await joined(page, await addNode(page));
  await page.getByRole("radio", { name: new RegExp(`^${t("nodes.toNode")}`) }).click();
  await page.getByRole("textbox", { name: t("nodes.nodeAddress") }).fill("https://203.0.113.7:8443");
});

picture("nodes/schedule", DESKTOP, async (page) => {
  await stageNodes(page);
  await page.goto("/instances");
  await nodeCard(page).getByRole("button", { name: new RegExp(`^${t("nav.containers")}:`) }).click();
  await expect(page.getByRole("dialog", { name: t("nav.containers") })).toBeVisible();
});

picture("nodes/overview-card", DESKTOP, async (page) => {
  await stageNodes(page);
  await overview(page);
  const nodes = page.getByTestId("overview-nodes");
  await expect(nodes.locator(".glim-status-summary-need").first()).toBeVisible();
  return nodes.locator("xpath=ancestor::*[@data-grid-block][1]");
});

picture("nodes/backups-section", DESKTOP, async (page) => {
  await stageNodes(page);
  await page.goto("/backups?kind=container");
  const section = page.locator(`[data-node-section="${NODE.id}"]`);
  await expect(section.getByRole("link", { name: "nextcloud", exact: true })).toBeVisible();
  return section;
});

picture("nodes/entry", DESKTOP, async (page) => {
  await stageNodes(page);
  await page.goto(`/nodes/${NODE.id}/backups/container/nextcloud`);
  await expect(page.getByRole("button", { name: t("snapshots.restore") }).first()).toBeVisible();
});

