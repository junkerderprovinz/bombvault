// The green dots after an update, followed once from the navigation to the
// change: the dot on the entry in the rail or the phone's bar, the dot on the
// settings tile, the dot on the changed card, the click that hides it for
// good, and the button that counts what is left. The harness runs a build
// without a version, so the update is staged: the server says it is the
// release, and the browser remembers the one before. After it: the way into
// the restore window, the dots of an entry's page, a change whose page has
// nothing to show for it, the dots on a row of the overview and on the move
// of a storage location, the way into the form that adds a folder, and the
// field only some storage locations have.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { EVERY_KIND, MOBILE_PROJECTS, NOW, stageEntries } from "./entries";
import { openOverview, stageOverview } from "./overview";
import { LOCATIONS, STORAGE_BOX, stageStorage } from "./storage";
import { blockServerLook } from "./serverLook";

// Set to a folder to keep pictures of the dots.
const SHOTS = process.env.WHATS_NEW_SHOTS;

const VERSION_NEWS =
  "Info holds Version, Help and About. Version lists BombVault, GlimStone, restic and rclone. Its New button opens the list of changes, or the release notes once you have seen them all.";
const WEEK_NEWS = "The week as a band, with every planned run from Monday to Sunday.";
const HEAD_NEWS = "Green dots mark what is new.";
const DECLINE_NEWS = "Don't back up takes an entry off this list";
const TILES_NEWS = "Restore is one page for everything.";
const WHERE_NEWS = "One window asks what to restore and where to.";
const KEEP_NEWS = "Retention is Short, Balanced, Long or your own values.";
const DEFAULTS_NEWS = "An entry follows the default schedule and storage location";
const JUNK_NEWS = "A new folder set leaves out system junk";
const CONNECTIONS_NEWS = "Simultaneous connections on the page";

// The settings handler can still wait on the real server when a test ends,
// and the closing context disposes the answer it is about to read.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

function entry(lastBackup: number) {
  return {
    kind: "flash",
    key: "flash",
    name: "flash",
    included: true,
    paused: false,
    effectiveSchedule: { kind: "everything", spec: "daily@03:00" },
    lastBackup,
    lastRunStatus: lastBackup ? "success" : "",
    sourceBytes: lastBackup ? 1024 ** 3 : null,
    runs: [],
  };
}

interface Staged {
  /** The release this browser saw last, "" for a browser that saw none. */
  from?: string;
  /** No entry has a backup yet. */
  firstStart?: boolean;
}

/** Stages the update alone, for a test that brings its own entries. */
async function stageUpdate(page: Page, from = "v9.9.1"): Promise<void> {
  await page.route("**/api/health", (route) => route.fulfill({ json: { ok: true, version: "v10.0.0" } }));
  await page.route("**/api/release-notes*", (route) => route.fulfill({ json: { ok: true, body: "## Added\n\n- One list.", htmlUrl: "" } }));
  // The stored look is the one under test, so the server's must not replace it.
  await blockServerLook(page);
  // Once per tab: a reload has to find what the first visit left behind.
  await page.addInitScript((seen) => {
    if (window.sessionStorage.getItem("staged")) return;
    window.sessionStorage.setItem("staged", "1");
    window.localStorage.setItem("bv-lang", "en");
    if (seen) window.localStorage.setItem("bombvault.lastSeenVersion", seen);
  }, from);
}

async function stage(page: Page, { from = "v9.9.1", firstStart = false }: Staged = {}): Promise<void> {
  await stageUpdate(page, from);
  await page.route("**/api/items", (route) =>
    route.fulfill({ json: { ok: true, items: [entry(firstStart ? 0 : NOW - 3600)], unlisted: [] } }),
  );
  await page.route("**/api/settings", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    const res = await route.fetch();
    const body = await res.json();
    await route.fulfill({ json: { ...body, settings: { ...body.settings, flashEnabled: true } } });
  });
}

/** Opens the app on a page and puts away the window the update opens, one
 *  card per release with its notes. Closing it counts the changes no page
 *  shows as seen. */
async function openUpdated(page: Page, path: string): Promise<void> {
  await page.goto(path);
  const notes = page.getByRole("dialog", { name: "New since 9.9.1" });
  await expect(notes.locator("[data-release]").first()).toBeVisible();
  await expect(notes.getByText("One list.").first()).toBeVisible();
  await notes.getByRole("button", { name: "Close" }).click();
  await expect(notes).toHaveCount(0);
}

