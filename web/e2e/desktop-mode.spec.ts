// The desktop app: BombVault on one computer, with its backups, restore,
// storage locations, instances and settings and nothing a server has besides.
// Its first start asks whether the computer backs up on its own or joins a
// server. Its Instances page holds this computer and the server it joined,
// and the Server page of its settings joins one with the server's twelve
// words or leaves it.
//
// DESKTOP_SHOTS=<folder> also writes a picture of each page:
//
//   DESKTOP_SHOTS=../shots npx playwright test desktop-mode --project=desktop-1280
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { join } from "node:path";

import { FILES_DOCS, words } from "./demo";
import { stageDesktop, type DesktopMode } from "./desktop";
import { overflow, settle } from "./entries";
import { PHRASE } from "./nodes";

const t = words("en");
const wordsDe = words("de");

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

async function open(page: Page, path: string, mode: DesktopMode = "alone") {
  const calls = await stageDesktop(page, mode);
  await page.goto(path);
  return calls;
}

const OFFERED = ["desktop.navBackup", "nav.restore", "storage.title", "instances.title", "nav.settings"];
const SERVER_ONLY = ["nav.overview", "nav.anomalies", "backups.title", "hostSnap.title", "nav.containers", "nav.vms", "nav.files", "settings.schedule"];

test("the navigation offers what one computer needs and nothing a server has", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "the sidebar is the desktop's");
  await open(page, "/backups");
  const nav = page.getByTestId("desktop-sidebar");
  for (const key of OFFERED) await expect(nav.getByRole("link", { name: t(key), exact: true })).toBeVisible();
  for (const key of SERVER_ONLY) await expect(nav.getByRole("link", { name: t(key), exact: true })).toHaveCount(0);

  await nav.getByRole("link", { name: t("nav.restore"), exact: true }).click();
  await expect(page).toHaveURL(/\/restore$/);
  await expect(nav.getByRole("link", { name: t("nav.restore"), exact: true })).toHaveAttribute("aria-current", "page");
  await expect(nav.getByRole("link", { name: t("desktop.navBackup"), exact: true })).not.toHaveAttribute("aria-current", "page");
});

test("the phone's bar holds the backups, restore and settings", async ({ page }, testInfo) => {
  test.skip(!testInfo.project.name.startsWith("mobile"), "the bar is the phone's");
  await open(page, "/backups");
  const bar = page.getByRole("navigation").last();
  for (const key of ["desktop.navBackup", "nav.restore", "nav.settings"]) {
    await expect(bar.getByRole("link", { name: t(key) })).toBeVisible();
  }
  await expect(bar.getByRole("link", { name: t("nav.overview") })).toHaveCount(0);
  expect((await overflow(page)).pan).toBe(0);
});

test("a page only a server has leads to the folders", async ({ page }) => {
  for (const path of ["/dashboard", "/anomalies", "/snapshots", "/instances/zfs"]) {
    await open(page, path);
    await expect(page).toHaveURL(/\/backups$/);
  }
});

test("the folders list holds the computer's folders alone", async ({ page }) => {
  await open(page, "/backups");
  for (const name of ["Documents", "Pictures", "Desktop"]) {
    await expect(page.getByRole("link", { name, exact: true })).toBeVisible();
  }
  for (const name of ["plex", "homeassistant", "flash", "cache/appdata"]) {
    await expect(page.getByRole("link", { name, exact: true })).toHaveCount(0);
  }
  expect((await overflow(page)).pan).toBe(0);
});

test("the settings list leaves out what belongs to a server", async ({ page }) => {
  await open(page, "/settings");
  for (const key of ["storage.title", "settings.tab.security", "pairing.title"]) {
    await expect(page.getByRole("link", { name: new RegExp(`^${t(key)}`) }).first()).toBeVisible();
  }
  for (const key of ["settings.tab.general", "settings.schedule", "settings.tab.integrations", "settings.tab.apps", "hostSnap.title"]) {
    await expect(page.getByRole("link", { name: new RegExp(`^${t(key)}$`) })).toHaveCount(0);
  }
  for (const path of ["/settings/general", "/settings/schedules"]) {
    await page.goto(path);
    await expect(page).toHaveURL(/\/settings(\/look)?$/);
  }
});

