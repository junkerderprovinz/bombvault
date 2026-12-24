// The window that shows a paired instance's interface. Its page has no origin
// of its own, and WebKit refuses there to change the address. The window is
// the real one, and the harness server stands in for the other instance, with
// the headers internal/api/window.go puts on its answers.
import { expect, test, type FrameLocator, type Page } from "@playwright/test";
import { blockServerLook } from "./serverLook";

const MOBILE_PROJECTS = new Set(["mobile-iphone", "mobile-android"]);

const MEMBER = "member-1";
const NAME = "Garage";
const AT = `/remote/${MEMBER}/ABCDEFGHIJKLMNOPQRSTUVWXYZ/`;

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

/** Opens the window and returns its page with the number of times it loaded. */
async function openWindow(page: Page): Promise<{ inside: FrameLocator; loads: () => number }> {
  let loads = 0;
  await blockServerLook(page);
  await page.route("**/api/settings", async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    await route.fulfill({ response: res, json: { ...body, settings: { ...body.settings, fleetEnabled: true } } });
  });
  await page.route("**/api/group", async (route) => {
    const res = await route.fetch();
    const members = [{ id: MEMBER, name: NAME, version: "v10.9.4", direct: true, relay: false, address: "" }];
    await route.fulfill({ response: res, json: { ...(await res.json()), active: true, members, away: [] } });
  });
  await page.route(`**/api/group/members/${MEMBER}/window`, (route) =>
    route.fulfill({ json: { ok: true, path: AT.slice(1) } }),
  );
  await page.route(`**${AT}**`, async (route) => {
    const request = route.request();
    if (request.isNavigationRequest()) loads++;
    // A live stream never ends, which is all route.fetch waits for.
    if (request.headers().accept === "text/event-stream") return route.abort();
    const guard = {
      "access-control-allow-origin": "null",
      "access-control-allow-headers": "*",
      "access-control-allow-methods": "*",
      "content-security-policy": "sandbox allow-scripts allow-forms allow-downloads allow-popups; frame-ancestors 'self'",
    };
    if (request.method() === "OPTIONS") return route.fulfill({ status: 204, headers: guard });
    const res = await route.fetch({
      url: request.url().replace(AT, "/"),
      headers: { accept: request.headers().accept ?? "*/*", "x-forwarded-prefix": AT },
    });
    await route.fulfill({ response: res, headers: { ...res.headers(), ...guard } });
  });
  await page.goto("/instances");
  await page.locator(`[data-instance="${MEMBER}"]`).getByRole("button", { name: "Open", exact: true }).click();
  const inside = page.frameLocator(`iframe[title="${NAME}"]`);
  await expect(inside.locator("#bv-main")).toBeVisible({ timeout: 15_000 });
  return { inside, loads: () => loads };
}

const back = (inside: FrameLocator) => inside.locator("body").evaluate(() => window.history.back());

test("a window moves between pages and back without loading again", async ({ page }) => {
  const { inside, loads } = await openWindow(page);
  const heading = (name: string) => inside.getByRole("heading", { level: 1, name, exact: true });
  const link = (name: string) => inside.getByRole("link", { name, exact: true }).first();

  await link("Backups").click();
  await expect(heading("Backups")).toBeAttached();
  await link("Restore").click();
  await expect(heading("Restore")).toBeAttached();
  await back(inside);
  await expect(heading("Backups")).toBeAttached();
  expect(loads()).toBe(1);
});

test("Back closes the search of a window and stays on its page", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "the search stands in the page's head on phones only");
  const { inside } = await openWindow(page);
  await inside.getByRole("link", { name: "Backups", exact: true }).first().click();
  await inside.locator(".glim-page-head").getByRole("button", { name: "Quick search" }).click();
  await expect(inside.getByRole("dialog")).toBeVisible();
  await back(inside);
  await expect(inside.getByRole("dialog")).toHaveCount(0);
  await expect(inside.getByRole("heading", { level: 1, name: "Backups", exact: true })).toBeAttached();
});
