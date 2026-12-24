// Only the content scrolls. Text for screen readers is placed absolutely, and
// without a positioned scroller around it such a line stretches the document
// itself, which then scrolls the whole app out of view.
import { expect, test } from "@playwright/test";

import { stageDemo } from "./demo";
import { settle } from "./entries";
import { NODE, stageNodes } from "./nodes";

const PAGES = [
  "/dashboard",
  "/anomalies",
  "/backups",
  "/restore",
  "/storage",
  "/instances",
  "/snapshots",
  "/settings/schedules",
  "/settings/security",
  "/settings/notifications",
];

for (const path of PAGES) {
  test(`${path} never scrolls the window itself`, async ({ page }) => {
    // An animation makes a card a containing block, which hides the overflow.
    await page.emulateMedia({ reducedMotion: "reduce" });
    await stageDemo(page, { theme: "dark", lang: "en" });
    await stageNodes(page);
    await page.goto(path);
    await expect(page.locator("#bv-main")).toBeVisible();
    // The Instances page keeps asking, so it never falls idle.
    if (path === "/instances") await expect(page.locator(`[data-instance="node:${NODE.id}"]`)).toBeVisible();
    else await page.waitForLoadState("networkidle");
    await settle(page);
    const beyond = () => page.evaluate(() => document.documentElement.scrollHeight - document.documentElement.clientHeight);
    expect(await beyond()).toBe(0);
    await page.locator("#bv-main").evaluate((main) => main.scrollTo({ top: main.scrollHeight, behavior: "instant" }));
    expect(await beyond()).toBe(0);
  });
}
