// Computers as nodes: a card per computer on Instances with its system, what
// holds its backups back and whether this server plans it, the window that
// adds one with the server's twelve words, its folders on the Backups list, a
// restore from one of its folders, and the tray window on the computer: its
// first start alone or with the words, the pause and a restore.
import { expect, test, type Page } from "@playwright/test";

import { stageDemo, words } from "./demo";
import { overflow } from "./entries";
import { DESKTOP, LAPTOP, stageComputers, stageDesk } from "./computers";
import { JOINER, NODES, PHRASE, stageNodes } from "./nodes";

const t = words("en");

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

async function open(page: Page, path: string, laptop: Parameters<typeof stageComputers>[1] = {}) {
  await stageDemo(page, { theme: "dark" });
  const nodes = await stageNodes(page);
  const calls = await stageComputers(page, laptop);
  await page.goto(path);
  return { ...calls, nodes };
}

const card = (page: Page, id: string) => page.locator(`[data-instance="node:${id}"]`);

/** How far the tray window pans sideways, which has no app shell around it. */
const pan = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);

test("a computer's card names its system, what holds it back and its folders plan alone", async ({ page }) => {
  await open(page, "/instances");
  const laptop = card(page, LAPTOP.id);
  await expect(laptop).toContainText(LAPTOP.name);
  await expect(laptop.getByText("Windows 11", { exact: true })).toBeVisible();
  await expect(laptop.locator("[data-node-waiting]")).toHaveAttribute("data-node-waiting", "battery");
  await expect(laptop).toContainText(t("nodes.wait.battery"));
  await expect(laptop.getByRole("button", { name: t("nodes.rejoin") })).toBeVisible();
  await expect(laptop.locator("[data-plan-switch]")).toHaveAttribute("data-plan-switch", "on");
  await expect(laptop.getByRole("button", { name: new RegExp(t("nav.containers")) })).toHaveCount(0);

  const desktop = card(page, DESKTOP.id);
  await expect(desktop.getByText("Ubuntu 24.04", { exact: true })).toBeVisible();
  await expect(desktop.locator("[data-node-waiting]")).toHaveCount(0);
  expect((await overflow(page)).pan).toBe(0);
});

test("a pause at the computer shows on its card as what holds it back", async ({ page }) => {
  await open(page, "/instances", { waiting: "paused" });
  const laptop = card(page, LAPTOP.id);
  await expect(laptop.locator("[data-node-waiting]")).toHaveAttribute("data-node-waiting", "paused");
  await expect(laptop).toContainText(t("nodes.wait.paused"));
});

test("every connected instance says what it is and its system under a name that stands alone", async ({ page }) => {
  await open(page, "/instances");
  const at = (key: string) => page.locator(`[data-instance="${key}"]`);
  const said = {
    self: `${t("nodes.kindServer")} · Unraid 7.2`,
    [`node:${NODES[0].id}`]: `${t("nodes.kindServer")} · Debian 12`,
    [`node:${LAPTOP.id}`]: `${t("nodes.kindComputer")} · Windows 11`,
    [`node:${DESKTOP.id}`]: `${t("nodes.kindComputer")} · Ubuntu 24.04`,
  };
  for (const [key, kind] of Object.entries(said)) {
    await expect(at(key).locator("[data-card-kind]")).toHaveText(kind);
    await expect(at(key).locator('[data-new="instances-full-names"] > span').first()).not.toContainText("·");
  }
  await expect(at("self")).toContainText(t("instances.thisInstance"));
  // The system moves to a line of its own whole rather than break.
  const lines = await at(`node:${NODES[1].id}`)
    .locator("[data-instance-os]")
    .evaluate((el) => el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight));
  expect(lines).toBeLessThan(1.5);
});

test("a computer joins with the server's twelve words and this server plans it from then on", async ({ page }) => {
  const calls = await open(page, "/instances");
  await page.getByRole("button", { name: t("instances.add"), exact: true }).first().click();
  const box = page.getByRole("dialog", { name: t("instances.add"), exact: true });
  await box.getByRole("radio", { name: new RegExp(`^${t("nodes.kindComputer")}`) }).click();
  await page.getByRole("button", { name: t("nodes.next") }).click();

  await expect(box).toContainText(t("nodes.joinComputer"));
  await expect(box.getByRole("button", { name: t("nodes.downloadWindows") })).toBeVisible();
  await expect(box.getByRole("button", { name: t("nodes.downloadLinux") })).toBeVisible();
  await box.getByRole("button", { name: t("pairing.show") }).click();
  await expect(box.getByTestId("node-phrase")).toContainText(PHRASE.split(" ")[11]);
  await expect(box).not.toContainText(/APP_KEY|NODE_HOME|bvnode1/);
  expect(calls.nodes.shown).toEqual(["computer"]);

  const computer = JOINER.computer;
  await expect(box.getByTestId("node-join")).toHaveText(t("nodes.joined").replace("{name}", computer.name), { timeout: 15_000 });
  await page.getByRole("button", { name: t("nodes.next") }).click();
  await expect(box.getByRole("switch", { name: t("nodes.planHere") })).toBeChecked();
  await expect(box.getByRole("radio", { name: new RegExp(`^${t("nodes.toNode")}`) })).toHaveCount(0);
  const address = page.getByLabel(t("nodes.address"));
  await address.fill("https://192.168.10.10:8443");
  await expect(page.getByTestId("node-away-warning")).toContainText("192.168.10.10");
  await address.fill("https://backup.tower.example.org");
  await expect(page.getByTestId("node-away-warning")).toHaveCount(0);
  expect((await overflow(page)).pan).toBe(0);
  await box.getByRole("button", { name: t("common.done") }).click();

  await expect(box).toHaveCount(0);
  expect(calls.nodes.planned).toEqual([{ id: computer.id, planned: true }]);
  expect(calls.nodes.scheduled).toEqual([{ id: computer.id, body: { files: "daily 12:30" } }]);
  expect(calls.nodes.placed.map((p) => p.id)).toEqual([computer.id]);
});

