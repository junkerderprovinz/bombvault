// Every horizontal selector is as wide as its segments: the Theme picker and
// the overview's calendar strip stand for the ones that have a card to
// themselves, a filter of the Backups list for the ones beside a caption.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { EVERY_KIND, MOBILE_PROJECTS, stageEntries } from "./entries";
import { blockServerLook } from "./serverLook";

// A test can end while a route handler still waits on the real server. Closing
// the context then disposes the response it is about to read, and Playwright
// fails a test that already passed, so what the handler throws is dropped.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

async function stage(page: Page): Promise<void> {
  await blockServerLook(page);
  await page.addInitScript(() => window.localStorage.setItem("bv-lang", "en"));
  await page.route("**/api/settings", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    const response = await route.fetch();
    const body = await response.json();
    await route.fulfill({ response, json: { ...body, settings: { ...body.settings, receiverEnabled: true, fleetEnabled: true, pullEnabled: true } } });
  });
}

const CARD = ".glim-notch-card, .glim-panel, .glim-card";

/** The track's width beside its segments' and the content box of its card or row. */
function widths(strip: Locator, around: string): Promise<{ track: number; segments: number; box: number }> {
  return strip.evaluate((el, around) => {
    const inside = (e: Element) => {
      const style = getComputedStyle(e);
      return parseFloat(style.paddingLeft) + parseFloat(style.paddingRight);
    };
    const box = el.parentElement!.closest(around)!;
    const tabs = [...el.querySelectorAll("[role=tab]")].map((tab) => tab.getBoundingClientRect());
    return {
      track: el.getBoundingClientRect().width,
      segments: Math.max(...tabs.map((r) => r.right)) - Math.min(...tabs.map((r) => r.left)) + inside(el),
      box: box.clientWidth - inside(box),
    };
  }, around);
}

test("a selector alone in its card is as wide as its segments", async ({ page }, testInfo) => {
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "desktop-only: a phone's strips can need the whole row");
  await stage(page);
  // The calendar is one of the cards a browser starts without.
  await page.addInitScript(() =>
    window.localStorage.setItem(
      "bombvault.dashboardLayout",
      JSON.stringify({ v: 2, order: ["heatmap"], hidden: [], widths: { heatmap: 6 }, heights: {} }),
    ),
  );

  await page.goto("/settings/look");
  const theme = page.getByRole("tablist", { name: "Theme" });
  await expect(theme).toBeVisible();
  const picker = await widths(theme, CARD);
  expect(picker.track, JSON.stringify(picker)).toBeLessThan(picker.box - 20);
  expect(Math.abs(picker.track - picker.segments), JSON.stringify(picker)).toBeLessThanOrEqual(2);

  // At 768px the calendar's six sections do not fit one row and it is a
  // dropdown.
  if (testInfo.project.name === "desktop-768") return;
  await page.goto("/dashboard");
  const history = page.getByRole("tablist", { name: "Calendar" });
  await expect(history).toBeVisible();
  const calendar = await widths(history, CARD);
  expect(calendar.track, JSON.stringify(calendar)).toBeLessThan(calendar.box - 20);
  expect(Math.abs(calendar.track - calendar.segments), JSON.stringify(calendar)).toBeLessThanOrEqual(2);
});

test("a selector under its label on a phone ends where its segments do", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "phone-only: a wide row keeps the label beside the strip");
  await stage(page);

  await page.goto("/settings/look");
  const speed = page.getByRole("tablist", { name: "Speeds in" });
  await expect(speed).toBeVisible();
  const { track, segments, box } = await widths(speed, CARD);
  expect(track, `${track} of ${box}`).toBeLessThan(box - 20);
  expect(Math.abs(track - segments), `${track} around ${segments}`).toBeLessThanOrEqual(2);
  const [strip, label] = await speed.evaluate((el) =>
    [el, el.closest("[data-field-row]")!.firstElementChild!].map((e) => e.getBoundingClientRect().left),
  );
  expect(strip, "it starts under its label").toBeCloseTo(label, 0);
});

test("a page-level tab strip never wraps", async ({ page }, testInfo) => {
  // backup-entry.spec.ts covers the same strip at phone width.
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "desktop-only: backup-entry.spec.ts covers the phone scale");
  await stageEntries(page, EVERY_KIND);

  await page.goto("/backups/vm/win11");
  const tabs = page.getByRole("tablist", { name: "Windows 11" });
  await expect(tabs).toBeVisible();
  expect(await tabs.evaluate((el) => getComputedStyle(el).flexWrap)).toBe("nowrap");
  const tops = await tabs.getByRole("tab").evaluateAll((els) => new Set(els.map((el) => Math.round(el.getBoundingClientRect().top))).size);
  expect(tops, "the tabs share one row").toBe(1);
});

test("a selector beside its caption hugs its segments", async ({ page }) => {
  await stageEntries(page, EVERY_KIND);

  await page.goto("/backups");
  await page.getByRole("button", { name: "Filters" }).click();
  const schedule = page.getByRole("tablist", { name: "Schedule" });
  await expect(schedule).toBeVisible();
  // The strip shares its row with its caption, so a strip that spanned the
  // row would take all of it and drop under the caption.
  const scheduleWidths = await widths(schedule, "*");
  expect(scheduleWidths.track, JSON.stringify(scheduleWidths)).toBeLessThan(scheduleWidths.box - 20);
});

test("picking the free PayPal amount leaves the amounts where they are", async ({ page }) => {
  await stage(page);
  await page.route("https://www.paypal.com/**", (route) => route.abort());
  await page.goto("/settings/info");
  await page.getByRole("button", { name: "PayPal" }).click();
  const free = page.getByRole("dialog").getByRole("tab", { name: "Other amount" });
  await expect(free).toBeVisible();
  const before = (await free.boundingBox())!;

  await free.click();
  const field = page.getByRole("textbox", { name: "Other amount" });
  await expect(field).toBeFocused();
  const after = (await page.locator(".glim-give-free").boundingBox())!;
  expect(Math.abs(after.x - before.x), JSON.stringify({ before, after })).toBeLessThanOrEqual(1);
  expect(Math.abs(after.width - before.width), JSON.stringify({ before, after })).toBeLessThanOrEqual(1);
});

test("a VM's method strip keeps its size through a save", async ({ page }, testInfo) => {
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "the phone renders the same component");
  await stageEntries(page, EVERY_KIND);
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/vms/win11", async (route) => {
    if (route.request().method() !== "PATCH") return route.continue();
    await held;
    await route.fulfill({ json: { ok: true } });
  });

  await page.goto("/backups/vm/win11?tab=settings");
  const strip = page.getByRole("tablist", { name: "Method", exact: true });
  await expect(strip).toBeVisible();
  const width = () => strip.evaluate((el) => el.getBoundingClientRect().width);
  const before = await width();

  await strip.getByRole("tab", { name: "Live snapshot" }).click();
  await expect(strip.getByRole("tab", { name: "Live snapshot" })).toBeDisabled();
  expect(await width(), "while saving").toBeCloseTo(before, 0);
  release();
  await expect(strip.getByRole("tab", { name: "Live snapshot" })).toBeEnabled();
  // The strip measures itself again in a resize callback, a frame or two on.
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  expect(await width(), "after saving").toBeCloseTo(before, 0);
});
