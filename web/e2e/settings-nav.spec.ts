// The Settings pages as GlimStone's settings navigation, laid out the way
// ArrowLoop lays it out: the sidebar, the tiles and the page stand 32px apart,
// as every other page stands 32px from the sidebar, and the sidebar, the first
// tile and the first card's edge share one top line. Where the settings area
// is narrower than 36rem the list and the page take turns. The tiles keep the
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
  await landed(page);
}

// A page slides in, so it is measured once it has landed.
async function landed(page: Page): Promise<void> {
  await page.waitForLoadState("networkidle");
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
      // The badge stands half above the card, in the gutter over the page.
      const badge = box("[data-settings-page] > :first-child > :first-child > :first-child");
      return {
        toTiles: tile.left - sidebar.right,
        toCard: card.left - tile.right,
        tileTop: tile.top - sidebar.top,
        cardTop: card.top - sidebar.top,
        badgeShown: badge.top >= 0,
        tile: [tile.width, tile.height],
      };
    }, NAV);
    expect(at.toTiles, "sidebar to tiles").toBe(32);
    expect(at.toCard, "tiles to the first card").toBe(32);
    expect(at.tileTop, "the first tile against the sidebar's top").toBe(0);
    expect(at.cardTop, "the first card's edge against the sidebar's top").toBe(0);
    expect(at.badgeShown, "the first card's badge inside the window").toBe(true);
    expect(at.tile, "a tile's size").toEqual([208, 48]);

    await page.locator("#bv-main").evaluate((main) => main.scrollTo({ top: 400 }));
    const scrolled = await page.evaluate(
      (nav) => document.querySelector(`${nav} a`)!.getBoundingClientRect().top - document.querySelector('[data-testid="desktop-sidebar"]')!.getBoundingClientRect().top,
      NAV
    );
    expect(scrolled, "the first tile against the sidebar's top while the page scrolls").toBe(0);
  });
}

test("every page stands 32px from the sidebar and starts on its top line, as Settings' tiles do", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "the widths are set per test; one desktop project runs them");
  await page.route("**/api/display-prefs*", (route) => route.abort());
  await page.setViewportSize({ width: 1914, height: 1000 });
  for (const path of ["/dashboard", "/backups", "/restore", "/storage", "/anomalies"]) {
    await page.goto(path);
    await expect(page.getByTestId("desktop-sidebar")).toBeVisible();
    await landed(page);
    const at = await page.evaluate(() => {
      const sidebar = document.querySelector('[data-testid="desktop-sidebar"]')!.getBoundingClientRect();
      const column = document.querySelector("#bv-main > .glim-page-enter")!;
      const box = column.getBoundingClientRect();
      const style = getComputedStyle(column);
      return {
        toContent: box.left + parseFloat(style.paddingInlineStart) - sidebar.right,
        contentTop: box.top + parseFloat(style.paddingTop) - sidebar.top,
      };
    });
    expect(at.toContent, `${path}: sidebar to the page`).toBe(32);
    expect(at.contentTop, `${path}: the page against the sidebar's top`).toBe(0);
  }
});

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

  // The back link starts on the sidebar's top line and stands 16px over the
  // first card's edge, room for the badge that rises above it.
  await landed(page);
  const at = await page.evaluate(() => {
    const box = (selector: string) => document.querySelector(selector)!.getBoundingClientRect();
    const sidebar = box('[data-testid="desktop-sidebar"]');
    const back = box(".glim-settings-back");
    const card = box("[data-settings-page] > :first-child");
    return { backTop: back.top - sidebar.top, toCard: card.top - back.bottom };
  });
  expect(at.backTop, "the back link against the sidebar's top").toBe(0);
  expect(at.toCard, "the back link to the first card's edge").toBe(16);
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
