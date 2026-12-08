// Every instance joins with the twelve words of the server it joins, never a
// key or a code: the Add node window shows them only to someone who signed in
// with a password, a fortress shows its own, and the words as the window
// lists them go into the first start of a computer just as they are.
import { expect, test, type Page } from "@playwright/test";

import { GROUP, stageDemo, words } from "./demo";
import { stageDesktop } from "./desktop";
import { PHRASE, stageNodes } from "./nodes";

const t = words("en");

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

/** Stages tower with the group it reports changed by over. */
async function tower(page: Page, over: Record<string, unknown> = {}) {
  await stageDemo(page, { theme: "dark" });
  const calls = await stageNodes(page);
  if (Object.keys(over).length > 0) {
    await page.route(
      (url) => url.pathname === "/api/group",
      (route) => route.fulfill({ json: { ...GROUP, ...over } }),
    );
  }
  return calls;
}

async function phraseStep(page: Page, kind: "nodes.kindServerBombVault" | "nodes.kindComputer" = "nodes.kindServerBombVault") {
  await page.goto("/instances");
  await page.getByRole("button", { name: t("instances.add"), exact: true }).first().click();
  const box = page.getByRole("dialog", { name: t("instances.add"), exact: true });
  await box.getByRole("radio", { name: new RegExp(`^${t(kind)}`) }).click();
  await page.getByRole("button", { name: t("nodes.next") }).click();
  return box;
}

test("the words show only once a sign-in password is set", async ({ page }) => {
  const calls = await tower(page, { passwordSet: false });
  const box = await phraseStep(page);
  await expect(box).toContainText(t("nodes.phraseNeedsPassword"));
  await expect(box.getByRole("button", { name: t("pairing.show") })).toHaveCount(0);
  expect(calls.shown).toEqual([]);
});

test("a fortress hands out its own words", async ({ page }) => {
  const calls = await tower(page, { fortress: true });
  const box = await phraseStep(page, "nodes.kindComputer");
  const asked = page.waitForRequest((r) => new URL(r.url()).pathname === "/api/fortress/phrase/show");
  await box.getByRole("button", { name: t("pairing.show") }).click();
  expect((await asked).postDataJSON()).toEqual({ for: "computer" });
  await expect(box.getByTestId("node-phrase")).toContainText(PHRASE.split(" ")[5]);
  expect(calls.shown).toEqual(["computer"]);
});

test("the words as the window lists them go into a computer's first start as they are", async ({ page }) => {
  await tower(page);
  const box = await phraseStep(page, "nodes.kindComputer");
  await box.getByRole("button", { name: t("pairing.show") }).click();
  const listed = await box.getByRole("list", { name: t("pairing.wordsLabel") }).innerText();

  await page.unrouteAll({ behavior: "ignoreErrors" });
  const laptop = await stageDesktop(page, "first");
  await page.goto("/");
  await page.getByRole("button", { name: new RegExp(`^${t("desk.join")}`) }).click();
  await page.getByLabel(t("desk.joinLabel")).fill(listed);
  await expect(page.getByText(t("pairing.wordCount").replace("{n}", "12"))).toBeVisible();
  await page.getByRole("button", { name: t("pairing.join") }).click();
  await expect(page.getByRole("heading", { name: t("desk.connectedTo").replace("{home}", "tower") })).toBeVisible();
  expect(laptop.joined).toEqual([PHRASE]);
});