test("the settings of a computer leave out a server's address, sidebar pins and Unraid", async ({ page }) => {
  await open(page, "/settings/security");
  await expect(page.locator("[data-settings-page]")).toBeVisible();
  await expect(page.getByLabel(t("signin.address.label"))).toHaveCount(0);
  await page.goto("/settings/storage");
  await expect(page.locator("[data-settings-page]")).toBeVisible();
  await expect(page.getByRole("switch", { name: t("tile.sidebar.show") })).toHaveCount(0);
  await page.goto("/settings/notifications");
  await expect(page.getByRole("switch", { name: t("notify.scheduledSummary") })).toBeVisible();
  await expect(page.getByRole("switch", { name: t("notify.notifyOnUpdate") })).toHaveCount(0);
  await page.goto("/settings/restore");
  await expect(page.getByText("C:\\Users\\anna\\Restored").first()).toBeVisible();
  await expect(page.getByRole("switch", { name: t("tile.restore.perSection") })).toHaveCount(0);
});

test("the settings backup of a computer exports with a password and imports a locked file back", async ({ page }) => {
  await open(page, "/settings/system");
  const card = page.locator(`[data-search-card="${t("settingsIO.title")}"]`);
  await expect(card).toBeVisible();
  await expect(card.getByRole("switch")).toHaveCount(0);

  const locked = ["-----BEGIN AGE ENCRYPTED FILE-----", "YWdl", "-----END AGE ENCRYPTED FILE-----", ""].join("\n");
  let sent: string | null = null;
  await page.route("**/api/settings/export**", (route) => {
    sent = route.request().headers()["x-settings-password"] ?? "";
    return route.fulfill({
      body: locked,
      headers: { "Content-Disposition": 'attachment; filename="bombvault-settings.json"' },
    });
  });
  await card.getByRole("button", { name: t("settingsIO.exportButton"), exact: true }).click();
  const ask = page.getByRole("dialog");
  await expect(ask.getByText(t("settingsIO.passwordHint"))).toBeVisible();
  await ask.locator('input[type="password"]').first().fill("correct horse");
  await ask.locator('input[type="password"]').nth(1).fill("correct horse");
  const download = page.waitForEvent("download");
  await ask.getByRole("button", { name: t("settingsIO.exportButton"), exact: true }).click();
  await download;
  expect(sent).toBe("correct horse");

  let opened: string | null = null;
  await page.route("**/api/settings/import**", (route) => {
    opened = route.request().headers()["x-settings-password"] ?? "";
    return route.fulfill({ json: { ok: true, applied: true } });
  });
  await card.locator('input[type="file"]').setInputFiles({
    name: "bombvault-2026-12-09.json",
    mimeType: "application/json",
    buffer: Buffer.from(locked),
  });
  const unlock = page.getByRole("dialog");
  await unlock.locator('input[type="password"]').fill("correct horse");
  await unlock.getByRole("button", { name: t("settingsIO.confirmButton"), exact: true }).click();
  // Importing replaces the settings, so the button asks once more.
  await unlock.getByRole("button", { name: t("confirmButton.overwrite") }).click();
  await expect(page.getByText(t("settingsIO.importSuccess"))).toBeVisible();
  expect(opened).toBe("correct horse");
});

test("the instances page keeps its pairing action at the foot of the window, where the backups page keeps its own", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "a phone has its own bar");
  await open(page, "/backups");
  const add = page.getByTestId("page-actions").getByRole("button", { name: t("folders.add"), exact: true });
  await expect(add).toBeVisible();
  await settle(page);
  const backups = (await add.boundingBox())!;
  await page.getByRole("link", { name: t("instances.title") }).click();
  const pair = page.getByTestId("page-actions").getByRole("button", { name: t("pairing.title"), exact: true });
  await expect(pair).toBeVisible();
  await settle(page);
  const instances = (await pair.boundingBox())!;
  expect(instances.y).toBe(backups.y);
  expect(instances.x + instances.width).toBe(backups.x + backups.width);
});

