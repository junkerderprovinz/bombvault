// The desktop app: BombVault on one computer, with its folders, storage
// locations, schedule, restore, instances and settings and nothing a server
// has besides. Its first start asks whether the computer backs up on its own
// or joins a server. Its Instances page holds this computer and the server it
// joined with the server's twelve words, or the field to join one.
//
// DESKTOP_SHOTS=<folder> also writes a picture of each page:
//
//   DESKTOP_SHOTS=../shots npx playwright test desktop-mode --project=desktop-1280
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { join } from "node:path";

import { words } from "./demo";
import { stageDesktop, type DesktopMode } from "./desktop";
import { overflow, settle } from "./entries";
import { PHRASE } from "./nodes";

const t = words("en");

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

async function open(page: Page, path: string, mode: DesktopMode = "alone") {
  const calls = await stageDesktop(page, mode);
  await page.goto(path);
  return calls;
}

const OFFERED = ["nav.files", "storage.title", "settings.schedule", "nav.restore", "instances.title", "nav.settings"];
const SERVER_ONLY = ["nav.overview", "nav.anomalies", "backups.title", "hostSnap.title", "nav.containers", "nav.vms"];

test("the navigation offers what one computer needs and nothing a server has", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "the sidebar is the desktop's");
  await open(page, "/backups");
  const nav = page.getByTestId("desktop-sidebar");
  for (const key of OFFERED) await expect(nav.getByRole("link", { name: t(key), exact: true })).toBeVisible();
  for (const key of SERVER_ONLY) await expect(nav.getByRole("link", { name: t(key), exact: true })).toHaveCount(0);

  await nav.getByRole("link", { name: t("settings.schedule"), exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/schedules$/);
  await expect(nav.getByRole("link", { name: t("settings.schedule"), exact: true })).toHaveAttribute("aria-current", "page");
  await expect(nav.getByRole("link", { name: t("nav.settings"), exact: true })).not.toHaveAttribute("aria-current", "page");
});

test("the phone's bar holds the folders, the schedule, restore and settings", async ({ page }, testInfo) => {
  test.skip(!testInfo.project.name.startsWith("mobile"), "the bar is the phone's");
  await open(page, "/backups");
  const bar = page.getByRole("navigation").last();
  for (const key of ["nav.files", "settings.schedule", "nav.restore", "nav.settings"]) {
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
  for (const key of ["settings.tab.general", "settings.schedule", "storage.title", "settings.tab.security"]) {
    await expect(page.getByRole("link", { name: new RegExp(`^${t(key)}`) }).first()).toBeVisible();
  }
  for (const key of ["pairing.title", "settings.tab.integrations", "settings.tab.apps", "hostSnap.title"]) {
    await expect(page.getByRole("link", { name: new RegExp(`^${t(key)}$`) })).toHaveCount(0);
  }
  await page.goto("/settings/pairing");
  await expect(page).toHaveURL(/\/settings(\/general)?$/);
});

test("a computer on its own joins a server with the server's twelve words and keeps its plan", async ({ page }) => {
  const calls = await open(page, "/instances");
  const self = page.locator('[data-instance="self"]');
  await expect(self.locator("[data-card-kind]")).toHaveText(`${t("nodes.kindComputer")} · Windows 11`);
  await expect(self).toContainText("Arbeitslaptop");

  const join = page.locator('[data-instance="join"]');
  await expect(join).toContainText(t("desktop.joinIntro"));
  const field = join.getByRole("textbox", { name: t("desk.joinLabel") });
  await field.fill("orbit velvet canyon timber lemon harvest river embark pilot meadow copper abandon");
  await join.getByRole("button", { name: t("pairing.join") }).click();
  await expect(join.getByRole("alert")).toHaveText(t("pairing.errChecksum"));

  await field.fill(PHRASE);
  await join.getByRole("button", { name: t("pairing.join") }).click();
  await expect(page.getByText(t("desktop.joined").replace("{server}", "tower"))).toBeVisible();
  const tower = page.locator('[data-instance="member:m-tower"]');
  await expect(tower.locator("[data-planned-by]")).toHaveAttribute("data-planned-by", "here");
  await expect(tower).toContainText(t("desktop.plansItself").replaceAll("{server}", "tower"));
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
  await expect(page.locator('[data-instance="join"]')).toBeVisible();
  expect(calls.left).toBe(1);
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
  const calls = await open(page, "/", "first");
  await page.getByRole("button", { name: new RegExp(`^${t("desk.alone")}`) }).click();
  await page.getByRole("button", { name: new RegExp(`^${t("desk.pickDisk")}`) }).click();
  await expect(page).toHaveURL(/\/disks$/);
  await expect(page.getByRole("heading", { name: t("desk.startTitle") })).toHaveCount(0);
  expect(calls.started).toBe(1);
});

test("the first start can be skipped from every screen", async ({ page }) => {
  for (const way of [null, "desk.alone", "desk.join"] as const) {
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
    ["schedule", "/settings/schedules", "alone"],
    ["restore", "/restore", "alone"],
    ["settings", "/settings", "alone"],
    ["general", "/settings/general", "alone"],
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
