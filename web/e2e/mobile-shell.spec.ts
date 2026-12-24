// The app's chrome against the real binary: the bottom bar on a phone, the
// sidebar on a desktop, each once and never both. The bar holds four
// destinations, and everything else a phone reaches opens from Settings, whose
// gear stands in the page's head.
//
// The harness DB has sign-in switched off, so Sign out must be on neither
// surface here. What it does when sign-in is on is covered by the DOM tests.
//
// Branching on the Playwright project name (rather than a viewport probe in
// the test) keeps every assertion honest about which contract each project
// verifies.
//
// The count tests stage a coverage report, the one input of the Overview count
// a fresh instance can be given without a backup, and read the colours the
// browser computed: the pairing lives in index.css, which jsdom does not apply.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { blockServerLook } from "./serverLook";

// The two device projects from playwright.config.ts. Everything else is a
// desktop project.
const MOBILE_PROJECTS = new Set(["mobile-iphone", "mobile-android"]);

// The look's truth lives on the server (displayPrefs.ts, #191): at boot the
// page adopts the harness DB's stored display prefs, bv-lang included. The
// DATA_DIR is wiped before every run, not per worker (playwright.config.ts's
// wipe-then-boot webServer command), so nothing survives from a previous
// run; but all four projects still share that one server for the whole run,
// so a locale any worker PUTs would rewrite every localized label for the
// workers that boot after it ("Backups" -> "Sicherungen"). So every test cuts the
// boot-time reconciliation fetch: sync()'s fetch failing is the app's own
// documented degradation path ("offline: the cache is the look"), which
// keeps every worker on the harness default locale regardless of what its
// siblings do, with nothing PUT back to the shared server.
async function bootWithoutServerLook(page: Page): Promise<void> {
  await blockServerLook(page);
  await page.goto("/dashboard");
}

test("chrome switches with the viewport: bar on mobile, Sidebar on desktop", async ({ page }, testInfo) => {
  await bootWithoutServerLook(page);
  if (MOBILE_PROJECTS.has(testInfo.project.name)) {
    // Mobile: the bottom bar is present exactly once, the desktop Sidebar is
    // not in the DOM at all, and main is the scroller.
    await expect(page.getByTestId("bottom-nav")).toBeVisible();
    await expect(page.getByTestId("bottom-nav")).toHaveCount(1);
    await expect(page.getByTestId("desktop-sidebar")).toHaveCount(0);
    await expect(page.locator("#bv-main")).toHaveCount(1);
  } else {
    // Desktop: today's shell, untouched: Sidebar visible, zero bars.
    await expect(page.getByTestId("desktop-sidebar")).toBeVisible();
    await expect(page.getByTestId("bottom-nav")).toHaveCount(0);
  }
});

test("the bar renders four destinations and nothing else", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: bar exactness is the mobile contract");
  await bootWithoutServerLook(page);
  const bar = page.getByTestId("bottom-nav");
  const slots = bar.locator("div.h-14 > *");
  await expect(slots).toHaveCount(4);
  // The slots show glyphs, each named after its page. Overview may carry a
  // count after its name.
  const links = bar.getByRole("link");
  await expect(links).toHaveCount(4);
  for (const [i, name] of [/^Overview/, "Backups", "Restore", "Storage locations"].entries()) {
    await expect(links.nth(i)).toHaveAccessibleName(name);
  }
  await expect(bar.getByRole("button")).toHaveCount(0);
});

test("each bar slot leads to its page and reads as current there", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the bar exists below the breakpoint");
  await bootWithoutServerLook(page);
  const bar = page.getByTestId("bottom-nav");
  for (const [name, path] of [
    ["Backups", "/backups"],
    ["Restore", "/restore"],
    ["Storage locations", "/storage"],
    ["Overview", "/dashboard"],
  ] as const) {
    await bar.getByRole("link", { name }).click();
    await expect(page).toHaveURL(new RegExp(`${path}(/|$)`));
    await expect(bar.getByRole("link", { name })).toHaveAttribute("aria-current", "page");
    await expect(bar.locator('[aria-current="page"]')).toHaveCount(1);
  }
});