test("a computer on its own joins a server with the server's twelve words and keeps its plan", async ({ page }) => {
  const calls = await open(page, "/instances");
  const self = page.locator('[data-instance="self"]');
  await expect(self.locator("[data-card-kind]")).toHaveText(`${t("mcp.kindDesktop")} · Windows 11`);
  await expect(self).toContainText("Arbeitslaptop");
  await expect(self.getByRole("button", { name: t("desk.join") })).toHaveCount(0);
  await page.getByRole("button", { name: t("pairing.title"), exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/pairing$/);
  await expect(page.getByRole("region", { name: t("pairing.howTitle") })).toContainText(t("desk.pairStep1"));

  const steps = page.getByRole("region", { name: t("pairing.howTitle") });
  for (const key of ["desk.pairStep1Title", "desk.pairStep2Title"]) await expect(steps).toContainText(t(key));
  for (const key of ["pairing.step1Title", "pairing.stepOtherTitle"]) await expect(steps).not.toContainText(t(key));

  await page.locator('[data-server="join"]').getByRole("button", { name: new RegExp(`^${t("pairing.enter")}`) }).click();
  const join = page.getByRole("dialog", { name: new RegExp(`^${t("pairing.enter")}`) });
  const field = join.getByRole("textbox", { name: t("desk.joinLabel") });
  await field.fill("orbit velvet canyon timber lemon harvest river embark pilot meadow copper abandon");
  await join.getByRole("button", { name: t("pairing.join") }).click();
  await expect(join.getByRole("alert")).toHaveText(t("pairing.errChecksum"));

  await field.fill(PHRASE);
  await join.getByRole("button", { name: t("pairing.join") }).click();
  await expect(join).toHaveCount(0);
  await expect(page.getByText(t("desktop.joined").replace("{server}", "tower"))).toBeVisible();
  const joined = page.locator('[data-server="joined"]');
  await expect(joined.locator("[data-planned-by]")).toHaveAttribute("data-planned-by", "here");
  await expect(joined).toContainText(t("desktop.plansItself").replaceAll("{server}", "tower"));

  await page.goto("/instances");
  const tower = page.locator('[data-instance="member:m-tower"]');
  await expect(tower.locator("[data-planned-by]")).toHaveAttribute("data-planned-by", "here");
  await expect(tower.locator("[data-card-kind]")).toContainText("Unraid 7.2");
  expect(calls.joined).toEqual(["orbit velvet canyon timber lemon harvest river embark pilot meadow copper abandon", PHRASE]);
  expect((await overflow(page)).pan).toBe(0);
});

test("a computer the server plans says so and leaves the server after asking", async ({ page }) => {
  const calls = await open(page, "/instances", "planned");
  const tower = page.locator('[data-instance="member:m-tower"]');
  await expect(tower.locator("[data-planned-by]")).toHaveAttribute("data-planned-by", "server");
  await expect(tower).toContainText(t("desktop.plannedByServer").replaceAll("{server}", "tower"));

  await tower.getByRole("button", { name: t("desktop.leave") }).click();
  const ask = page.getByRole("dialog");
  await expect(ask).toContainText(t("desktop.leaveAsk").replace("{server}", "tower"));
  await ask.getByRole("button", { name: t("desktop.leave") }).click();
  await expect(page.locator('[data-instance="member:m-tower"]')).toHaveCount(0);
  expect(calls.left).toBe(1);
});

test("the Pairing page of the settings leaves the server after asking", async ({ page }) => {
  const calls = await open(page, "/settings/pairing", "member");
  const joined = page.locator('[data-server="joined"]');
  await joined.getByRole("button", { name: t("desktop.leave") }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("desktop.leave") }).click();
  await expect(page.locator('[data-server="join"]')).toBeVisible();
  expect(calls.left).toBe(1);
});

