// The Storage locations page and the page of one location. A fresh harness
// database has one local folder and nothing off-site, so a location of every
// kind is staged at the route layer. On the phones: nothing pans and nothing
// runs past the edge, on the list with its picture and its switches and on
// every location's page. On the desktop: a row opens its location, a line of
// the picture switches with one click and no window, an entry goes
// back to its default, a location is added in one window, a shorter rule asks
// before it is saved, a section gets rules of its own and gives them back, a
// destination's connection is changed, the destination is removed with or
// without the backups there, a section's copy moves to another location, a
// section's folder is set, and a location without delete protection is
// accepted. German, because its labels run longest.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { sheetUp } from "./sheets";
import { B2, IMPACT, LOCAL, LOCATIONS, MOVE, OWN_ENTRY, OWN_ONLY, REMOVAL, REST, STORAGE_BOX, measureLayout, settle, stageStorage } from "./storage";

const MOBILE_PROJECTS = new Set(["mobile-iphone", "mobile-android"]);

// A test can pass while a handler still waits on the real server. Closing the
// context under it disposes the response it is about to read, and Playwright
// reports that as a failure of the test that already passed.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

function locationUrl(id: string): string {
  return `/storage/${encodeURIComponent(id)}`;
}

async function expectNothingPansOrClips(page: Page): Promise<void> {
  const layout = await measureLayout(page);
  expect(layout.mainPan, "#bv-main is missing").not.toBeNull();
  expect.soft(layout.docPan, "the document scrolls horizontally").toBeLessThanOrEqual(1);
  expect.soft(layout.mainPan!, "#bv-main scrolls horizontally").toBeLessThanOrEqual(1);
  expect.soft(layout.clipped, "controls clip the viewport edge").toEqual([]);
  expect.soft(layout.overflowing, "text runs past the viewport edge").toEqual([]);
}

/** The row of one section in the card that lists a location's sections. */
function sectionRow(page: Page, section: string): Locator {
  return page
    .locator('[data-search-card="Regeln je Bereich"] div.py-3')
    .filter({ has: page.getByText(section, { exact: true }) });
}

/** What a window draws past the edge of the page. */
function pastTheEdge(window: Locator): Promise<string[]> {
  return window.evaluate((root) => {
    const vw = globalThis.innerWidth;
    return [...root.querySelectorAll("button, input, span, p, code, li")]
      .filter((el) => {
        const r = el.getBoundingClientRect();
        return r.width > 0 && (r.right > vw + 1 || r.left < -1);
      })
      .map((el) => (el.getAttribute("aria-label") ?? el.textContent ?? "").trim().slice(0, 40));
  });
}

/** Answers the progress stream with one frame, as a run under way sends it. */
async function stageProgress(page: Page, frame: Record<string, unknown>): Promise<void> {
  await page.route("**/api/progress", (route) =>
    route.fulfill({ status: 200, contentType: "text/event-stream", body: `data: ${JSON.stringify(frame)}\n\n` }),
  );
}

