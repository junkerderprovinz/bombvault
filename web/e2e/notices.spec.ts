// A notice in a card closes with its cross and stays closed in that browser
// until the Appearance page shows the hidden ones again.
// The harness boots without a login password, so both cards on the
// Integrations page warn about it.
import { expect, test, type Locator } from "@playwright/test";
import { blockServerLook } from "./serverLook";

async function expectCrossBesideText(notice: Locator): Promise<void> {
  const text = (await notice.locator("p").boundingBox())!;
  const cross = (await notice.getByRole("button", { name: "Dismiss notice" }).boundingBox())!;
  expect(cross.x, "the cross starts after the text ends").toBeGreaterThanOrEqual(text.x + text.width);
}

test("the password warning closes, stays closed after a reload and comes back from the Appearance page", async ({ page }) => {
  await blockServerLook(page);
  await page.addInitScript(() => window.localStorage.setItem("bv-lang", "en"));
  await page.goto("/settings/integrations");

  const tokens = page.locator('[data-glim="Notice"]').filter({ hasText: "can also create a token" });
  const keys = page.locator('[data-glim="Notice"]').filter({ hasText: "can also create a key" });
  await expect(tokens).toBeVisible();
  await expect(keys).toBeVisible();
  await expectCrossBesideText(tokens);
  await expectCrossBesideText(keys);

  await tokens.getByRole("button", { name: "Dismiss notice" }).click();
  await expect(tokens).toHaveCount(0);
  await expect(keys).toBeVisible();

  await page.reload();
  await expect(keys).toBeVisible();
  await expect(tokens).toHaveCount(0);

  await page.goto("/settings/look");
  const showAgain = page.getByRole("button", { name: "Show again" });
  await expect(showAgain).toBeEnabled();
  await showAgain.click();
  await expect(showAgain).toBeDisabled();

  await page.goto("/settings/integrations");
  await expect(tokens).toBeVisible();
  await expect(keys).toBeVisible();
});