test("restore lists the computer's backups and opens the restore window on one", async ({ page }) => {
  await open(page, "/restore");
  const list = page.getByTestId("restore-backups");
  for (const name of ["Desktop", "Documents", "Pictures"]) await expect(list.getByRole("button", { name: new RegExp(`^${name}`) })).toBeVisible();
  await expect(page.getByRole("searchbox").or(page.getByRole("textbox")).first()).toBeVisible();
  await expect(page.getByText(t("restorePage.otherSources"))).toHaveCount(0);
  await expect(page.getByText(t("restorePage.emergency"), { exact: true })).toHaveCount(0);

  await list.getByRole("button", { name: /^Documents/ }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: t("desktop.emergencyLink") }).click();
  await expect(page).toHaveURL(/emergency=access/);
  await expect(page.getByRole("dialog")).toBeVisible();
  expect((await overflow(page)).pan).toBe(0);
});

test("a folder holds the plans every folder shares, since there is no Schedule page", async ({ page }) => {
  await open(page, `/backups/files/${FILES_DOCS}?tab=settings`);
  const plans = page.locator("[data-desktop-plans]");
  await expect(plans.getByText(t("desktop.folderPlan"), { exact: true })).toBeVisible();
  await expect(plans.getByRole("switch", { name: t("settings.catchUpMissed") })).toBeVisible();
  await expect(plans.getByRole("switch", { name: t("desktop.copyPlan") })).toBeVisible();
  await page.getByRole("switch", { name: t("entry.settings.ownPlan"), exact: true }).click();
  await expect(plans.getByText(t("desktop.folderPlan"), { exact: true })).toHaveCount(0);
});

test("every step of the first start has the welcome's size and keeps its buttons in one place", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "a phone has no window to keep");
  for (const lang of ["en", "de"] as const) {
    const words = lang === "en" ? t : wordsDe;
    await stageDesktop(page, "first", { lang });
    await page.goto("/");
    const card = page.locator(".glim-signin-card");
    const skip = page.getByRole("button", { name: words("desk.skip") });
    await expect(page.locator("[data-start-picture]")).toBeVisible();
    await settle(page);
    const welcome = (await card.boundingBox())!;
    const welcomeSkip = (await skip.boundingBox())!;

    await page.getByRole("button", { name: new RegExp(`^${words("desk.join")}`) }).click();
    await expect(page.getByLabel(words("desk.joinLabel"))).toBeVisible();
    await settle(page);
    const join = (await card.boundingBox())!;
    expect(join, lang).toEqual(welcome);
    expect((await skip.boundingBox())!, lang).toEqual(welcomeSkip);
    const back = (await page.getByRole("button", { name: words("common.back"), exact: true }).boundingBox())!;
    expect(back.y, lang).toBe(welcomeSkip.y);
    expect(Math.round(back.x + back.width), lang).toBe(Math.round(welcome.x + welcome.width - (welcomeSkip.x - welcome.x)));
    await page.unrouteAll({ behavior: "ignoreErrors" });
  }
});

test("adding offers a folder or the whole disk and nothing a server has", async ({ page }) => {
  await open(page, "/backups");
  await page.getByRole("button", { name: t("folders.add") }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("button", { name: new RegExp(`^${t("backups.add.folder")}`) })).toBeVisible();
  await expect(dialog.getByRole("button", { name: new RegExp(`^${t("backups.add.disk")}`) })).toBeVisible();
  await expect(dialog).not.toContainText("ZFS");
  await expect(dialog).not.toContainText("/mnt");
});

test("adding offers the whole disk in a build with disk images", async ({ page }) => {
  test.skip(process.env.VITE_DISK_IMAGES !== "on", "a build without disk images opens the folder form straight away");
  await open(page, "/backups");
  await page.getByRole("button", { name: t("folders.add") }).click();
  await page.getByRole("dialog").getByRole("button", { name: new RegExp(`^${t("backups.add.disk")}`) }).click();
  await expect(page).toHaveURL(/\/disks\/sets\/new$/);
});

