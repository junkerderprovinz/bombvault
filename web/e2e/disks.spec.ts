// Whole disks and the system: the desktop app images Anna's disks, writes an
// image or one of its partitions back, makes the rescue stick, and opens an
// image for single files on the Restore page. The rescue stick's own screens
// find the backups again with the twelve words and the recovery code.
//
// DISKS_SHOTS=<folder> also writes a picture of each screen:
//
//   DISKS_SHOTS=../shots npx playwright test disks --project=desktop-1280
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { join } from "node:path";

import { words } from "./demo";
import { stageDesktop } from "./desktop";
import { DATA_DISK, NEW_DISK, RECOVERY_CODE, SYSTEM_DISK, SYSTEM_SET, stageDisks } from "./disks";
import { settle } from "./entries";
import { PHRASE } from "./nodes";

const t = words("en");

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

async function open(page: Page, path: string, pace?: number) {
  await stageDesktop(page, "alone");
  const calls = await stageDisks(page, { pace });
  await page.goto(path);
  return calls;
}

/** Picks a keep rule from its radios, or on a phone from the list they fold into. */
async function pickKeep(page: Page, name: string) {
  const list = page.locator("[data-listed]").filter({ hasText: t("storage.keep.custom") }).getByRole("combobox");
  if (await list.isVisible()) {
    await list.click();
    await page.getByRole("option", { name }).click();
  } else {
    await page.getByRole("radiogroup", { name: t("storage.keep.title") }).getByRole("radio", { name }).click();
  }
}

test("the desktop app lists its images beside the folders", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "the sidebar is the desktop's");
  await open(page, "/disks");
  await expect(page).toHaveURL(/\/backups$/);
  await expect(page.locator("[data-disk-set]")).toHaveCount(2);
  await expect(page.locator(`[data-disk-set="${SYSTEM_SET}"]`)).toContainText("Windows");
  await expect(page.locator("[data-rescue-state]")).toHaveAttribute("data-rescue-state", "warn");
  await page.locator(`[data-disk-set="${SYSTEM_SET}"]`).click();
  await expect(page).toHaveURL(new RegExp(`/disks/sets/${SYSTEM_SET}$`));
  await expect(page.getByTestId("desktop-sidebar").getByRole("link", { name: t("desktop.navBackup"), exact: true })).toHaveClass(/glim-active/);
});

test("the Restore page lists the images and writes one back", async ({ page }, testInfo) => {
  await open(page, "/restore");
  await page.getByTestId("restore-backups").getByRole("button", { name: /Windows/ }).click();
  await expect(page).toHaveURL(/\/disks\/restore\?/);
  expect(new URL(page.url()).searchParams.get("set")).toBe(SYSTEM_SET);
  const phone = testInfo.project.name.startsWith("mobile");
  await (phone
    ? page.locator(".glim-page-head").getByRole("link", { name: "Back" })
    : page.getByRole("button", { name: t("common.backTo").replace("{page}", t("nav.restore")) })
  ).click();
  await expect(page).toHaveURL(/\/restore$/);
});

test("a server sends the disk pages to its overview", async ({ page }) => {
  await page.goto("/disks");
  await expect(page).toHaveURL(/\/dashboard$/);
});

test("a new image takes the system disk, warns about BitLocker and can leave out the TPM", async ({ page }) => {
  const calls = await open(page, "/disks/sets/new");
  await page.getByRole("checkbox", { name: "Samsung SSD 990 PRO 1TB" }).click();
  await expect(page.locator('[data-spot="disks-bitlocker"]')).toContainText(t("disks.bitlockerNotice"));
  await expect(page.locator("[data-partition-bar]").first()).toBeVisible();
  await page.getByRole("switch", { name: t("disks.noTpm") }).click();

  await expect(page.getByText("Keeps 4 weekly, 6 monthly.")).toBeVisible();
  await pickKeep(page, t("storage.keep.long"));
  await expect(page.getByText("Keeps 8 weekly, 12 monthly, 2 yearly.")).toBeVisible();

  await page.getByRole("button", { name: t("disks.create") }).click();
  await expect(page).toHaveURL(/\/disks\/sets\/[^n]/);
  expect(calls.saved).toHaveLength(1);
  expect(calls.saved[0]).toMatchObject({ disks: [SYSTEM_DISK], noTpm: true, keep: [0, 0, 8, 12, 2] });
});