const dots = (page: Page) => page.locator("[data-new-dot]");
const dotOf = (page: Page, id: string) => page.locator(`[data-new-dot="${id}"]`);
const marked = (page: Page, id: string) => page.locator(`[data-new="${id}"]`).first();
const absent = (page: Page) =>
  page.evaluate(() => (JSON.parse(window.localStorage.getItem("bv-whats-new") ?? "{}") as { absent?: string[] }).absent ?? []);

async function picture(page: Page, name: string): Promise<void> {
  if (!SHOTS) return;
  mkdirSync(SHOTS, { recursive: true });
  await page.screenshot({ path: join(SHOTS, `${name}.png`) });
}
const markAll = (page: Page, n: number) => page.getByRole("button", { name: `Mark all as seen · ${n}` });
const showAll = (page: Page, n: number) => page.getByRole("button", { name: `Show all again · ${n}` });
const newButton = (page: Page, n?: number) =>
  page
    .locator("#bv-main")
    .getByRole("button", { name: n === undefined ? /^What's new( · \d+)?$/ : n > 0 ? `What's new · ${n}` : "What's new", exact: true });
const list = (page: Page) => page.getByRole("dialog", { name: /^New (since|in) / });
const unseen = (page: Page) => page.locator("[data-change]:not([data-seen])").count();

/** Opens the window of changes from the Version card. */
async function openList(page: Page, n?: number): Promise<Locator> {
  await newButton(page, n).click();
  await expect(list(page)).toBeVisible();
  return list(page);
}

async function closeList(page: Page): Promise<void> {
  await list(page).getByRole("button", { name: "Close" }).click();
  await expect(list(page)).toHaveCount(0);
}
const wayTo = (page: Page, news: string) => page.locator(`[data-new-dot="way"][aria-label*="${news}"]`);

/** Expects a dot on the top corner at the end of what it marks. */
async function expectOn(dot: Locator, marked: Locator): Promise<void> {
  await expect(dot).toBeVisible();
  await expect(marked).toBeVisible();
  await expect
    .poll(async () => {
      const [d, m] = [await dot.boundingBox(), await marked.boundingBox()];
      // Between two placements a dot is not there for a moment.
      if (!d || !m) return false;
      const [x, y] = [d.x + d.width / 2, d.y + d.height / 2];
      return Math.abs(x - (m.x + m.width - 4)) <= 2 && Math.abs(y - (m.y + 4)) <= 2;
    })
    .toBe(true);
}

/** Expects a dot on a row of the navigation: after the row's name and level
 *  with it in the rail, on the glyph's corner on a phone. */
async function expectOnRow(dot: Locator, link: Locator, phone: boolean): Promise<void> {
  await expect(dot).toBeVisible();
  const target = phone ? link.locator("svg").first() : link.locator(":scope > span").first();
  await expect
    .poll(async () => {
      const [d, t] = [await dot.boundingBox(), await target.boundingBox()];
      if (!d || !t) return false;
      const [x, y] = [d.x + d.width / 2, d.y + d.height / 2];
      const [wantX, wantY] = phone ? [t.x + t.width, t.y] : [t.x + t.width + 12, t.y + t.height / 2];
      return Math.abs(x - wantX) <= 2 && Math.abs(y - wantY) <= 2;
    })
    .toBe(true);
}

test("a dot leads from the navigation over the settings tile to the change, and a click hides it for good", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "the path runs once at desktop width and on both phones");
  const phone = MOBILE_PROJECTS.has(testInfo.project.name);
  await stage(page);
  // The server names only releases that have a notes file, which the next one
  // gets last, and the count below needs the same releases throughout.
  const source = readFileSync(join(import.meta.dirname, "../src/lib/whatsNew.ts"), "utf8");
  const versions = [...source.matchAll(/^ {4}version: "(.+)",/gm)].map((m) => m[1]);
  await page.route("**/api/release-notes/versions?*", (route) =>
    route.fulfill({ json: { ok: true, versions: versions.map((v) => `v${v}`) } }),
  );
  await openUpdated(page, "/dashboard");

  // The entry in the rail, or the gear in the phone's head.
  const settings = phone
    ? page.locator('.glim-page-head a[href="/settings"]')
    : page.locator('a[href="/settings"]').first();
  const fromNavigation = page.locator(`[data-new-dot="way"][aria-label*="${VERSION_NEWS}"][aria-label*="${WEEK_NEWS}"]`);
  if (phone) await expectOn(fromNavigation, settings);
  else await expectOnRow(fromNavigation, settings, false);
  await expect(fromNavigation).toHaveAttribute("aria-label", /^This way to \d+ changes:/);

  await fromNavigation.click();
  // A phone opens Settings on the list of its pages, a desktop on a page.
  await expect(page).toHaveURL(phone ? /\/settings$/ : /\/settings\/\w+$/);
  const tile = page.locator('a[href="/settings/info"]');
  const fromTile = page.locator(`[data-new-dot="way"][aria-label^="This way to 3 changes:"][aria-label*="${VERSION_NEWS}"]`);
  await tile.scrollIntoViewIfNeeded();
  await expectOn(fromTile, tile);

  await fromTile.click();
  await expect(page).toHaveURL(/\/settings\/info$/);
  const card = page.locator('[data-new="settings-version"]');
  const dot = page.locator('[data-new-dot="settings-version"]');
  await expectOn(dot, card);
  await expect(dot).toHaveAttribute("aria-label", VERSION_NEWS);
  await expect(fromTile).toHaveCount(0);

  // The Version card's button counts what is left and opens the list.
  await openList(page);
  await expect(list(page).locator("[data-release]")).toHaveCount(versions.length);
  const total = await page.locator("[data-change]").count();
  const all = await unseen(page);
  await expect(markAll(page, all)).toBeVisible();
  const line = page.locator('[data-change="settings-version"]');
  await expect(line).not.toHaveAttribute("data-seen", "true");
  await closeList(page);
  await expect(newButton(page, all)).toBeVisible();

  await dot.click();
  await expect(dot).toHaveCount(0);
  await expect(newButton(page, all - 1)).toBeVisible();
  await openList(page, all - 1);
  await expect(markAll(page, all - 1)).toBeVisible();
  await expect(line).toHaveAttribute("data-seen", "true");
  await closeList(page);

  await page.reload();
  await expect(newButton(page, all - 1)).toBeVisible();
  await expect(dot).toHaveCount(0);
  // Nothing leads to the change any more, and the navigation still leads to the rest.
  await expect(wayTo(page, WEEK_NEWS).first()).toBeVisible();
  await expect(wayTo(page, VERSION_NEWS)).toHaveCount(0);

  await openList(page, all - 1);
  await markAll(page, all - 1).click();
  await expect(showAll(page, total)).toBeVisible();
  await closeList(page);
  await expect(dots(page)).toHaveCount(0);
  await expect(newButton(page, 0)).toBeVisible();

  await openList(page, 0);
  await showAll(page, total).click();
  await expect(markAll(page, total)).toBeVisible();
  // A change's Go there closes the list on the way.
  await line.getByRole("button", { name: "Go there" }).click();
  await expect(list(page)).toHaveCount(0);
  // A dot shows while its element is in view.
  await card.scrollIntoViewIfNeeded();
  await expectOn(dot, card);
});

test("Go there takes the place of the list in the history, so Back returns to where the list was opened", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "one desktop project is enough for the history");
  await stage(page);
  await openUpdated(page, "/dashboard");
  await page.locator('a[href="/settings"]').first().click();
  await expect(page).toHaveURL(/\/settings\/\w+$/);
  const before = page.url();
  await page.locator('a[href="/settings/info"]').click();
  await expect(page).toHaveURL(/\/settings\/info$/);
  expect(before).not.toMatch(/\/settings\/info$/);

  await openList(page);
  await list(page).locator("[data-change]").filter({ hasText: TILES_NEWS }).getByRole("button", { name: "Go there" }).click();
  await expect(list(page)).toHaveCount(0);
  await expect(page).not.toHaveURL(/\/settings\/info$/);
  await page.goBack();
  await expect(page).toHaveURL(/\/settings\/info$/);
  await expect(list(page)).toHaveCount(0);
  await page.goBack();
  await expect(page).toHaveURL(before);
});

test("the dots breathe, and stand still where motion is reduced", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "the motion is the same at every width");
  await stage(page);
  await openUpdated(page, "/settings/info");
  const dot = page.locator('[data-new-dot="settings-version"]');
  await expect(dot).toBeVisible();
  const breathing = () => dot.evaluate((el) => getComputedStyle(el).animationName);
  expect(await breathing()).toBe("glim-new-glow");
  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await breathing()).toBe("none");
});

test("nothing is marked for a browser that saw no older release", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "what decides it is the same at every width");
  await stage(page, { from: "" });
  await page.goto("/settings/info");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(dots(page)).toHaveCount(0);
  await openList(page, 0);
  await expect(page.getByRole("button", { name: /^Show all again · \d+$/ })).toBeVisible();
});

test("nothing is marked during the first start, though the browser saw an older release", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "what decides it is the same at every width");
  await stage(page, { firstStart: true });
  await openUpdated(page, "/welcome");
  await expect(page.getByRole("button", { name: "I already have backups" })).toBeVisible();
  await expect(dots(page)).toHaveCount(0);
  await page.goto("/settings/info");
  await expect(page.locator('[data-new="settings-version"]')).toBeVisible();
  await expect(dots(page)).toHaveCount(0);
  await expect(newButton(page)).toHaveText(/^What's new · \d+$/);
});

test("the dots lead from the navigation over a backup's button into the restore window", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "the path runs once at desktop width and on both phones");
  const phone = MOBILE_PROJECTS.has(testInfo.project.name);
  await stageEntries(page, EVERY_KIND);
  await stageUpdate(page);
  // Another server's backups in a shared repository draw the card of the other servers.
  await page.route(
    (url) => url.pathname === "/api/shared-repo/others",
    (route) => route.fulfill({ json: { ok: true, servers: [{ repo: "r1", host: "bv-ba9876543210", name: "Cube", entries: 2 }] } }),
  );
  await openUpdated(page, "/dashboard");

  const restore = phone
    ? page.getByRole("navigation", { name: "Mobile navigation" }).locator('a[href="/restore"]')
    : page.locator('a[href="/restore"]').first();
  const fromNavigation = page.locator(`[data-new-dot="way"][aria-label*="${TILES_NEWS}"][aria-label*="${WHERE_NEWS}"]`);
  await expectOnRow(fromNavigation, restore, phone);
  // One change to a line.
  expect((await fromNavigation.getAttribute("aria-label"))!.split("\n")).toHaveLength(11);
  await fromNavigation.hover();
  await picture(page, `way-bubble-${testInfo.project.name}`);

  await fromNavigation.click();
  await expect(page).toHaveURL(/\/restore$/);
  await expectOn(dotOf(page, "restore-tiles"), marked(page, "restore-tiles"));
  await expect(fromNavigation).toHaveCount(0);
  // Picking several entries starts at the button beside the search.
  await expectOn(dotOf(page, "restore-many"), marked(page, "restore-many"));

  const button = page.locator('[data-new-way="restore-window"]');
  await button.scrollIntoViewIfNeeded();
  const toWindow = wayTo(page, WHERE_NEWS);
  await expectOn(toWindow, button);
  await picture(page, `restore-page-${testInfo.project.name}`);

  await toWindow.click();
  const win = page.getByRole("dialog");
  await expect(win).toBeVisible();
  await win.locator('[data-new="restore-where"]').scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "restore-where"), win.locator('[data-new="restore-where"]'));
  // The window covers the page, so the page's dots wait behind it.
  await expect(dotOf(page, "restore-tiles")).toHaveCount(0);
  await expect(toWindow).toHaveCount(0);
  await picture(page, `restore-window-${testInfo.project.name}`);

  await dotOf(page, "restore-where").click();
  await expect(dotOf(page, "restore-where")).toHaveCount(0);
  await win.getByRole("button", { name: "Cancel" }).click();
  await expect(toWindow).toHaveCount(0);

  await marked(page, "restore-emergency").scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "restore-emergency"), marked(page, "restore-emergency"));
  await picture(page, `restore-emergency-${testInfo.project.name}`);
  await marked(page, "restore-fetched").scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "restore-fetched"), marked(page, "restore-fetched"));
  await marked(page, "restore-other-servers").scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "restore-other-servers"), marked(page, "restore-other-servers"));
});

test("a container's page carries its dots, and the tab leads to the one on its settings", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "the path runs once at desktop width and on both phones");
  await stageEntries(page, EVERY_KIND);
  await stageUpdate(page);
  await openUpdated(page, "/backups");

  // The first row leads to the pages of the entries.
  const row = page.getByTestId("backup-row").first();
  const fromRow = wayTo(page, DEFAULTS_NEWS);
  await expect(fromRow).toHaveCount(1);
  await fromRow.click();
  await expect(page).toHaveURL(/\/backups\/\w+\/[^/]+$/);
  await expect(row).toHaveCount(0);

  await page.goto("/backups/container/immich");
  await expectOn(dotOf(page, "entry-page"), marked(page, "entry-page"));
  await expectOn(dotOf(page, "entry-menu"), marked(page, "entry-menu"));
  const tab = page.getByRole("tablist", { name: "immich" }).getByRole("tab", { name: "Settings" });
  const fromTab = wayTo(page, DEFAULTS_NEWS);
  await expectOn(fromTab, tab);
  await picture(page, `entry-container-${testInfo.project.name}`);

  await fromTab.click();
  await expect(tab).toHaveAttribute("aria-selected", "true");
  await marked(page, "entry-defaults").scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "entry-defaults"), marked(page, "entry-defaults"));
  await expect(fromTab).toHaveCount(0);
  await picture(page, `entry-container-settings-${testInfo.project.name}`);

  await marked(page, "entry-menu").scrollIntoViewIfNeeded();
  await expect(marked(page, "entry-menu").getByRole("button", { name: "Export container" })).toBeVisible();
  await picture(page, `entry-container-actions-${testInfo.project.name}`);
});

test("a change its page has nothing for is no longer promised, and is back when the page draws it", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "what decides it is the same at every width");
  // Every entry is backed up, so the overview has no row to decline.
  await stage(page);
  await openUpdated(page, "/backups");
  const toOverview = wayTo(page, HEAD_NEWS);
  await expect(toOverview).toHaveAttribute("aria-label", new RegExp(DECLINE_NEWS));

  await toOverview.click();
  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(dotOf(page, "overview-head")).toBeVisible();
  await expect.poll(() => absent(page)).toContain("overview-decline");
  expect(await absent(page)).not.toContain("overview-head");

  await page.locator('a[href="/backups"]').first().click();
  await expect(toOverview).toBeVisible();
  await expect(toOverview).not.toHaveAttribute("aria-label", new RegExp(DECLINE_NEWS));

  await page.goto("/settings/info");
  await openList(page);
  const line = page.locator('[data-change="overview-decline"]');
  await expect(line).toHaveAttribute("data-absent", "true");
  await expect(line).toContainText("Not on its page at the moment");
  await expect(markAll(page, await unseen(page))).toBeVisible();
  await line.scrollIntoViewIfNeeded();
  await picture(page, "list-absent");

  // An entry nobody backs up brings the row, and the row its dot.
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await stageOverview(page, undefined, { lang: "en" });
  await stageUpdate(page);
  await openOverview(page);
  const needs = page.getByTestId("need-unprotected").first();
  await needs.scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "overview-decline"), needs);
  await expect.poll(() => absent(page)).not.toContain("overview-decline");
  await picture(page, "overview-decline");
});

test("a storage location's row leads to its page, where the move of a section carries a dot", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "what decides it is the same at every width");
  // The staged entry has a backup, so this is no first start.
  await stage(page);
  await stageStorage(page, 1280, "en");
  await openUpdated(page, "/storage");

  const fromRow = wayTo(page, KEEP_NEWS);
  await expect(fromRow).toHaveCount(1);
  await picture(page, "storage-row");
  await fromRow.click();
  await expect(page).toHaveURL(/\/storage\/[^/]+$/);

  await page.goto(`/storage/${encodeURIComponent(STORAGE_BOX.id)}`);
  await marked(page, "location-move").scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "location-move"), marked(page, "location-move"));
  await picture(page, "location-move");
});

test("Add leads over the choice of a folder into the folder form, where the system junk carries a dot", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "the path runs once at desktop width and on both phones");
  await stageEntries(page, EVERY_KIND);
  await stageUpdate(page);
  await page.route("**/api/files/sets/preset", (route) =>
    route.fulfill({
      json: {
        ok: true,
        offered: false,
        name: "",
        path: "",
        excludes: [],
        junk: { app: "systemJunk", entries: [{ line: ".DS_Store", kind: "macMetadata", optional: false }] },
      },
    }),
  );
  await openUpdated(page, "/backups");

  const toForm = wayTo(page, JUNK_NEWS);
  await expectOn(toForm, page.locator('[data-new-way="add-entry"]'));
  await toForm.click();
  const win = page.getByRole("dialog");
  await expectOn(toForm, win.locator('[data-new-way="add-folder"]'));
  await picture(page, `add-choice-${testInfo.project.name}`);

  await toForm.click();
  const junk = win.locator('[data-new="files-junk"]');
  await junk.scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "files-junk"), junk);
  await expect(toForm).toHaveCount(0);
  await picture(page, `add-folder-junk-${testInfo.project.name}`);
});

test("only the row of a location with the setting leads to Simultaneous connections, which carries a dot on its page", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "what decides it is the same at every width");
  await stage(page);
  await stageStorage(page, 1280, "en");
  // The staged locations carry no connections, so here the Storage Box gets
  // the setting and stays the only one with it.
  const box = { ...STORAGE_BOX, connections: 0 };
  await page.route(
    (url) => url.pathname === "/api/storage/locations",
    (route) => route.fulfill({ json: { ok: true, locations: LOCATIONS.map((l) => (l.id === box.id ? box : l)) } }),
  );
  await page.route(
    (url) => decodeURIComponent(url.pathname) === `/api/storage/locations/${box.id}`,
    (route) => route.fulfill({ json: { ok: true, location: box } }),
  );
  await openUpdated(page, "/storage");

  const rows = page.locator('[data-new-way~="network"]');
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText(box.name);
  const fromRow = wayTo(page, CONNECTIONS_NEWS);
  await expectOn(fromRow, rows);
  await fromRow.click();
  await expect(page).toHaveURL(/\/storage\/destination(:|%3A)box$/);

  const field = marked(page, "location-connections");
  await field.scrollIntoViewIfNeeded();
  await expectOn(dotOf(page, "location-connections"), field);
  await picture(page, "location-connections");
});

/** Stages a newer release that Check for updates finds, and the answer the
 *  server gives for its notes. */
async function stageWaiting(page: Page, notes: { ok: boolean; body: string }): Promise<void> {
  await stage(page, { from: "" });
  await page.route("**/api/update-check", (route) =>
    route.fulfill({
      json: { ok: true, update: { current: "v10.0.0", latest: "v10.1.0", updateAvailable: true, releaseUrl: "" } },
    }),
  );
  await page.route("**/api/release-notes?version=v10.1.0", (route) =>
    route.fulfill({ json: { ...notes, version: "v10.1.0", htmlUrl: "https://github.com/junkerderprovinz/bombvault/releases/tag/v10.1.0" } }),
  );
  await page.goto("/settings/info");
  await page.getByRole("button", { name: "Check for updates" }).click();
  await expect(page.getByText("Update to 10.1.0 available")).toBeVisible();
  await newButton(page).click();
}

test("What's new shows the running release's notes in the app", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "once at desktop width and on both phones");
  await stage(page, { from: "" });
  await page.goto("/settings/info");
  await newButton(page).click();
  await expect(list(page).getByText("One list.").first()).toBeVisible();
});

test("while an update waits, What's new shows that release's notes, with GitHub at the start of the foot and Close at its end", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "once at desktop width and on both phones");
  await stageWaiting(page, { ok: true, body: "## Added\n\n- **Faster** restores." });
  const notes = page.getByRole("dialog", { name: "New in 10.1.0" });
  await expect(notes.getByText("restores.")).toBeVisible();
  await expect(notes.locator("strong", { hasText: "Faster" })).toBeVisible();
  const github = notes.getByRole("link", { name: "View full release on GitHub" });
  const close = notes.getByRole("button", { name: "Close" });
  await expect(github).toHaveAttribute("href", "https://github.com/junkerderprovinz/bombvault/releases/tag/v10.1.0");
  const [left, right] = [await github.boundingBox(), await close.boundingBox()];
  expect(left!.x).toBeLessThan(right!.x);
  await picture(page, `waiting-notes-${testInfo.project.name}`);
  await close.click();
  await expect(notes).toHaveCount(0);
});

test("notes of a waiting release that cannot be fetched say so and leave the way to GitHub", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name === "desktop-768", "once at desktop width and on both phones");
  await stageWaiting(page, { ok: false, body: "" });
  const notes = page.getByRole("dialog", { name: "New in 10.1.0" });
  // The window tries three more times, 0.6, 1.2 and 2.4 s apart, before it gives up.
  await expect(notes.getByText("Couldn't load the release notes here. Open them on GitHub.")).toBeVisible({ timeout: 15_000 });
  await expect(notes.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(notes.getByRole("link", { name: "View full release on GitHub" })).toBeVisible();
});