test("the first start leads a computer on its own to its first folder", async ({ page }) => {
  const calls = await open(page, "/", "first");
  await expect(page.getByRole("heading", { name: t("desk.startTitle") })).toBeVisible();
  await expect(page.getByTestId("desktop-sidebar")).toHaveCount(0);
  await page.getByRole("button", { name: new RegExp(`^${t("desk.alone")}`) }).click();

  await expect(page.getByText(t("desk.whatIntro"))).toBeVisible();
  await expect(page.getByRole("switch")).toHaveCount(0);
  await expect(page.getByRole("button", { name: new RegExp(`^${t("desk.pickDisk")}`) })).toBeVisible();
  await page.getByRole("button", { name: t("common.back"), exact: true }).click();
  await page.getByRole("button", { name: new RegExp(`^${t("desk.alone")}`) }).click();
  await page.getByRole("button", { name: new RegExp(`^${t("desk.pickFolder")}`) }).click();

  await expect(page).toHaveURL(/\/backups$/);
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(calls.started).toBe(1);
  expect((await overflow(page)).pan).toBe(0);
});

test("the first start leads to the whole disk", async ({ page }) => {
  test.skip(process.env.VITE_DISK_IMAGES !== "on", "a build without disk images leads to the folders alone");
  const calls = await open(page, "/", "first");
  await page.getByRole("button", { name: new RegExp(`^${t("desk.alone")}`) }).click();
  await page.getByRole("button", { name: new RegExp(`^${t("desk.pickDisk")}`) }).click();
  await expect(page).toHaveURL(/\/disks\/sets\/new$/);
  await expect(page.getByRole("heading", { name: t("desk.startTitle") })).toHaveCount(0);
  expect(calls.started).toBe(1);
});

test("the first start can be skipped from every screen", async ({ page }) => {
  for (const way of [null, "desk.join"] as const) {
    const calls = await open(page, "/", "first");
    if (way) await page.getByRole("button", { name: new RegExp(`^${t(way)}`) }).click();
    await page.getByRole("button", { name: t("desk.skip") }).click();
    await expect(page).toHaveURL(/\/backups$/);
    await expect(page.getByRole("link", { name: "Documents", exact: true })).toBeVisible();
    expect(calls.started).toBe(1);
    await page.unrouteAll({ behavior: "ignoreErrors" });
  }
});

test("the first start joins a server with its twelve words and then opens the app", async ({ page }) => {
  const calls = await open(page, "/", "first");
  await page.getByRole("button", { name: new RegExp(`^${t("desk.join")}`) }).click();
  const field = page.getByLabel(t("desk.joinLabel"));
  await field.fill("orbit velvet canyon timber lemon harvest river embark pilot meadow copper abandon");
  await page.getByRole("button", { name: t("pairing.join") }).click();
  await expect(page.getByRole("alert")).toHaveText(t("pairing.errChecksum"));

  await field.fill(PHRASE);
  await page.getByRole("button", { name: t("pairing.join") }).click();
  await expect(page.getByRole("heading", { name: t("desk.connectedTo").replace("{home}", "tower") })).toBeVisible();
  await expect(page.getByRole("status")).toHaveText(t("desk.joinedText").replaceAll("{home}", "tower"));
  await page.getByRole("button", { name: t("desk.continue") }).click();
  await expect(page).toHaveURL(/\/backups$/);
  expect(calls.joined[calls.joined.length - 1]).toBe(PHRASE);
  expect(calls.started).toBeGreaterThan(0);
});

test("the welcome stands in the middle of the window under the window's own bar", async ({ page }) => {
  await open(page, "/", "first");
  const card = page.locator(".glim-signin-card");
  await expect(page.locator("[data-start-picture]")).toBeVisible();
  const bar = page.getByRole("banner", { name: "BombVault" });
  for (const key of ["desk.windowMinimise", "desk.windowMaximise", "desk.windowClose"]) {
    await expect(bar.getByRole("button", { name: t(key) })).toBeVisible();
  }
  const barBox = (await bar.boundingBox())!;
  const box = (await card.boundingBox())!;
  const height = page.viewportSize()!.height;
  const above = box.y - (barBox.y + barBox.height);
  const below = height - (box.y + box.height);
  if (above > 16 && below > 16) expect(Math.abs(above - below)).toBeLessThan(4);
});