test("every main page has the gear and the search, and Settings leads back to the page it was opened from", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the head stands below the breakpoint");
  await bootWithoutServerLook(page);
  const head = page.locator(".glim-page-head").filter({ visible: true });
  for (const path of ["/storage", "/restore", "/backups"]) {
    await page.getByTestId("bottom-nav").locator(`a[href$="${path}"]`).click();
    await expect(page).toHaveURL(new RegExp(`${path}$`));
    await expect(head.getByRole("button", { name: "Quick search" })).toBeVisible();
    await expect(head.getByRole("link", { name: /^Settings/ })).toBeVisible();
    await expect(head.getByRole("link", { name: "Back" })).toHaveCount(0);
  }

  await head.getByRole("link", { name: /^Settings/ }).click();
  await expect(page).toHaveURL(/\/settings$/);
  await expect(head.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
  await expect(head.getByRole("link", { name: /^Settings/ })).toHaveCount(0);
  await expect(page.getByTestId("bottom-nav").locator('[aria-current="page"]')).toHaveCount(0);
  await head.getByRole("link", { name: "Back" }).click();
  await expect(page).toHaveURL(/\/backups$/);
});

test("a page the bar does not hold opens from Settings", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the bar holds four destinations below the breakpoint");
  await bootWithoutServerLook(page);
  await page.locator(".glim-page-head").getByRole("link", { name: /^Settings/ }).click();
  await page.locator('.glim-settings-nav a[href="/anomalies"]').click();
  await expect(page).toHaveURL(/\/anomalies$/);
  await page.locator(".glim-page-head").getByRole("link", { name: "Back" }).click();
  await expect(page).toHaveURL(/\/settings$/);
});

test("the sidebar lists the navigation in order, with Settings at the foot", async ({ page }, testInfo) => {
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "desktop-only: the sidebar exists at and above the breakpoint");
  await bootWithoutServerLook(page);
  const rail = page.getByTestId("desktop-sidebar");
  // A fresh instance has detection on, the storage locations pinned and no
  // instance module, so Instances stays out.
  await expect(rail.getByRole("link")).toHaveText([
    // Overview may carry a count beside its name.
    /^Overview/,
    "Anomalies",
    "Backups",
    "Restore",
    "Storage locations",
    "Settings",
  ]);
  await expect(rail.getByRole("navigation").getByRole("link", { name: "Settings" })).toHaveCount(0);

  for (const [name, path] of [
    ["Backups", "/backups"],
    ["Restore", "/restore"],
    ["Storage locations", "/storage"],
    ["Anomalies", "/anomalies"],
    ["Settings", "/settings"],
    ["Overview", "/dashboard"],
  ] as const) {
    await rail.getByRole("link", { name }).click();
    await expect(page).toHaveURL(new RegExp(`${path}(/|$)`));
    await expect(rail.getByRole("link", { name })).toHaveAttribute("aria-current", "page");
    await expect(rail.locator('[aria-current="page"]')).toHaveCount(1);
  }
});

// Two entries nothing backs up beside one that has a backup, so Overview
// carries a count on every project.
async function stageTwoUnprotected(page: Page): Promise<void> {
  const leftOut = (name: string) => ({
    kind: "container",
    key: name,
    name,
    included: false,
    paused: false,
    effectiveSchedule: { kind: "none", spec: "", reason: "excluded" },
    lastBackup: 0,
    lastRunStatus: "",
    sourceBytes: null,
    state: "running",
    installed: true,
    runs: [],
  });
  await page.route(
    (url) => url.pathname === "/api/items",
    (route) =>
      route.fulfill({
        json: { ok: true, items: [leftOut("gitea"), leftOut("immich"), { ...leftOut("plex"), lastBackup: 1_700_000_000 }], unlisted: [] },
      }),
  );
}

/** The colours the browser settled on for an entry, its glyph and its count. */
async function entryColours(entry: Locator) {
  // The staged entries have arrived once the count has reached them. Whatever
  // else a fresh instance asks for comes on top.
  await expect.poll(async () => Number(await entry.locator(".glim-nav-count").textContent())).toBeGreaterThanOrEqual(2);
  return entry.evaluate(async (el) => {
    // The glyph and the fill ease into their colours.
    await Promise.all(
      [el, ...el.querySelectorAll("*")].flatMap((node) => node.getAnimations()).map((a) => a.finished.catch(() => {})),
    );
    const count = getComputedStyle(el.querySelector(".glim-nav-count")!);
    const row = getComputedStyle(el);
    return {
      countFill: count.backgroundColor,
      countInk: count.color,
      glyph: getComputedStyle(el.querySelector("svg")!).color,
      rowFill: row.backgroundColor,
      rowInk: row.color,
    };
  });
}