test("a computer that plans itself shows as a member until this server is let plan it", async ({ page }) => {
  const calls = await open(page, "/instances", { planned: false });
  const laptop = card(page, LAPTOP.id);
  await expect(laptop.locator("[data-plan-switch]")).toHaveAttribute("data-plan-switch", "off");
  await expect(laptop).toContainText(t("nodes.ownPlan"));
  await expect(laptop.getByTestId("node-schedule")).toHaveCount(0);
  await expect(laptop.getByRole("button", { name: t("nodes.editPlacement") })).toHaveCount(0);

  await laptop.getByRole("switch", { name: t("nodes.planHere") }).click();
  await expect(laptop.locator("[data-plan-switch]")).toHaveAttribute("data-plan-switch", "on");
  await expect(laptop.getByTestId("node-schedule")).toBeVisible();
  expect(calls.nodes.planned).toEqual([{ id: LAPTOP.id, planned: true }]);

  await laptop.getByRole("switch", { name: t("nodes.planHere") }).click();
  const ask = page.getByRole("dialog");
  await expect(ask).toContainText(t("nodes.planStopAsk").replace("{name}", LAPTOP.name));
  await ask.getByRole("button", { name: t("nodes.planStop") }).click();
  await expect(laptop.locator("[data-plan-switch]")).toHaveAttribute("data-plan-switch", "off");
  expect(calls.nodes.planned).toEqual([
    { id: LAPTOP.id, planned: true },
    { id: LAPTOP.id, planned: false },
  ]);
});

test("a computer's section on the Backups list holds its folders and says what holds it back", async ({ page }) => {
  await open(page, "/backups?kind=files");
  const section = page.locator(`[data-node-section="${LAPTOP.id}"]`);
  for (const name of ["Documents", "Pictures", "Desktop"]) {
    await expect(section.getByRole("link", { name, exact: true })).toBeVisible();
  }
  await expect(section).toContainText(t("nodes.wait.battery"));

  await page.goto("/backups?kind=container");
  await expect(page.locator(`[data-node-section="${LAPTOP.id}"]`)).toHaveCount(0);
});

test("a computer's folder goes back next to the original unless asked otherwise", async ({ page }) => {
  const calls = await open(page, `/nodes/${LAPTOP.id}/backups/files/f1d0c5a0f1d0c5a0f1d0c5a0f1d0c5a0`);
  await page.getByRole("button", { name: t("snapshots.restore") }).first().click();
  const box = page.getByRole("dialog");
  const beside = box.getByRole("radio", { name: new RegExp(`^${t("restoreWindow.beside")}`) });
  await expect(beside).toBeChecked();
  await expect(box.getByRole("radio", { name: new RegExp(`^${t("restore.mode.toFolder")}`) })).toBeVisible();
  await expect(box.getByRole("radio", { name: new RegExp(`^${t("restoreWindow.replace")}`) })).toBeVisible();
  await box.getByRole("button", { name: t("snapshots.restore") }).click();
  await expect(page.getByText(t("nodes.restoreStarted").replace("{name}", "Documents"))).toBeVisible();
  expect(calls.restored).toHaveLength(1);
  expect(calls.restored[0].body).toMatchObject({ target: "beside" });
});

test("over the original asks first and backs up what is there now", async ({ page }) => {
  const calls = await open(page, `/nodes/${LAPTOP.id}/backups/files/f1d0c5a0f1d0c5a0f1d0c5a0f1d0c5a0`);
  await page.getByRole("button", { name: t("snapshots.restore") }).first().click();
  const box = page.getByRole("dialog", { name: new RegExp(t("nodes.restoreFrom").replace("{time}", "")) });
  await box.getByRole("radio", { name: new RegExp(`^${t("restoreWindow.replace")}`) }).click();
  await box.getByRole("button", { name: t("snapshots.restore") }).click();
  const ask = page.getByRole("dialog").last();
  await expect(ask).toContainText("Documents");
  await ask.getByRole("button", { name: t("snapshots.restore") }).click();
  await expect.poll(() => calls.restored.length).toBe(1);
  expect(calls.restored[0].body).toMatchObject({ confirm: true, backupFirst: true });
});

