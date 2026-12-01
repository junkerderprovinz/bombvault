// @vitest-environment jsdom
// The Settings pages as GlimStone's settings navigation: tiles in the order the
// person dragged them into, a list in titled groups and the app's own order
// without cards, and the router behind every tile.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { Settings } from "../lib/api";

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: () =>
      Promise.resolve({
        ok: true,
        settings: { defaultLanguage: "en", registryAuths: [], containersEnabled: true } as unknown as Settings,
        hostMountRoot: "/host/user",
        platform: "unraid",
      }),
    putSettings: () => Promise.resolve({ ok: true }),
    getAuth: () => Promise.resolve({ enabled: false, authed: false }),
    listContainers: () => Promise.resolve({ ok: true, containers: [] }),
    listVMs: () => Promise.resolve({ ok: true, vms: [] }),
    listFileSets: () => Promise.resolve({ ok: true, fileSets: [] }),
    getStatus: () => Promise.resolve({ ok: true }),
    getDrills: () => Promise.resolve({ ok: true, drills: [], latest: null }),
  };
});

const { SettingsPage } = await import("./Settings");

const ORDER = "bombvault.settingsOrder";

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}

async function renderAt(path: string) {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route
            path="/settings/:page?"
            element={
              <I18nProvider>
                <ToastProvider>
                  <SettingsPage />
                  <Where />
                </ToastProvider>
              </I18nProvider>
            }
          />
        </Routes>
      </MemoryRouter>
    );
  });
}

function tiles(): HTMLElement[] {
  return within(screen.getByRole("navigation", { name: en["settings.title"] })).getAllByRole("link");
}

const names = () => tiles().map((tile) => tile.textContent?.trim());

beforeEach(() => {
  localStorage.setItem("bv-lang", "en");
});

afterEach(() => {
  cleanup();
  localStorage.clear();
  delete document.documentElement.dataset.layout;
});

it("stands the tiles in the saved order with cards, a page it does not know after them and Info last", async () => {
  localStorage.setItem(ORDER, JSON.stringify(["info", "system", "general"]));
  await renderAt("/settings/look");
  expect(names().slice(0, 3)).toEqual([en["settings.tab.system"], en["settings.tab.general"], en["settings.tab.look"]]);
  expect(names().at(-1)).toBe(en["activityLog.glyphInfo"]);
  expect(tiles()).toHaveLength(15);
  // The group titles belong to the list without cards, not to the tiles.
  expect(within(screen.getByRole("navigation", { name: en["settings.title"] })).queryAllByRole("group")).toHaveLength(0);
});

it("marks the open page's tile and links every tile to its page", async () => {
  await renderAt("/settings/look");
  const current = tiles().filter((tile) => tile.getAttribute("aria-current") === "page");
  expect(current.map((tile) => tile.textContent?.trim())).toEqual([en["settings.tab.look"]]);
  expect(tiles()[0].getAttribute("href")).toBe("/settings/general");
});

it("opens a page from its tile without leaving the app", async () => {
  await renderAt("/settings/look");
  const storage = tiles().find((tile) => tile.textContent?.trim() === en["storage.title"])!;
  await act(async () => {
    fireEvent.click(storage);
  });
  expect(screen.getByTestId("where").textContent).toBe("/settings/storage");
});

it("moves a tile with Alt and an arrow and keeps the new order", async () => {
  await renderAt("/settings/look");
  const look = tiles()[1];
  await act(async () => {
    fireEvent.keyDown(look, { key: "ArrowDown", altKey: true });
  });
  const saved = JSON.parse(localStorage.getItem(ORDER) ?? "[]") as string[];
  expect(saved.slice(0, 3)).toEqual(["general", "notifications", "look"]);
  expect(names().slice(0, 3)).toEqual([en["settings.tab.general"], en["settings.tab.notifications"], en["settings.tab.look"]]);
});

it("lists the pages in four titled groups in the app's own order without cards, where nothing moves", async () => {
  document.documentElement.dataset.layout = "flat";
  localStorage.setItem(ORDER, JSON.stringify(["system", "general"]));
  await renderAt("/settings/look");
  const nav = screen.getByRole("navigation", { name: en["settings.title"] });
  const groups = within(nav).getAllByRole("group");
  expect(groups.map((g) => document.getElementById(g.getAttribute("aria-labelledby")!)?.textContent)).toEqual([
    en["settings.group.app"],
    en["settings.group.backup"],
    en["settings.group.access"],
    en["settings.group.about"],
  ]);
  const rows = (name: string) => within(within(nav).getByRole("group", { name })).getAllByRole("link").map((link) => link.textContent?.trim());
  expect(rows(en["settings.group.app"])).toEqual([en["settings.tab.general"], en["settings.tab.look"], en["settings.tab.notifications"]]);
  expect(rows(en["settings.group.about"])).toEqual([en["settings.tab.system"], en["activityLog.glyphInfo"]]);

  await act(async () => {
    fireEvent.keyDown(tiles()[1], { key: "ArrowDown", altKey: true });
  });
  expect(JSON.parse(localStorage.getItem(ORDER) ?? "[]")).toEqual(["system", "general"]);
});

it("leads a page back to the list with a link named after Settings", async () => {
  await renderAt("/settings/look");
  const back = screen.getByRole("link", { name: en["settings.title"] });
  expect(back.getAttribute("href")).toBe("/settings");
  await act(async () => {
    fireEvent.click(back);
  });
  expect(screen.getByTestId("where").textContent).toBe("/settings");
});