test("the count on Overview wears the entry's colours and turns them round on the current entry", async ({ page }, testInfo) => {
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "desktop-only: the sidebar's form of the count");
  await stageTwoUnprotected(page);
  await blockServerLook(page);
  await page.goto("/backups");
  const overview = page.getByTestId("desktop-sidebar").getByRole("link", { name: /^Overview/ });

  const resting = await entryColours(overview);
  expect(resting.glyph, "the glyph rests grey and leaves the colour to the count").not.toBe(resting.countFill);
  expect(resting.countInk).not.toBe(resting.countFill);

  await overview.click();
  await expect(overview).toHaveAttribute("aria-current", "page");
  const current = await entryColours(overview);
  expect(current.rowFill, "the current entry is filled with the colour the count had").toBe(resting.countFill);
  expect(current.countFill, "on the current entry the count takes the fill's ink as its ground").toBe(current.rowInk);
  expect(current.countInk, "and the fill's colour as its figure").toBe(current.rowFill);
});

test("the bar's count on Overview is grey and takes the fill's ink on the current tab", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the bar's form of the count");
  await stageTwoUnprotected(page);
  await blockServerLook(page);
  await page.goto("/backups");
  const bar = page.getByTestId("bottom-nav");
  // A phone's bar shows glyphs alone, so the slot's name says the count after
  // the page's name.
  const overview = bar.getByRole("link", { name: /^Overview, / });

  const resting = await entryColours(overview);
  expect(resting.countFill, "a resting count is the grey of the resting captions").toBe(resting.rowInk);
  expect(resting.glyph, "and so is the glyph").toBe(resting.countFill);

  await overview.click();
  await expect(overview).toHaveAttribute("aria-current", "page");
  const current = await entryColours(overview);
  expect(current.countFill, "on the current tab the count takes the fill's ink as its ground").toBe(current.rowInk);
  expect(current.countInk, "and the fill's colour as its figure").toBe(current.rowFill);

  // The count hangs on the glyph and must not widen the bar.
  const overflow = await bar.evaluate((el) => el.scrollWidth - el.clientWidth);
  expect(overflow).toBeLessThanOrEqual(1);
});

test("sign-out parity: the fresh DB shows the row on neither chrome surface", async ({ page }, testInfo) => {
  await bootWithoutServerLook(page);
  if (MOBILE_PROJECTS.has(testInfo.project.name)) {
    await page.goto("/settings");
    await expect(page.locator(".glim-settings-nav").first()).toBeVisible();
  } else {
    await expect(page.getByTestId("desktop-sidebar")).toBeVisible();
  }
  await expect(page.getByRole("button", { name: /sign out/i })).toHaveCount(0);
});

test("the bar stays bottom-docked in landscape", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: landscape contract of the bottom bar");
  // A rotated phone below the 48rem chrome breakpoint: orientation flipped,
  // still compact width, so the bottom bar is the mounted chrome and must
  // sit at the bottom. (At or above 48rem the one switch mounts the desktop
  // rail by the width-only query, a landscape phone at 844px CSS width is
  // "desktop" to it; the semantics are width-only and the
  // landscape boundary pair in narrow-viewport.spec.ts pins both sides.)
  await page.setViewportSize({ width: 740, height: 360 });
  await bootWithoutServerLook(page);
  const box = await page.getByTestId("bottom-nav").boundingBox();
  expect(box).not.toBeNull();
  // Normal-flow sibling (never fixed): the browser reserves the bar's row at
  // the end of the flex column, so its bottom edge is the viewport's bottom
  // edge in this orientation too, no side rail, no floating bar. Allow a
  // 2px tolerance for subpixel rounding.
  expect(box!.y + box!.height).toBeGreaterThanOrEqual(358);
  expect(box!.y + box!.height).toBeLessThanOrEqual(360);
});

test("tapping the already-active bar slot scrolls the scroller back to the top", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: tap-on-active contract of the bottom bar");
  await bootWithoutServerLook(page);
  // Make the scroller deterministically scrollable: the dashboard's content
  // height varies, the mechanism under test does not. grow the page, never
  // shrink the scroller: #bv-main is a flex-1 item of the flex-col shell
  // (Layout.tsx), so an inline height on it is ignored, flex-basis 0% owns
  // the main axis and the used size comes from the flex algorithm (the old
  // style.height = "200px" here was a silent no-op; the test passed only on
  // the dashboard's natural content overflow). A tall first child, the
  // per-route wrapper around the Outlet, guarantees scrollHeight >
  // clientHeight under any flex sizing, independent of what the dashboard
  // renders. Then push the scroller down, tap the active slot (we are on
  // /dashboard), and the Layout-owned scroll-to-top must fire instead of a
  // re-navigation.
  await page.locator("#bv-main").evaluate((el) => {
    const first = el.firstElementChild as HTMLElement | null;
    if (first) first.style.minHeight = `${el.clientHeight + 500}px`;
    el.scrollTop = 300;
  });
  // Honest precondition assert: if a future shell change makes the grow
  // above a no-op again (as the old height shrink was), fail here with a
  // reason instead of as a confusing poll timeout below.
  expect(
    await page.locator("#bv-main").evaluate((el) => el.scrollHeight > el.clientHeight),
  ).toBe(true);
  await expect
    .poll(() => page.locator("#bv-main").evaluate((el) => el.scrollTop))
    .toBeGreaterThan(0);
  // The no-navigation half of the contract, made executable: react-router
  // has no same-location dedup, so an unsuppressed NavLink click also pushes
  // a duplicate /dashboard entry: the scroll-to-top poll below would pass
  // either way, and the first Android back-gesture would appear dead while
  // the second leaves the app. History depth after the tap must equal the
  // depth before it (asserted relative, so engine differences in the
  // absolute starting depth cannot flake it).
  const historyDepthBefore = await page.evaluate(() => history.length);
  await page.getByTestId("bottom-nav").getByRole("link", { name: "Overview" }).click();
  await expect
    .poll(() => page.locator("#bv-main").evaluate((el) => el.scrollTop))
    .toBe(0);
  expect(
    await page.evaluate(() => history.length),
    "tapping the active slot must not push a history entry, the bar's contract suppresses the navigation instead of re-navigating to the same path",
  ).toBe(historyDepthBefore);
});