test("a stored set with the image counts shows Balanced, not custom values", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "the radios fold into a list on a phone");
  await open(page, `/disks/sets/${SYSTEM_SET}?tab=settings`);
  const keep = page.getByRole("radiogroup", { name: t("storage.keep.title") });
  await expect(keep.getByRole("radio", { name: t("storage.keep.balanced") })).toHaveAttribute("aria-checked", "true");
  await expect(page.getByText("Keeps 4 weekly, 6 monthly.")).toBeVisible();
});

test("a Linux disk on LVM offers the block image", async ({ page }) => {
  await open(page, "/disks/sets/new");
  await page.getByRole("checkbox", { name: "Crucial P3 500GB" }).click();
  const mode = page.locator('[data-spot="disks-linux-mode"]');
  const block = mode.getByRole("button", { name: t("disks.linux.block") });
  await expect(block).toBeEnabled();
  await block.click();
  await expect(block).toHaveAttribute("aria-pressed", "true");
  await expect(mode.getByRole("button", { name: t("disks.linux.files") })).toHaveAttribute("aria-pressed", "false");
});

test("a set's storage locations stand side by side as buttons with their marks", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("mobile"), "a phone stacks them");
  await open(page, `/disks/sets/${SYSTEM_SET}?tab=settings`);
  const places = page.getByRole("group", { name: t("disks.whereTitle") });
  await expect(places.getByRole("button")).not.toHaveCount(0);
  await expect(places.locator('[aria-current="true"]')).toHaveCount(1);
  const [first, second] = await places.getByRole("button").all();
  const a = await first.boundingBox();
  const b = second && (await second.boundingBox());
  if (b) expect(Math.abs(a!.y - b.y)).toBeLessThan(4);
});

test("writing an image back refuses the running disk and overwrites the target on the second click", async ({ page }) => {
  const calls = await open(page, `/disks/restore?set=${SYSTEM_SET}`, 0.5);
  await page.getByRole("button", { name: t("disks.next") }).click();

  const running = page.getByRole("radio", { name: "Samsung SSD 990 PRO 1TB" });
  await expect(running).toBeDisabled();
  await expect(page.locator('[data-spot="disks-target"]')).toContainText(t("disks.refuse.running"));
  await page.getByRole("radio", { name: "Samsung SSD 990 EVO Plus 2TB" }).click();
  await page.getByRole("button", { name: t("disks.next") }).click();

  await expect(page.getByRole("switch", { name: t("disks.grow") })).toBeChecked();
  await expect(page.getByRole("switch", { name: t("disks.noTpmRestore") })).toBeChecked();
  await page.getByRole("button", { name: t("disks.next") }).click();

  await expect(page.locator('[data-spot="disks-dry-run"]')).toContainText(t("disks.plan.grow"));
  const start = page.getByRole("button", { name: t("disks.startRestore") });
  await expect(page.locator("#disk-confirm")).toHaveCount(0);
  await start.click();
  await expect(page.getByRole("button", { name: t("confirmButton.overwrite") })).toBeVisible();
  expect(calls.started).toEqual([]);
  await page.getByRole("button", { name: t("confirmButton.overwrite") }).click();

  await expect(page.locator('[data-spot="disks-done"]')).toContainText(t("disks.doneApp").replace("{target}", "Samsung SSD 990 EVO Plus 2TB"), { timeout: 15_000 });
  await expect(page.locator('[data-spot="disks-done"]')).toContainText(t("disks.doneBitlocker"));
  await expect(page.locator('[data-spot="disks-done"]')).toContainText(t("disks.unfilled.notHere").replace("{name}", "C: Windows"));
  expect(calls.started).toEqual([{ typed: "Samsung SSD 990 EVO Plus 2TB", target: NEW_DISK, quick: false, noTpm: true }]);
});