for (const width of [320, 390]) {
  test(`storage locations @ ${width}px: the list fits`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone layout lives below 48rem");
    await stageStorage(page, width);
    await page.goto("/storage");
    await expect(page.getByRole("link", { name: STORAGE_BOX.name, exact: true })).toBeVisible();
    await settle(page);
    await expect(page.getByRole("listitem").filter({ has: page.getByRole("link", { name: STORAGE_BOX.name, exact: true }) })).toHaveCount(1);
    await expect(page.getByRole("switch", { name: `Container nach ${STORAGE_BOX.name}` })).toBeAttached();
    await expect(page.getByRole("link", { name: "1 Eintrag weicht ab" })).toBeVisible();
    await expectNothingPansOrClips(page);
  });

  test(`storage locations @ ${width}px: the switches fit`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone layout lives below 48rem");
    await stageStorage(page, width);
    await page.goto("/storage");
    await page.getByRole("radio", { name: "Schalter" }).click();
    await expect(page.getByRole("group", { name: "Container" })).toBeVisible();
    await settle(page);
    await expectNothingPansOrClips(page);
  });

  test(`removing a storage location with its backups @ ${width}px: the window fits`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the window is a sheet below 48rem");
    await stageStorage(page, width);
    await page.goto(locationUrl(STORAGE_BOX.id));
    await page.locator("#bv-main").getByRole("button", { name: "Mehr" }).click();
    await page.getByRole("menuitem", { name: "Speicherort entfernen" }).click();
    const window = page.getByRole("dialog", { name: `${STORAGE_BOX.name} entfernen?` });
    await sheetUp(window);
    await window.getByRole("radio", { name: /Sicherungen dort löschen/ }).click();
    await expect(window.getByRole("textbox")).toHaveCount(0);
    await settle(page);
    // The armed question is the longest the window shows, and the button
    // falls back after a few seconds, so it is measured right after the press.
    await window.getByRole("button", { name: "Entfernen und löschen" }).click();
    const sure = window.getByRole("button", { name: "Wirklich löschen, letzte Sicherungen eingeschlossen?" });
    await expect(sure).toBeInViewport();
    expect(await pastTheEdge(window), "runs past the edge of the window").toEqual([]);
  });

  test(`moving a section's copy @ ${width}px: the window fits`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the window is a sheet below 48rem");
    await stageStorage(page, width);
    await page.goto(locationUrl(STORAGE_BOX.id));
    await sectionRow(page, "Flash").getByRole("button", { name: "Umziehen" }).click();
    const window = page.getByRole("dialog", { name: "Kopie von Flash umziehen" });
    await window.getByRole("radio", { name: B2.name }).click();
    await expect(window.getByText(MOVE.to)).toBeVisible();
    await settle(page);
    expect(await pastTheEdge(window), "runs past the edge of the window").toEqual([]);
    await expect(window.getByRole("button", { name: "Umziehen" })).toBeInViewport();
  });

  test(`a location's head wraps under the way back instead of cutting its name @ ${width}px`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone layout lives below 48rem");
    await stageStorage(page, width);
    await page.goto(locationUrl(OWN_ONLY.id));
    await expect(page.getByRole("heading", { level: 1, name: OWN_ONLY.name })).toBeAttached();
    const name = page.locator("#bv-main span", { hasText: new RegExp(`^${OWN_ONLY.name}$`) }).first();
    await expect(name).toBeVisible();
    const cut = await name.evaluate((el) => el.scrollWidth > el.clientWidth);
    expect(cut, "the name is cut").toBe(false);
    // The line under the name gets the width of the page, not a sliver beside
    // the size and the menu.
    const box = await name.boundingBox();
    expect(box!.width).toBeGreaterThan(width / 2);
    await expectNothingPansOrClips(page);
  });

  test(`a location's actions under its name start where the name starts @ ${width}px`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone layout lives below 48rem");
    await stageStorage(page, width);
    // The folder on this host before it has measured anything, so it has no
    // amount to show before its actions.
    await page.route(
      (url) => decodeURIComponent(url.pathname) === `/api/storage/locations/${LOCAL.id}`,
      (route) => route.fulfill({ json: { ok: true, location: { ...LOCAL, capacity: {} } } }),
    );
    await page.goto(locationUrl(LOCAL.id));
    await expect(page.getByRole("heading", { level: 1, name: "Lokal" })).toBeAttached();
    await settle(page);
    const found = await page.locator("#bv-main span", { hasText: /^Lokal$/ }).first().evaluate((name) => {
      const row = name.parentElement!.nextElementSibling!;
      const shown = [...row.children].filter((el) => el.getBoundingClientRect().width > 0);
      return {
        name: name.getBoundingClientRect().left,
        first: shown[0]?.getBoundingClientRect().left,
        empty: [...row.children].filter((el) => !el.textContent?.trim() && !el.querySelector("button, svg")).length,
      };
    });
    expect(found.empty, "an empty element stands in the row").toBe(0);
    expect(Math.abs(found.first! - found.name), "the first action is indented against the name").toBeLessThanOrEqual(1);
  });

  test(`the dots of the keep picture stay apart @ ${width}px`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone layout lives below 48rem");
    await stageStorage(page, width);
    await page.goto(locationUrl(OWN_ONLY.id));
    await expect(page.getByText("Wie lange aufheben", { exact: true })).toBeVisible();
    await settle(page);
    // A ring drawn as a box shadow paints past the dot's box, so it counts.
    const overlaps = await page.locator(".glim-keep-dot").evaluateAll((dots) => {
      const painted = dots.map((dot) => {
        const r = dot.getBoundingClientRect();
        const spreads = getComputedStyle(dot)
          .boxShadow.split(/,(?![^(]*\))/)
          .map((shadow) => parseFloat(shadow.match(/(-?[\d.]+)px/g)?.[3] ?? "0"));
        const ring = Math.max(0, ...spreads);
        return { left: r.left - ring, right: r.right + ring };
      });
      return painted.slice(1).filter((dot, i) => dot.left < painted[i].right - 0.5).length;
    });
    expect(overlaps, "dots run into each other").toBe(0);
  });

  for (const location of LOCATIONS) {
    test(`storage location ${location.id} @ ${width}px fits`, async ({ page }, testInfo) => {
      test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone layout lives below 48rem");
      await stageStorage(page, width);
      await page.goto(locationUrl(location.id));
      // The only folder on this host goes by Lokal, whatever its folder is called.
      const name = location === LOCAL ? "Lokal" : location.name;
      await expect(page.getByRole("heading", { level: 1, name })).toBeAttached();
      await expect(page.getByText("Wie lange aufheben", { exact: true })).toBeVisible();
      await settle(page);
      await expectNothingPansOrClips(page);
    });
  }
}