// A confirm sheet exists so a destructive press has to be aimed. That only
// holds while the space around Cancel belongs to Cancel: an invisible hit
// area that reaches past a button hands the near miss below it to whatever
// paints later, which here is the button that fires. Computed sizes cannot
// see it, so this hit-tests the real points a thumb lands on.
test("the confirm sheet gives no point between its answers to the firing one", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the sheet replaces the dialog below the breakpoint");
  await blockServerLook(page);
  await page.goto("/settings/system");

  await page.getByTestId("backup-buttons").locator('input[type="file"]').setInputFiles({
    name: "bombvault-settings.json",
    mimeType: "application/json",
    buffer: Buffer.from("-----BEGIN AGE ENCRYPTED FILE-----\nYWdl\n-----END AGE ENCRYPTED FILE-----\n"),
  });
  const sheet = page.getByRole("dialog");
  await expect(sheet).toBeVisible();

  // The sheet slides in and its answers have entrance motion of their own,
  // and a box read while anything still moves does not describe where the
  // point will land. WebKit can report the dialog visible before that motion
  // starts, while getAnimations() has nothing to wait for and the answers
  // still sit below the screen, so the probe waits until every answer is on
  // screen and has held still for three frames. Animations without an end (a
  // rainbow, a spinner) never settle and do not move these buttons.
  await sheet.evaluate(async (dialog) => {
    const frame = () => new Promise((resolve) => requestAnimationFrame(resolve));
    const moving = () =>
      document.getAnimations().some((a) => {
        const end = a.effect?.getComputedTiming().endTime;
        return a.playState === "running" && typeof end === "number" && Number.isFinite(end);
      });
    let last = "";
    for (let still = 0; still < 3; ) {
      await frame();
      const boxes = [...dialog.querySelectorAll("button")].map((b) => b.getBoundingClientRect());
      const now = JSON.stringify(boxes.map((r) => [r.top, r.bottom]));
      const onScreen = boxes.every((r) => r.top >= 0 && r.bottom <= innerHeight);
      still = now === last && onScreen && !moving() ? still + 1 : 0;
      last = now;
    }
  });

  const probe = await sheet.evaluate((dialog) => {
    const buttons = [...dialog.querySelectorAll("button")];
    const owner = (x: number, y: number) => {
      const hit = document.elementFromPoint(x, y);
      const button = hit ? hit.closest("button") : null;
      return button ? buttons.indexOf(button) : -1;
    };
    const readings = [];
    for (let i = 0; i < buttons.length; i++) {
      const box = buttons[i].getBoundingClientRect();
      const x = box.left + box.width / 2;
      // Its own corners answer for it, the points just outside answer for
      // nobody but never for another button.
      readings.push({ i, at: "inside", owner: owner(x, box.top + 4) });
      readings.push({ i, at: "inside", owner: owner(x, box.bottom - 4) });
      readings.push({ i, at: "above", owner: owner(x, box.top - 4) });
      readings.push({ i, at: "below", owner: owner(x, box.bottom + 4) });
    }
    return { count: buttons.length, readings };
  });

  expect(probe.count).toBeGreaterThan(1);
  const stolen = probe.readings.filter((r) => r.owner !== -1 && r.owner !== r.i);
  expect(stolen, `points outside a button that fire another one: ${JSON.stringify(stolen)}`).toEqual([]);
  const ownCorners = probe.readings.filter((r) => r.at === "inside");
  expect(ownCorners.every((r) => r.owner === r.i), "a button's own corners must answer for it").toBe(true);
});