test("one partition of an image goes back onto a partition of another disk", async ({ page }) => {
  const calls = await open(page, `/disks/restore?set=${SYSTEM_SET}`, 0.5);
  await page.getByRole("radio", { name: t("disks.partition.one") }).click();
  await page.getByRole("radio", { name: /C: Windows/ }).click();
  await page.getByRole("button", { name: t("disks.next") }).click();

  await page.getByRole("radio", { name: "Samsung SSD 990 PRO 1TB" }).click();
  await page.getByRole("button", { name: t("disks.next") }).click();
  const onto = page.locator('[data-spot="disks-onto"]');
  await expect(onto.getByRole("radio", { name: /C: Windows/ })).toBeDisabled();
  await expect(onto).toContainText(t("disks.partition.refuse.system"));
  await expect(onto.getByRole("radio", { name: /EFI/ })).toBeDisabled();
  await expect(onto).toContainText(t("disks.partition.refuse.inUse"));
  await page.getByRole("button", { name: t("common.back"), exact: true }).click();

  await page.getByRole("radio", { name: "WD Blue SN580 2TB" }).click();
  await page.getByRole("button", { name: t("disks.next") }).click();
  await expect(onto.getByRole("radio", { name: /D: Daten/ })).toContainText(t("disks.partition.fits"));
  await onto.getByRole("radio", { name: /D: Daten/ }).click();
  await page.getByRole("button", { name: t("disks.next") }).click();

  await expect(page.locator('[data-spot="disks-dry-run"]')).toContainText(t("disks.partition.plan.grow").replace("{onto}", "D: Daten"));
  await expect(page.getByText(t("disks.partition.plan.overwrite").replace("{onto}", "D: Daten").replace("{target}", "WD Blue SN580 2TB"))).toBeVisible();
  const start = page.getByRole("button", { name: t("disks.partition.start") });
  await expect(page.locator("#disk-confirm")).toHaveCount(0);
  await start.click();
  await expect(page.getByRole("button", { name: t("confirmButton.overwrite") })).toBeVisible();
  expect(calls.partitions).toEqual([]);
  await page.getByRole("button", { name: t("confirmButton.overwrite") }).click();

  const done = page.locator('[data-spot="disks-done"]');
  await expect(done).toContainText(t("disks.partition.done").replace("{onto}", "D: Daten").replace("{target}", "WD Blue SN580 2TB"), { timeout: 15_000 });
  await expect(done).toContainText(t("disks.unfilled.notHere").replace("{name}", "C: Windows"));
  expect(calls.partitions).toEqual([{ typed: "WD Blue SN580 2TB", partition: "p3", target: DATA_DISK, onto: "p2" }]);
});

test("the rescue stick page warns about an old stick and writes a new one", async ({ page }) => {
  const calls = await open(page, "/disks/rescue", 0.5);
  await expect(page.locator('[data-spot="rescue-old-stick"]')).toBeVisible();
  await page.getByRole("button", { name: t("rescue.media.download") }).click();
  await expect(page.getByText(t("rescue.media.verified"), { exact: true })).toBeVisible({ timeout: 15_000 });
  await page.getByRole("button", { name: t("rescue.media.write") }).click();
  const warn = t("rescue.media.writeWarn").replace("{stick}", "SanDisk Ultra Fit 32GB (F:)");
  await expect(page.getByText(warn, { exact: true })).toBeVisible();
  expect(calls.written).toHaveLength(0);
  await page.getByRole("button", { name: t("rescue.media.overwriteAsk") }).click();
  await expect(page.getByText(t("rescue.media.done"))).toBeVisible({ timeout: 15_000 });
  expect(calls.written).toHaveLength(1);
});

