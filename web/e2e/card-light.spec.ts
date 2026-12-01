// Cards and the rail take the Look > Lighting setting: Edge and Glow give them
// a light top edge, Off keeps a card's lift without it.
import { expect, test, type Page } from "@playwright/test";

// The light edge is a white inset shadow. The hairline beside it is an inset too.
const LIGHT_EDGE = /rgba?\(255, 255, 255[^)]*\)[^,]*inset/;

/** The box-shadow of the first card's surface on the page under each light. */
async function cardShadows(page: Page, path: string) {
  await page.route("**/api/display-prefs*", (route) => route.abort());
  await page.addInitScript(() => window.localStorage.setItem("bv-lang", "en"));
  await page.goto(path);
  const card = page.locator("#bv-main .glim-notch-card").first();
  await expect(card).toBeVisible();
  return card.evaluate((el) => {
    // A card's surface is the card itself or, where the badge sits outside a
    // scrolling box, the box under it.
    const surface = [el, ...el.children].find((e) => getComputedStyle(e).backgroundColor !== "rgba(0, 0, 0, 0)")!;
    const shadows: Record<string, string> = {};
    for (const light of ["off", "edge", "glow"]) {
      document.documentElement.dataset.light = light;
      shadows[light] = getComputedStyle(surface).boxShadow;
    }
    return shadows;
  });
}

for (const [name, path] of [
  ["settings", "/settings/look"],
  ["overview", "/"],
]) {
  test(`${name}: the first card takes the lighting setting`, async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "desktop-1280", "the light is the same at every width");
    const shadows = await cardShadows(page, path);
    expect(shadows.edge, "edge").toMatch(LIGHT_EDGE);
    expect(shadows.glow, "glow").toMatch(LIGHT_EDGE);
    expect(shadows.glow, "glow is brighter than edge").not.toBe(shadows.edge);
    expect(shadows.off, "off keeps the lift").not.toBe("none");
    expect(shadows.off, "off has no light edge").not.toMatch(LIGHT_EDGE);
  });
}

for (const [name, width, selector] of [
  ["the rail", 1280, '[data-testid="desktop-sidebar"]'],
  ["the phone's bar", 390, '[data-testid="bottom-nav"] > div'],
] as const) {
  for (const theme of ["dark", "light"] as const) {
    test(`${theme} @ ${width}px: ${name} catches the light the cards do`, async ({ page }, testInfo) => {
      test.skip(testInfo.project.name !== "desktop-1280", "the widths are set per test; one desktop project runs them");
      await page.route("**/api/display-prefs*", (route) => route.abort());
      await page.addInitScript((theme) => {
        window.localStorage.setItem("bv-lang", "en");
        window.localStorage.setItem("bv-theme", theme);
      }, theme);
      await page.setViewportSize({ width, height: 800 });
      await page.goto("/settings/look");
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
      const lighting = page.getByRole("tablist", { name: "Lighting" });
      const rail = page.locator(selector);
      await expect(rail).toBeVisible();
      const shadows: Record<string, string> = {};
      for (const [light, label] of [["off", "Off"], ["edge", "Edge"], ["glow", "Glow"]]) {
        await lighting.getByRole("tab", { name: label, exact: true }).click();
        await expect(page.locator("html")).toHaveAttribute("data-light", light);
        shadows[light] = await rail.evaluate((el) => getComputedStyle(el).boxShadow);
      }
      expect(shadows.edge, "edge").not.toBe("none");
      expect(shadows.edge, "edge").toMatch(LIGHT_EDGE);
      expect(shadows.glow, "glow").toMatch(LIGHT_EDGE);
      expect(shadows.glow, "glow is brighter than edge").not.toBe(shadows.edge);
      expect(shadows.off, "off has no light edge").not.toMatch(LIGHT_EDGE);
    });
  }
}
