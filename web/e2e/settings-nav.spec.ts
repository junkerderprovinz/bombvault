// The Settings pages as GlimStone's settings navigation, laid out the way
// ArrowLoop lays it out: the tiles stand 48px from the sidebar, the shell's
// 16px gap and the page's 32px padding, and 32px from the page, and the first
// card's badge stands on the sidebar's top line. Where the settings area is
// narrower than 36rem the list and the page take turns. The tiles keep the
// order the person dragged them into.
import { expect, test, type Page } from "@playwright/test";

const NAV = '[data-glim="SettingsNav"] > nav';

async function openSettings(page: Page, width: number, path: string, init?: () => void): Promise<void> {
  await page.route("**/api/display-prefs*", (route) => route.abort());
  await page.addInitScript(() => window.localStorage.setItem("bv-lang", "en"));
  if (init) await page.addInitScript(init);
  await page.setViewportSize({ width, height: 1000 });
  await page.goto(path);
  await expect(page.locator(`${NAV} a`)).toHaveCount(15);
  await page.waitForLoadState("networkidle");
  // The page slides in, so it is measured once it has landed.
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getTiming().iterations !== Infinity)
        .map((a) => a.finished.catch(() => {}))
    )
  );
}

function tileNames(page: Page): Promise<string[]> {
  return page.locator(`${NAV} a`).evaluateAll((tiles) => tiles.map((tile) => tile.textContent?.trim() ?? ""));
}

for (const width of [1914, 1280]) {
  test(`settings @ ${width}px: ArrowLoop's distances between the sidebar, the tiles and the first card`, async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "desktop-1280", "the widths are set per test; one desktop project runs them");
    await openSettings(page, width, "/settings/look");
    const at = await page.evaluate((nav) => {
      const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
      const sidebar = box('[data-testid="desktop-sidebar"]');
      const tile = box(`${nav} a`);
      const card = box("[data-settings-page] > :first-child");
      // A card's visible top is its badge, which stands half above the card.
      const badge = box("[data-settings-page] > :first-child > h2 > :first-child");
      return {
        toTiles: tile.left - sidebar.right,
        toCard: card.left - tile.right,
        badgeTop: badge.top - sidebar.top,
        tileTop: tile.top - sidebar.top,
        tile: [tile.width, tile.height],
      };
    }, NAV);
    expect(at.toTiles, "sidebar to tiles").toBe(48);
    expect(at.toCard, "tiles to the first card").toBe(32);
    expect(at.badgeTop, "the first card's badge against the sidebar's top").toBe(0);
    // GlimStone's column sticks to the scroller's top and so gives up the 12px
    // it keeps for the tiles' lift, in ArrowLoop as here.
    expect(at.tileTop, "the first tile against the sidebar's top").toBe(12);
    expect(at.tile, "a tile's size").toEqual([208, 48]);
  });
}

test("settings @ 1280px: a tile per page in one column beside the page, nothing pans", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "the widths are set per test; one desktop project runs them");
  await openSettings(page, 1280, "/settings/general");
  const at = await page.evaluate((nav) => {
    const tiles = [...document.querySelectorAll(`${nav} a`)].map((a) => a.getBoundingClientRect());
    const content = document.querySelector("[data-settings-content]")!.getBoundingClientRect();
    const main = document.getElementById("bv-main")!;
    return {
      columns: new Set(tiles.map((t) => Math.round(t.left))).size,
      rows: new Set(tiles.map((t) => Math.round(t.top))).size,
      beside: tiles.every((t) => t.right <= content.left),
      docPan: document.documentElement.scrollWidth - window.innerWidth,
      mainPan: main.scrollWidth - main.clientWidth,
    };
  }, NAV);
  expect(at.columns, "columns of tiles").toBe(1);
  expect(at.rows, "a row per page").toBe(15);
  expect(at.beside, "the page beside the tiles").toBe(true);
  expect(at.docPan).toBeLessThanOrEqual(1);
  expect(at.mainPan).toBeLessThanOrEqual(1);
  await expect(page.locator(`${NAV} a[aria-current="page"]`)).toHaveText("General");
});

test("settings @ 800px in a desktop window: the list and the page take turns", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "the widths are set per test; one desktop project runs them");
  await openSettings(page, 800, "/settings/general");
  await expect(page.locator(NAV), "the tiles beside an open page").toBeHidden();

  await page.locator(".glim-settings-back").click();
  await expect(page).toHaveURL(/\/settings$/);
  await expect(page.locator(NAV), "the list").toBeVisible();
  await expect(page.locator("[data-settings-content]"), "the page beside the list").toBeHidden();

  await page.locator(NAV).getByRole("link", { name: "Look", exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/look$/);
  await expect(page.locator(".glim-settings-back")).toBeVisible();
  await expect(page.locator(NAV), "the tiles beside an open page").toBeHidden();
});

test("settings: the tiles keep the order they were dragged into, and the drag opens no page", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "one desktop project carries the drag");
  await openSettings(page, 1280, "/settings/look", () => {
    if (!sessionStorage.getItem("seeded")) {
      localStorage.setItem("bombvault.settingsOrder", JSON.stringify(["info", "system", "general"]));
      sessionStorage.setItem("seeded", "1");
    }
  });
  // A page the saved order leaves out comes after the ones it names, and Info
  // closes the column wherever it was put.
  const names = await tileNames(page);
  expect(names.slice(0, 3)).toEqual(["System", "General", "Look"]);
  expect(names[names.length - 1]).toBe("Info");

  const tiles = page.locator(`${NAV} a`);
  const from = (await tiles.nth(0).boundingBox())!;
  const to = (await tiles.nth(2).boundingBox())!;
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + from.width / 2, to.y + to.height / 2 + 4, { steps: 12 });
  await page.mouse.up();
  await expect.poll(() => tileNames(page).then((n) => n.slice(0, 3))).toEqual(["General", "Look", "System"]);
  await expect(page).toHaveURL(/\/settings\/look$/);

  await page.reload();
  await expect(tiles).toHaveCount(15);
  expect((await tileNames(page)).slice(0, 3)).toEqual(["General", "Look", "System"]);
});