test("the tray joins a server with its twelve words on the first start and says what holds the backup back", async ({ page }) => {
  await stageDemo(page, { theme: "dark" });
  const calls = await stageDesk(page, "first");
  await page.goto("/desk.html");
  await expect(page.getByRole("heading", { name: t("desk.startTitle") })).toBeVisible();
  await page.getByRole("button", { name: new RegExp(`^${t("desk.join")}`) }).click();

  const field = page.getByLabel(t("desk.joinLabel"));
  await field.fill("orbit velvet canyon timber lemon harvest river embark pilot meadow copper abandon");
  await page.getByRole("button", { name: t("pairing.join") }).click();
  await expect(page.getByRole("alert")).toHaveText(t("pairing.errChecksum"));

  await field.fill(PHRASE);
  await page.getByRole("button", { name: t("pairing.join") }).click();
  await expect(page.getByRole("heading", { name: t("desk.connectedTo").replace("{home}", "tower") })).toBeVisible();
  await expect(page.getByRole("status")).toHaveText(t("desk.joinedText").replaceAll("{home}", "tower"));
  expect(calls.joined[calls.joined.length - 1]).toBe(PHRASE);

  await page.getByRole("button", { name: t("desk.showStatus") }).click();
  await expect(page.locator("[data-desk-situation]")).toHaveAttribute("data-desk-situation", "battery");
  await expect(page.locator("[data-desk-planner]")).toHaveAttribute("data-desk-planner", "here");
  for (const name of ["Documents", "Pictures", "Desktop"]) {
    await expect(page.getByText(name, { exact: true })).toBeVisible();
  }
  expect(await pan(page)).toBeLessThanOrEqual(0);
});

test("the tray sets up a computer on its own with its folders, a place and a time", async ({ page }) => {
  await stageDemo(page, { theme: "dark" });
  const calls = await stageDesk(page, "first");
  await page.goto("/desk.html");
  await page.getByRole("button", { name: new RegExp(`^${t("desk.alone")}`) }).click();

  await expect(page.getByText("C:\\Users\\anna\\Documents")).toBeVisible();
  await page.getByRole("switch", { name: "Pictures" }).click();
  await page.getByRole("button", { name: t("nodes.next") }).click();
  await page.getByRole("radio", { name: /NAS/ }).click();
  await page.getByRole("button", { name: t("nodes.next") }).click();
  await page.getByRole("button", { name: t("common.done") }).click();

  await expect(page.locator("[data-desk-planner]")).toHaveAttribute("data-desk-planner", "here");
  expect(calls.alone).toEqual([{ folders: ["C:\\Users\\anna\\Documents", "C:\\Users\\anna\\Desktop"], target: "share-nas", time: "12:30" }]);
  expect(await pan(page)).toBeLessThanOrEqual(0);
});

test("the tray of a planned computer names the server that plans it and opens the app", async ({ page }) => {
  await stageDemo(page, { theme: "dark" });
  const calls = await stageDesk(page, "planned", "ok");
  await page.goto("/desk.html");
  await expect(page.locator("[data-desk-planner]")).toHaveAttribute("data-desk-planner", "home");
  await expect(page.locator("[data-desk-planner]")).toHaveText("tower");
  await page.getByRole("button", { name: t("desk.openApp") }).click();
  await expect.poll(() => calls.opened).toBe(1);
});

test("the tray pauses until resumed and resumes again", async ({ page }) => {
  await stageDemo(page, { theme: "dark" });
  const calls = await stageDesk(page, "member", "ok");
  await page.goto("/desk.html");
  await page.getByRole("button", { name: t("desk.pause") }).click();
  await page.getByRole("menuitem", { name: t("desk.pauseOpen") }).click();
  await expect(page.locator("[data-desk-situation]")).toHaveAttribute("data-desk-situation", "paused");
  await page.getByRole("button", { name: t("desk.resume") }).click();
  await expect(page.locator("[data-desk-situation]")).toHaveAttribute("data-desk-situation", "battery");
  expect(calls.paused).toEqual(["open", "off"]);
});

test("the tray brings a whole folder back next to the original", async ({ page }) => {
  await stageDemo(page, { theme: "dark" });
  const calls = await stageDesk(page, "member", "ok");
  await page.goto("/desk.html");
  await page.getByRole("tab", { name: t("desk.tab.restore") }).click();
  await expect(page.getByRole("checkbox", { name: "/C/Users/anna/Documents" })).toBeVisible();
  await expect(page.getByRole("radio", { name: new RegExp(`^${t("restoreWindow.beside")}`) })).toBeChecked();
  await page.getByRole("button", { name: t("desk.restoreAll") }).click();
  await expect(page.getByRole("status")).toHaveText(t("desk.restoreStarted"));
  expect(calls.restored).toHaveLength(1);
  expect(calls.restored[0].path).toBe("/api/files/sets/f1d0c5a0f1d0c5a0f1d0c5a0f1d0c5a0/restore");
  expect(calls.restored[0].body).toMatchObject({ target: "beside" });
  expect(await pan(page)).toBeLessThanOrEqual(0);
});