test("adding a folder offers its storage locations as plain buttons, without lines between the rows", async ({ page }) => {
  await open(page, "/backups");
  await page.getByRole("button", { name: t("folders.add"), exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: new RegExp(`^${t("backups.add.folder")}`) }).click();
  const places = dialog.locator("[data-location-buttons]");
  await expect(places).toBeVisible();
  await expect(places.getByRole("button")).not.toHaveCount(0);
  const name = (await places.getAttribute("aria-label"))!;
  await expect(dialog.getByRole("radiogroup", { name })).toHaveCount(0);
  await expect(dialog.getByRole("tablist", { name })).toHaveCount(0);
  await expect(dialog.locator(".divide-y")).toHaveCount(0);
  // The folder field keeps its label; the badge that said the same above it is gone.
  await expect(dialog.getByText(t("storage.folder"), { exact: true })).toHaveCount(1);

  // A chosen place keeps its provider's colour, and pressing it again lets it go.
  const b2 = places.getByRole("button", { name: "Backblaze B2" });
  const tile = await b2.evaluate((el) => getComputedStyle(el.closest("[data-location]")!).getPropertyValue("--provider-tile").trim());
  expect(tile).not.toBe("");
  await expect(b2).toHaveAttribute("aria-current", "true");
  await expect(b2).toHaveCSS("background-color", await page.evaluate((c) => {
    const probe = document.createElement("div");
    probe.style.color = c;
    document.body.append(probe);
    const rgb = getComputedStyle(probe).color;
    probe.remove();
    return rgb;
  }, tile));
  await b2.click();
  await expect(b2).not.toHaveAttribute("aria-current", "true");

  // A computer has no Synology index and no Unraid recycle bin.
  for (const line of ["@eaDir", ".Recycle.Bin"]) await expect(dialog.getByText(line, { exact: true })).toHaveCount(0);
  for (const line of [".DS_Store", "Thumbs.db", "desktop.ini"]) await expect(dialog.getByText(line, { exact: true })).toBeVisible();
});

test("a computer past its first start opens straight into the app", async ({ page }) => {
  await open(page, "/backups");
  await expect(page.getByRole("link", { name: "Documents", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: t("desk.startTitle") })).toHaveCount(0);
});

const SHOTS = process.env.DESKTOP_SHOTS;

test("pictures of the desktop app", async ({ page }, testInfo) => {
  test.skip(!SHOTS || testInfo.project.name !== "desktop-1280", "only when a folder for the pictures is named");
  test.setTimeout(180_000);
  mkdirSync(SHOTS!, { recursive: true });
  const pages: [string, string, DesktopMode][] = [
    ["folders", "/backups", "alone"],
    ["folder", `/backups/files/${encodeURIComponent("d0c5d0c5d0c5d0c5d0c5d0c5d0c5d0c5")}`, "alone"],
    ["storage", "/storage", "alone"],
    ["restore", "/restore", "alone"],
    ["settings", "/settings", "alone"],
    ["pairing", "/settings/pairing", "alone"],
    ["instances-alone", "/instances", "alone"],
    ["instances-member", "/instances", "member"],
    ["instances-planned", "/instances", "planned"],
  ];
  for (const [name, path, mode] of pages) {
    await stageDesktop(page, mode);
    await page.goto(path);
    await page.mouse.move(0, 0);
    await settle(page);
    await page.waitForTimeout(500);
    await page.screenshot({ path: join(SHOTS!, `desktop-${name}.png`), fullPage: true, animations: "disabled" });
    await page.unrouteAll({ behavior: "ignoreErrors" });
  }
});