test("the stick finds the backups with the twelve words and the recovery code", async ({ page }) => {
  const calls = await open(page, "/rescue");
  await expect(page.getByRole("heading", { name: t("rescue.welcome") })).toBeVisible();
  await page.locator('[data-task="restore"]').click();
  await page.locator("#rescue-phrase").fill(PHRASE);
  await page.locator("#find-code").fill("AAAAA-BBBBB-CCCCC-DDDDD");
  await page.getByRole("button", { name: t("rescue.find.go") }).click();
  await expect(page.getByText(t("rescue.found.title"))).toBeVisible();
  await page.getByRole("button", { name: t("disks.next") }).click();
  await expect(page.getByRole("alert")).toHaveText(t("rescue.refuse.code"));

  await page.locator("#find-code").fill(RECOVERY_CODE);
  await page.getByRole("button", { name: t("rescue.find.go") }).click();
  await expect(page.getByText(t("rescue.found.title"))).toBeVisible();
  await page.getByRole("button", { name: t("disks.next") }).click();
  await expect(page.getByText(t("rescue.open.waiting").replace("{member}", "Unraid im Keller"))).toBeVisible();

  // The member allows the request after two more questions, three seconds apart.
  await expect(page.locator("[data-restore-wizard]")).toBeVisible({ timeout: 15_000 });
  await page.getByRole("button", { name: t("disks.next") }).click();
  await expect(page.getByRole("radio", { name: "SanDisk Ultra Fit 32GB" })).toBeDisabled();
  await expect(page.getByRole("radio", { name: "Samsung SSD 990 PRO 1TB" })).toBeEnabled();
  expect(calls.found.map((f) => f.way)).toEqual(["phrase", "phrase"]);
  expect(calls.opened.map((o) => o.ask)).toEqual([true, true, false, false]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
});

test("a device on the network reaches the stick with its PIN", async ({ page }) => {
  await open(page, "/rescue/lan");
  await expect(page.locator("[data-rescue-console]")).toContainText(t("rescue.lan.noScreen"));
  await page.goto("/rescue/pin");
  const go = page.getByRole("button", { name: t("rescue.pin.go") });
  await expect(go).toBeDisabled();
  await page.locator("#rescue-pin").fill("482913");
  await go.click();
  await expect(page).toHaveURL(/\/rescue$/);
});

test("single files come out of an image on the Restore page", async ({ page }) => {
  const calls = await open(page, `/disks/sets/${SYSTEM_SET}`);
  await page.getByRole("button", { name: t("disks.browse") }).first().click();
  await expect(page).toHaveURL(/\/restore\?image=/);
  const browser = page.locator("[data-image-browser]");
  await expect(browser).toBeVisible();
  await browser.getByRole("button", { name: "expand" }).first().click();
  await expect(browser.getByRole("checkbox", { name: "/C: Windows/Users" })).toBeVisible();
  await browser.getByRole("checkbox").first().click();
  await browser.getByRole("textbox").last().fill("C/Users/anna/Downloads");
  await browser.getByRole("button", { name: /Copy/ }).click();
  await expect(page.getByText(/copied to C\/Users\/anna\/Downloads/)).toBeVisible();
  expect(calls.extracted).toHaveLength(1);
});

test("the image check runs from the set's verify tab", async ({ page }) => {
  const calls = await open(page, `/disks/sets/${SYSTEM_SET}?tab=verify`);
  await expect(page.locator('[data-drill="boot"]')).toContainText(t("disks.drill.boot"));
  await page.getByRole("button", { name: t("disks.drill.imageRun") }).click();
  await expect.poll(() => calls.drills).toEqual(["image"]);
  await expect(page.locator('[data-drill="image"]')).toContainText(t("disks.drill.found.registry"));
});

test("the start test runs on the server and shows the screen it saw", async ({ page }) => {
  const calls = await open(page, `/disks/sets/${SYSTEM_SET}?tab=verify`);
  const card = page.locator('[data-drill="boot"]');
  await expect(card.getByRole("img", { name: t("disks.drill.bootScreenAlt") })).toBeVisible();
  await card.getByRole("button", { name: t("disks.drill.bootRun") }).click();
  await expect(card).toContainText(t("disks.drill.bootRunning"));
  await expect.poll(() => calls.drills).toEqual(["boot"]);
  await expect(card).not.toContainText(t("disks.drill.bootRunning"), { timeout: 10_000 });
  await expect(card).toContainText(/Started on tower/);
  await expect(page.getByText(t("disks.drill.bootDone"))).toBeVisible();
});

test("the start test says plainly why this setup cannot run it", async ({ page }) => {
  await stageDesktop(page, "alone");
  await stageDisks(page, { bootWhy: "no-server" });
  await page.goto(`/disks/sets/${SYSTEM_SET}?tab=verify`);
  const card = page.locator('[data-drill="boot"]');
  await expect(card).toContainText(t("disks.drill.whyNoServer"));
  await expect(card.getByRole("button", { name: t("disks.drill.bootRun") })).toBeDisabled();
});

test("the app sets up the disk helper once and takes a no for an answer", async ({ page }) => {
  await stageDesktop(page, "alone");
  const calls = await stageDisks(page, { imager: "missing", installs: [{ ok: false, reason: "refused", error: "turned down" }] });
  await page.goto(`/disks/sets/${SYSTEM_SET}`);
  const card = page.locator("[data-imager]");
  await expect(card).toContainText(t("disks.imager.why"));
  await expect(card).toContainText(t("disks.imager.promptWindows"));
  await card.getByRole("button", { name: t("disks.imager.install") }).click();
  await expect(card).toContainText(t("disks.imager.refused"));
  await card.getByRole("button", { name: t("disks.imager.retry") }).click();
  await expect(page.getByText(t("disks.imager.ready"))).toBeVisible();
  await expect(card).toHaveCount(0);
  expect(calls.imagerInstalls).toBe(2);
});

test("an account that is no administrator learns who can set the helper up", async ({ page }) => {
  await stageDesktop(page, "alone");
  await stageDisks(page, { imager: "admins-only" });
  await page.goto("/disks/restore");
  const card = page.locator("[data-imager]");
  await expect(card).toContainText(t("disks.imager.adminsOnly"));
  await expect(card.getByRole("button")).toHaveCount(0);
});

const SHOTS = process.env.DISKS_SHOTS;

test("pictures of the disk screens", async ({ page }, testInfo) => {
  test.skip(!SHOTS || testInfo.project.name !== "desktop-1280", "only when a folder for the pictures is named");
  test.setTimeout(180_000);
  mkdirSync(SHOTS!, { recursive: true });
  const pages: [string, string][] = [
    ["list", "/backups"],
    ["set-images", `/disks/sets/${SYSTEM_SET}`],
    ["set-settings", `/disks/sets/${SYSTEM_SET}?tab=settings`],
    ["set-verify", `/disks/sets/${SYSTEM_SET}?tab=verify`],
    ["new", "/disks/sets/new"],
    ["restore", `/disks/restore?set=${SYSTEM_SET}`],
    ["rescue-media", "/disks/rescue"],
    ["restore-list", "/restore"],
    ["rescue", "/rescue"],
    ["rescue-lan", "/rescue/lan"],
    ["rescue-pin", "/rescue/pin"],
  ];
  for (const [name, path] of pages) {
    await open(page, path);
    await page.mouse.move(0, 0);
    await settle(page);
    await page.waitForTimeout(500);
    await page.screenshot({ path: join(SHOTS!, `disks-${name}.png`), fullPage: true, animations: "disabled" });
    await page.unrouteAll({ behavior: "ignoreErrors" });
  }
});
