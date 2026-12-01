// @vitest-environment jsdom
// /settings alone reopens the page seen last where the page column stands
// beside the tiles, so a sidebar link or a bookmark to Settings lands where the
// person left off. Where it has no room, as on a phone, it is the list of pages.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { I18nProvider } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { Settings } from "../lib/api";

function baseSettings(over: Partial<Settings> = {}): Settings {
  return {
    encryptionEnabled: true,
    containersEnabled: true,
    vmsEnabled: false,
    flashEnabled: false,
    filesEnabled: false,
    configEnabled: false,
    receiverEnabled: false,
    fleetEnabled: false,
    pullEnabled: false,
    dbDumpsEnabled: true,
    containersSchedule: "off",
    vmsSchedule: "off",
    flashSchedule: "off",
    filesSchedule: "off",
    configSchedule: "off",
    retentionKeepLast: 5,
    retentionKeepDaily: 7,
    retentionKeepWeekly: 4,
    retentionKeepMonthly: 6,
    defaultLanguage: "en",
    registryAuths: [],
    drDrillTarget: "",
    drDrillTargetVm: "",
    anomalyEnabled: true,
    anomalySensitivity: "balanced",
    anomalyNotifyMin: "critical",
    anomalyRetentionHold: true,
    ...over,
  } as unknown as Settings;
}


// A reply that never comes keeps the page waiting for its settings.
const reply = vi.hoisted(() => ({ pending: false }));

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: () =>
      reply.pending
        ? new Promise(() => {})
        : Promise.resolve({ ok: true, settings: baseSettings(), hostMountRoot: "/host/user", platform: "unraid" }),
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

function stubBrowser() {
  window.matchMedia = ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
}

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

beforeEach(() => {
  stubBrowser();
  localStorage.setItem("bv-lang", "en");
});

afterEach(() => {
  cleanup();
  reply.pending = false;
  localStorage.removeItem("bv-lang");
  localStorage.removeItem("bombvault.settingsPage");
});

describe("beside room for a page", () => {
  // jsdom lays nothing out, so the page column is said to be drawn.
  beforeEach(() => {
    vi.spyOn(Element.prototype, "getClientRects").mockReturnValue([new DOMRect(0, 0, 640, 480)] as unknown as DOMRectList);
  });
  afterEach(() => vi.restoreAllMocks());

  it("reopens the page seen last when Settings is opened without a page", async () => {
    localStorage.setItem("bombvault.settingsPage", "notifications");
    await renderAt("/settings");
    expect(screen.getByTestId("where").textContent).toBe("/settings/notifications");
    expect(localStorage.getItem("bombvault.settingsPage")).toBe("notifications");
  });

  it("opens General when no page was seen yet", async () => {
    await renderAt("/settings");
    expect(screen.getByTestId("where").textContent).toBe("/settings/general");
  });

  it("names the page in the address before the settings have loaded", async () => {
    reply.pending = true;
    localStorage.setItem("bombvault.settingsPage", "notifications");
    await renderAt("/settings");
    expect(screen.getByTestId("where").textContent).toBe("/settings/notifications");
  });
});

it("stays on the list of pages where the page column has no room beside it", async () => {
  localStorage.setItem("bombvault.settingsPage", "notifications");
  await renderAt("/settings");
  expect(screen.getByTestId("where").textContent).toBe("/settings");
  const tiles = screen.getByRole("navigation", { name: "Settings" });
  expect(tiles.querySelector('[aria-current="page"]')).toBeNull();
  expect(tiles.closest("[data-root]")).not.toBeNull();
  expect(document.querySelector("[data-settings-page]")).toBeNull();
});