test.describe("on the desktop", () => {
  test.beforeEach(async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "desktop-1280", "one desktop project is enough for the behaviour");
    await page.setViewportSize({ width: 1280, height: 900 });
  });

  test("a row opens its location, and a location that is gone says so", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto("/storage");
    const row = page.getByRole("listitem").filter({ has: page.getByRole("link", { name: B2.name }) });
    await expect(row).toContainText("Genutzt von Ordner");
    await expect(row).toContainText("Größe unbekannt");
    // Anywhere on the row, not only on the name.
    await row.click();
    await expect(page).toHaveURL(new RegExp(`${encodeURIComponent(B2.id)}$`));
    await expect(page.getByText("Anmeldedaten", { exact: true })).toBeVisible();

    await page.goto(locationUrl("destination:gone"));
    await expect(page.getByText("Diesen Speicherort gibt es nicht mehr.")).toBeVisible();
  });

  test("a line switches a section's default with one click and no window", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto("/storage");
    const on = page.getByRole("switch", { name: `Container nach ${STORAGE_BOX.name}` });
    await expect(on).toBeChecked();
    const off = page.getByRole("switch", { name: `Container nach ${B2.name}` });
    await expect(off).not.toBeChecked();

    await off.focus();
    await page.keyboard.press("Enter");

    await expect.poll(() => staged.writes.filter((w) => w.method === "PUT").length).toBe(1);
    await expect(page.getByRole("dialog")).toHaveCount(0);
    expect(staged.writes.map((w) => `${w.method} ${w.path}`)).toEqual([
      "POST /api/offsite/destinations/b2/domains/containers",
      "POST /api/placement/default/containers/preview",
      "PUT /api/placement/default/containers",
    ]);
    expect(staged.writes[2].body).toMatchObject({ skip: [], expect: IMPACT });
  });

  test("a line whose preview the server refuses says why in a message and saves nothing", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.route(
      (url) => url.pathname.startsWith("/api/placement/default/") && url.pathname.endsWith("/preview"),
      (route) =>
        route.fulfill({ status: 403, json: { ok: false, error: "sign in at this instance's web interface to do this", code: "own-login-needed" } }),
    );
    await page.goto("/storage");
    await page.getByRole("switch", { name: `Container nach ${B2.name}` }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByText("Dafür musst du dich an der Weboberfläche dieser Instanz selbst anmelden.")).toBeVisible();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    expect(staged.writes.filter((w) => w.method === "PUT")).toEqual([]);
  });

  test("a line whose preview does not come back is saved all the same, and the server checks it", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.route(
      (url) => url.pathname.startsWith("/api/placement/default/") && url.pathname.endsWith("/preview"),
      (route) => route.fulfill({ status: 502, contentType: "text/html", body: "<h1>502 Bad Gateway</h1>" }),
    );
    await page.goto("/storage");
    await page.getByRole("switch", { name: `Container nach ${B2.name}` }).focus();
    await page.keyboard.press("Enter");

    await expect.poll(() => staged.writes.filter((w) => w.method === "PUT").length).toBe(1);
    await expect(page.getByRole("dialog")).toHaveCount(0);
    const put = staged.writes.find((w) => w.method === "PUT")!;
    expect(put.body).toEqual({ skip: [] });
  });

  test("the own folder of flash is a switch like every other line, and the choice of view survives a reload", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto("/storage");
    const local = page.getByRole("switch", { name: "Flash nach Lokal" });
    await expect(local).toBeChecked();
    await local.click();
    await expect.poll(() => staged.writes.map((w) => `${w.method} ${w.path}`)).toEqual(["PUT /api/storage/sections/flash/local"]);
    expect(staged.writes[0].body).toEqual({ on: false });
    await expect(page.getByRole("dialog")).toHaveCount(0);

    await page.getByRole("radio", { name: "Schalter" }).click();
    await expect(page.getByRole("group", { name: "Flash" }).getByRole("button", { name: "Lokal" })).toBeEnabled();
    await page.reload();
    await expect(page.getByRole("radio", { name: "Schalter" })).toBeChecked();
    await expect(page.getByRole("group", { name: "Container" }).getByRole("button", { name: STORAGE_BOX.name })).toHaveAttribute("aria-pressed", "true");
  });

  test("a section counts the entries that back up elsewhere and leads to their settings", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto("/storage");
    const hint = page.getByRole("link", { name: "1 Eintrag weicht ab" });
    await expect(hint).toBeVisible();
    await expect(hint).toHaveAttribute("href", `/backups/container/${OWN_ENTRY}?tab=settings`);
    await expect(page.getByText("Eigene Wahl")).toHaveCount(0);

    await page.getByRole("radio", { name: "Schalter" }).click();
    await expect(page.getByRole("link", { name: "1 Eintrag weicht ab" })).toBeVisible();
  });

  test("a storage location is added in one window, from the provider to the sections that use it", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto("/storage");
    await page.locator('[data-search-card="Speicherorte"]').getByRole("button", { name: "Speicherort hinzufügen" }).click();
    const window = page.getByRole("dialog", { name: "Speicherort hinzufügen" });
    await expect(window.getByText("Aus deiner Gruppe")).toBeVisible();
    // A folder on this host comes first among the providers.
    await expect(window.locator(".glim-provider-pick button").nth(1)).toContainText("Lokaler Ordner");

    await window.getByRole("searchbox", { name: "Anbieter suchen" }).fill("rest");
    await expect(window.locator(".glim-provider-pick button")).toHaveCount(1);
    await window.getByRole("button", { name: /^rest-server/ }).click();

    await expect(window.getByRole("radio", { name: "Ordner" })).toBeDisabled();
    await window.getByLabel("Adresse").fill("https://nas.local:8000/tower");
    await window.getByRole("button", { name: "Verbindung testen" }).click();
    await expect(window.getByText("Verbindung steht", { exact: false }).first()).toBeVisible();
    await window.getByRole("button", { name: "Weiter" }).click();
    await expect(window.getByText("Schutz vor Löschen")).toBeVisible();
    await window.getByRole("button", { name: "Weiter" }).click();

    await expect(window.getByText("Welche Bereiche sichern hierher?")).toBeVisible();
    await expect(window.getByText("7 Einträge · bis zu 32 Sicherungen").first()).toBeVisible();
    for (const section of ["VMs", "Ordner", "Selbstsicherung"]) {
      await window.getByRole("switch", { name: section }).click();
    }
    expect(staged.writes).toEqual([]);
    await window.getByRole("button", { name: "Speicherort speichern" }).click();

    await expect(page).toHaveURL(/destination%3Anew$/);
    expect(staged.writes.map((w) => `${w.method} ${w.path}`)).toEqual([
      "POST /api/offsite/destinations",
      "POST /api/offsite/destinations/new/domains/containers",
      "POST /api/placement/default/containers/preview",
      "PUT /api/placement/default/containers",
      "POST /api/offsite/destinations/new/domains/flash",
    ]);
    expect(staged.writes[0].body).toMatchObject({ provider: "rest", settings: { url: "https://nas.local:8000/tower" } });
  });

  test("a section gets rules of its own in a window and gives them back there", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    const rules = page.getByText("Eigene Regeln: Wie lange aufheben, Kompression und Kopieren");
    await expect(rules).toBeVisible();
    await sectionRow(page, "Flash").getByRole("button", { name: "Regeln ändern" }).click();
    const window = page.getByRole("dialog", { name: "Regeln für Flash" });
    await expect(window.getByText("rclone:storagebox:bombvault/flash")).toBeVisible();

    await window.getByRole("radiogroup", { name: "Kompression" }).getByRole("radio", { name: "Aus" }).click();
    await expect.poll(() => staged.writes.length).toBe(1);
    expect(staged.writes[0]).toMatchObject({ method: "PUT", path: "/api/offsite/targets/t-box-flash", body: { compression: "off" } });

    await window.getByRole("button", { name: "Auf den Speicherort zurücksetzen" }).click();
    await expect.poll(() => staged.writes.length).toBe(2);
    expect((staged.writes[1].body as { follow: string[] }).follow).toEqual(["retention", "compression", "limits"]);
    await window.getByRole("button", { name: "Fertig" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("a shorter rule asks first, and the answer can switch the question off", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    const keep = page.getByRole("radiogroup", { name: "Wie lange aufheben" });
    await expect(keep.getByRole("radio", { name: "Lang" })).toBeChecked();

    await keep.getByRole("radio", { name: "Kurz" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("Weniger aufheben?");
    expect(staged.writes).toEqual([]);
    await dialog.getByRole("button", { name: "Zurück" }).click();
    await expect(keep.getByRole("radio", { name: "Lang" })).toBeChecked();
    expect(staged.writes).toEqual([]);

    await keep.getByRole("radio", { name: "Kurz" }).click();
    await page.getByRole("dialog").getByRole("checkbox", { name: "Nicht mehr fragen" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Trotzdem speichern" }).click();
    await expect.poll(() => staged.writes.length).toBe(1);
    expect(staged.writes[0]).toMatchObject({
      method: "PUT",
      path: "/api/offsite/destinations/box",
      body: { retention: { keepLast: 0, keepDaily: 7, keepWeekly: 4, keepMonthly: 3, keepYearly: 0 } },
    });
    await expect(page.getByRole("switch", { name: "Vor dem Verkürzen nachfragen" })).not.toBeChecked();
  });

  test("a section with a value of its own goes back to the location's, the primary copy only for its keep rules", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    // Flash holds retention, compression and limits. Containers is the primary
    // copy and holds all four, but goes back only for retention.
    await expect(page.getByRole("button", { name: "Auf den Speicherort zurücksetzen" })).toHaveCount(4);
    const keep = page.locator('[data-search-card="Wie lange aufheben"] li');
    await expect(keep).toHaveCount(2);
    await keep.filter({ hasText: "Flash" }).getByRole("button", { name: "Auf den Speicherort zurücksetzen" }).click();
    await expect.poll(() => staged.writes.length).toBe(1);
    expect(staged.writes[0]).toMatchObject({ method: "PUT", path: "/api/offsite/targets/t-box-flash" });
    expect((staged.writes[0].body as { follow: string[] }).follow).toEqual(["retention"]);
  });

  test("a folder on this host without delete protection has no copies, credentials or protection card", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto(locationUrl(LOCAL.id));
    await expect(page.getByText("Wie lange aufheben", { exact: true })).toBeVisible();
    await expect(page.getByText("Verbindung", { exact: true })).toBeVisible();
    for (const absent of ["Kopieren", "Anmeldedaten", "rclone.conf", "Löschschutz", "Löschschutz (append-only)"]) {
      await expect(page.getByText(absent, { exact: true })).toHaveCount(0);
    }
    await expect(page.getByRole("switch", { name: "Löschschutz (append-only)" })).toHaveCount(0);
  });

  test("a destination's connection is changed in a window that sends what was typed", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    await page.getByRole("button", { name: "Ändern", exact: true }).click();
    const window = page.getByRole("dialog", { name: `Verbindung von ${STORAGE_BOX.name} ändern` });
    await expect(window.getByRole("textbox", { name: "Server", exact: true })).toHaveValue("u123456.your-storagebox.de");
    await expect(window.getByRole("textbox", { name: "Passwort", exact: true })).toHaveValue("");
    await expect(window.getByRole("textbox", { name: /^Ordner/ })).toHaveValue("bombvault");
    const save = window.getByRole("button", { name: "Testen und speichern" });
    await expect(save).toBeDisabled();

    await window.getByRole("textbox", { name: "Server", exact: true }).fill("u999999.your-storagebox.de");
    await save.click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    expect(staged.writes).toEqual([
      { method: "PUT", path: "/api/offsite/destinations/box/connection", body: { settings: { host: "u999999.your-storagebox.de" } } },
    ]);
  });

  test("a refused change of the connection says what to do instead and keeps the window open", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    staged.connection = { ok: false, code: "destination-holds-backups", error: "this destination holds backups" };
    await page.goto(locationUrl(STORAGE_BOX.id));
    await page.getByRole("button", { name: "Mehr" }).click();
    await page.getByRole("menuitem", { name: "Verbindung ändern" }).click();
    const window = page.getByRole("dialog", { name: `Verbindung von ${STORAGE_BOX.name} ändern` });

    await window.getByRole("textbox", { name: /^Ordner/ }).fill("anderswo");
    await window.getByRole("button", { name: "Testen und speichern" }).click();
    await expect(window.getByText("Leg einen zweiten Speicherort an und zeig mit den Einträgen dorthin.", { exact: false })).toBeVisible();
    await expect(window.getByRole("button", { name: "Nicht verbunden" })).toBeVisible();
    expect(staged.writes[0].body).toEqual({ dir: "anderswo" });
  });

  test("a destination is removed after the window said what is detached and what stays", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    await page.getByRole("button", { name: "Mehr" }).click();
    await page.getByRole("menuitem", { name: "Speicherort entfernen" }).click();
    const window = page.getByRole("dialog", { name: `${STORAGE_BOX.name} entfernen?` });
    await expect(window.getByText("Speicherort entfernen, Sicherungen behalten")).toBeVisible();
    await expect(window.getByRole("listitem")).toHaveCount(3);
    await expect(window.getByRole("listitem").first()).toContainText("7 Einträge · 62 Sicherungen");
    await expect(window.getByRole("radio", { name: /Sicherungen dort löschen/ })).not.toBeChecked();
    expect(staged.writes).toEqual([]);

    await window.getByRole("button", { name: "Speicherort entfernen" }).click();
    await expect(page).toHaveURL(/\/storage$/);
    expect(staged.writes).toEqual([{ method: "POST", path: "/api/storage/locations/destination%3Abox/removal", body: { expect: REMOVAL } }]);
  });

  test("a destination is removed with its backups on the second click after the window named what is deleted, kept and lost", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    await page.getByRole("button", { name: "Mehr" }).click();
    await page.getByRole("menuitem", { name: "Speicherort entfernen" }).click();
    const window = page.getByRole("dialog", { name: `${STORAGE_BOX.name} entfernen?` });
    await sheetUp(window);
    await window.getByRole("radio", { name: /Sicherungen dort löschen/ }).click();

    await expect(window.getByRole("listitem").filter({ hasText: "Flash" })).toContainText("Bleibt: Der Löschschutz verweigert das Löschen.");
    await expect(window.getByText("71 Sicherungen · 8 Einträge · 12 davon liegen nirgends sonst")).toBeVisible();
    await expect(window.getByText("Diese Einträge verlieren ihre einzige Sicherung:")).toBeVisible();
    await expect(window.getByText("paperless", { exact: true })).toBeVisible();

    await expect(window.getByRole("textbox")).toHaveCount(0);
    await window.getByRole("button", { name: "Entfernen und löschen" }).click();
    const sure = window.getByRole("button", { name: "Wirklich löschen, letzte Sicherungen eingeschlossen?" });
    await expect(sure).toBeVisible();
    expect(staged.writes).toEqual([]);

    await sure.click();
    await expect(page).toHaveURL(/\/storage$/);
    await expect(page.getByText(`Die Sicherungen in ${STORAGE_BOX.name} werden im Hintergrund gelöscht.`, { exact: false })).toBeVisible();
    expect(staged.writes).toEqual([
      { method: "POST", path: "/api/storage/locations/destination%3Abox/erasure", body: { expect: REMOVAL, lastCopies: ["container:paperless"] } },
    ]);
  });

  test("a section's copy moves to another storage location after the window said what it copies", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    await sectionRow(page, "Flash").getByRole("button", { name: "Umziehen" }).click();
    const window = page.getByRole("dialog", { name: "Kopie von Flash umziehen" });
    // The Storage Box itself and a place flash already copies to are no choice.
    await expect(window.getByRole("radio")).toHaveCount(1);
    const start = window.getByRole("button", { name: "Umziehen" });
    await expect(start).toBeDisabled();

    await window.getByRole("radio", { name: B2.name }).click();
    await expect(window.getByText(MOVE.to)).toBeVisible();
    await expect(window.getByText("14 Sicherungen · 14 davon fehlen am neuen Ort noch")).toBeVisible();
    await expect(window.getByText("läuft im Hintergrund", { exact: false })).toContainText("Du verfolgst ihn auf der Übersicht.");
    expect(staged.writes).toEqual([]);

    await start.click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(page.getByText(`Die Kopie von Flash zieht nach ${B2.name} um`)).toBeVisible();
    expect(staged.writes).toEqual([{ method: "POST", path: "/api/offsite/targets/t-box-flash/move", body: { to: "b2" } }]);
  });

  test("a move the server refuses says what to do instead and cannot be started", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    staged.move = { ok: false, code: "move-direct-repo", error: "entries back up straight to the old place" };
    await page.goto(locationUrl(STORAGE_BOX.id));
    await sectionRow(page, "Flash").getByRole("button", { name: "Umziehen" }).click();
    const window = page.getByRole("dialog", { name: "Kopie von Flash umziehen" });

    await window.getByRole("radio", { name: B2.name }).click();
    await expect(window.getByText("Stell diese Einträge erst auf Lokal um", { exact: false })).toBeVisible();
    await expect(window.getByRole("button", { name: "Umziehen" })).toBeDisabled();
    expect(staged.writes).toEqual([]);
  });

  test("a section that is moving says so on its row, and the overview follows it like a copy", async ({ page }) => {
    await stageStorage(page, 1280);
    await stageProgress(page, { key: MOVE.key, phase: "replicate", percent: 40, active: true, snapshotIndex: 3, snapshotTotal: 14 });
    await page.goto(locationUrl(STORAGE_BOX.id));

    const row = sectionRow(page, "Flash");
    await expect(row.getByRole("status")).toHaveText("Zieht um · Sicherung 3 von 14");
    await expect(row.getByRole("button", { name: "Umziehen" })).toHaveCount(0);
    await expect(sectionRow(page, "Container").getByRole("button", { name: "Umziehen" })).toBeVisible();

    await page.goto("/dashboard");
    const head = page.getByTestId("status-head");
    await expect(head).toContainText("Off-site-Kopie läuft");
    await expect(head).toContainText("Sicherung 3 von 14");
  });

  test("the rclone.conf card shows the remote's section without its secret", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto(locationUrl(STORAGE_BOX.id));
    const section = page.getByLabel("[storagebox]");
    await expect(section).toContainText("type = sftp");
    await expect(section).toContainText("host = u123456.your-storagebox.de");
    await expect(section).toContainText("pass = verborgen");
    await expect(page.getByText("storagebox · nas")).toBeVisible();
  });

  test("a section's folder is changed in a window on the page of its location", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(LOCAL.id));
    // A typed path is edited in the window the section's rules open.
    await sectionRow(page, "VMs").getByRole("button", { name: "Regeln ändern" }).click();
    await page.getByRole("dialog", { name: "Regeln für VMs" }).getByRole("button", { name: "Ort eintippen" }).click();
    const window = page.getByRole("dialog", { name: "VMs-Pfad" });
    await window.getByRole("tab", { name: "Remote" }).click();
    await window.getByPlaceholder("s3:bucket/path", { exact: false }).fill("rest:http://nas:8000/tower");
    await window.getByRole("button", { name: "Fertig" }).click();

    await expect.poll(() => staged.writes.length).toBe(1);
    expect(staged.writes[0]).toMatchObject({ method: "PUT", path: "/api/settings", body: { vmsPath: "rest:http://nas:8000/tower" } });
  });

  test("the chosen media servers carry the round mark, and the list has no checkbox", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto("/storage");
    // The list closes when the page under it scrolls, and bringing the button
    // into view scrolls it.
    const picker = page.getByRole("button", { name: "Mediaserver auswählen" });
    await picker.scrollIntoViewIfNeeded();
    await expect(async () => {
      await picker.click();
      await expect(page.getByRole("option", { name: "jellyfin" })).toHaveAttribute("aria-selected", "true", { timeout: 1000 });
    }).toPass();
    await expect(page.locator('input[type="checkbox"]')).toHaveCount(0);
  });

  test("the settings tile lists the storage locations and keeps only the cards without a place on the storage pages", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto("/settings/storage");
    for (const shown of ["Wie lange aufheben", "Speicherorte", "Speicherorte je Bereich"]) {
      await expect(page.locator(`[data-search-card="${shown}"]`)).toBeVisible();
    }
    for (const moved of ["Backup-Pfade", "Vorgaben für Speicherorte", "Streaming", "Lokale Aufbewahrung", "Off-site-Aufbewahrung"]) {
      await expect(page.getByRole("heading", { name: moved, exact: true })).toHaveCount(0);
    }
    await page.getByRole("listitem").filter({ has: page.getByRole("link", { name: B2.name }) }).click();
    await expect(page).toHaveURL(new RegExp(`${encodeURIComponent(B2.id)}$`));
  });

  test("the restore folder gets a subfolder per section and exceptions in the settings", async ({ page }) => {
    await stageStorage(page, 1280);
    await page.goto("/settings/restore");
    await expect(page.getByRole("switch", { name: "Unterordner pro Bereich" })).toBeVisible();
    await page.getByRole("button", { name: "Ausnahme", exact: true }).click();
    await expect(page.getByRole("menuitem").first()).toBeVisible();
  });

  test("the tamper test runs against the location's own target", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    // The staged copy is switched off, and the server refuses to test one.
    const on = { ...REST, sections: REST.sections.map((s) => ({ ...s, enabled: true })) };
    await page.route(
      (url) => decodeURIComponent(url.pathname) === `/api/storage/locations/${REST.id}`,
      (route) => route.fulfill({ json: { ok: true, location: on } }),
    );
    await page.goto(locationUrl(REST.id));
    await expect(page.getByText("Zuletzt: Löschen verweigert", { exact: false })).toBeVisible();
    await page.getByRole("button", { name: "Testen", exact: true }).click();
    await expect.poll(() => staged.writes.map((w) => w.path)).toEqual(["/api/offsite/targets/t-rest/tamper-test"]);
    await expect(page.getByRole("button", { name: "Bestanden" })).toBeVisible();
  });

  test("a location without delete protection is accepted through its own route, and one with it has nothing to accept", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.route(
      (url) => url.pathname.endsWith("/risk-accepted"),
      (route) => {
        const request = route.request();
        staged.writes.push({ method: request.method(), path: new URL(request.url()).pathname, body: request.postDataJSON() });
        return route.fulfill({ json: { ok: true, location: { ...STORAGE_BOX, protection: { ...STORAGE_BOX.protection, riskAccepted: true } } } });
      },
    );
    await page.goto(locationUrl(STORAGE_BOX.id));
    const accept = page.getByRole("switch", { name: "Ohne Löschschutz akzeptieren" });
    await expect(accept).toHaveAttribute("aria-checked", "false");
    await accept.click();
    await expect.poll(() => staged.writes).toEqual([
      { method: "PUT", path: `/api/storage/locations/${encodeURIComponent(STORAGE_BOX.id)}/risk-accepted`, body: { accepted: true } },
    ]);

    await page.goto(locationUrl(REST.id));
    await expect(page.getByText("Jede Kopie an diesen Speicherort ist ausgeschaltet", { exact: false })).toBeVisible();
    await expect(page.getByRole("switch", { name: "Ohne Löschschutz akzeptieren" })).toHaveCount(0);
  });

  test("a location whose only copy is switched off offers no tamper test", async ({ page }) => {
    const staged = await stageStorage(page, 1280);
    await page.goto(locationUrl(REST.id));
    await expect(page.getByText("Jede Kopie an diesen Speicherort ist ausgeschaltet", { exact: false })).toBeVisible();
    await expect(page.getByRole("button", { name: "Testen", exact: true })).toHaveCount(0);
    expect(staged.writes).toEqual([]);
  });
});

// A folder of domain paths has no record of its own, so its name goes to the
// location's route and not into the settings.
test("the folder the sections share is renamed through its own route", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop-1280", "one desktop project is enough for the behaviour");
  const staged = await stageStorage(page, 1280);
  await page.route(
    (url) => url.pathname.endsWith("/name"),
    (route) => {
      const request = route.request();
      staged.writes.push({ method: request.method(), path: new URL(request.url()).pathname, body: request.postDataJSON() });
      return route.fulfill({ json: { ok: true, location: { ...LOCAL, name: "Keller-NAS", renamed: true } } });
    },
  );
  await page.goto(locationUrl(LOCAL.id));
  const name = page.getByRole("textbox", { name: "Name" });
  await name.fill("Keller-NAS");
  await name.press("Enter");
  await expect.poll(() => staged.writes.length).toBe(1);
  expect(staged.writes).toEqual([
    { method: "PUT", path: `/api/storage/locations/${encodeURIComponent(LOCAL.id)}/name`, body: { name: "Keller-NAS" } },
  ]);
});
