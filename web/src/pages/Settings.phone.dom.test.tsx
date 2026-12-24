// @vitest-environment jsdom
// Settings on a phone, which has no sidebar: Anomalies opens from the list,
// signing out is its last row, and an open page has its way back in the head.
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AnomalySummary, Settings } from "../lib/api";
import { I18nProvider, en } from "../lib/i18n";
import { SessionContext } from "../lib/session";
import { ToastProvider } from "../lib/toast";
import { AnomalyProvider } from "../lib/useAnomalies";

const signOut = vi.fn(async () => undefined);
let anomalyEnabled = true;
vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  getSettings: async () => ({
    ok: true,
    settings: { defaultLanguage: "en", registryAuths: [], containersEnabled: true, anomalyEnabled } as unknown as Settings,
    hostMountRoot: "/host/user",
    platform: "unraid",
  }),
  getAnomalySummary: async () => ({
    ok: true,
    summary: { enabled: anomalyEnabled, ready: true, generation: 1, open: { critical: 1, warning: 2, info: 4 } } as AnomalySummary,
  }),
  signOut: () => signOut(),
}));

let phone = true;
vi.stubGlobal("matchMedia", (media: string) => ({
  get matches() {
    return !phone && media.includes("min-width");
  },
  media,
  addEventListener: () => undefined,
  removeEventListener: () => undefined,
}));

const { SettingsPage } = await import("./Settings");

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}

async function open(path = "/settings", session = { endable: true, relayed: false }) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <I18nProvider>
        <ToastProvider>
          <AnomalyProvider>
            <SessionContext.Provider value={session}>
              <Routes>
                <Route path="/settings/:page?" element={<SettingsPage />} />
                <Route path="*" element={null} />
              </Routes>
              <Where />
            </SessionContext.Provider>
          </AnomalyProvider>
        </ToastProvider>
      </I18nProvider>
    </MemoryRouter>,
  );
  await act(async () => {});
}

const rows = () => within(screen.getByRole("navigation", { name: en["settings.title"] })).getAllByRole("link");
const TOP = ["/settings/general", "/settings/look", "/anomalies"];
const where = () => screen.getByTestId("where").textContent;

beforeEach(() => {
  localStorage.setItem("bv-lang", "en");
  phone = true;
  anomalyEnabled = true;
  signOut.mockClear();
});
afterEach(() => {
  cleanup();
  localStorage.clear();
  delete document.documentElement.dataset.layout;
});

describe("the list", () => {
  it("starts with General and Appearance, then opens Anomalies, which counts the open findings", async () => {
    await open();
    expect(rows().slice(0, 3).map((row) => row.getAttribute("href"))).toEqual(TOP);
    const anomalies = rows()[2];
    expect(within(anomalies).getByLabelText(en["anomaly.navCountAria"].replace("{n}", "3")).textContent).toBe("3");
    fireEvent.click(anomalies);
    expect(where()).toBe("/anomalies");
  });

  it("keeps Anomalies out of the saved order of the pages", async () => {
    await open();
    const general = rows()[0];
    expect(general.textContent?.trim()).toBe(en["settings.tab.general"]);
    await act(async () => {
      fireEvent.keyDown(general, { key: "ArrowDown", altKey: true });
    });
    const saved = JSON.parse(localStorage.getItem("bombvault.settingsOrder") ?? "[]") as string[];
    expect(saved).toHaveLength(15);
    expect(saved).not.toContain("/anomalies");
    expect(rows()[1].getAttribute("href")).toBe("/anomalies");
  });

  it("puts Anomalies below Appearance in the list without cards too", async () => {
    document.documentElement.dataset.layout = "flat";
    await open();
    expect(rows().slice(0, 3).map((row) => row.getAttribute("href"))).toEqual(TOP);
    expect(rows().filter((row) => row.getAttribute("href") === "/anomalies")).toHaveLength(1);
  });

  it("has no row for Anomalies while detection is off, and none beside the sidebar", async () => {
    anomalyEnabled = false;
    await open();
    expect(rows()[0].getAttribute("href")).toBe("/settings/general");
    cleanup();
    anomalyEnabled = true;
    phone = false;
    await open("/settings/look");
    expect(rows()[0].getAttribute("href")).toBe("/settings/general");
  });
});

describe("the last row", () => {
  // jsdom's location.reload cannot be spied on, so the reload is seen on a stand-in.
  it("signs out and reloads", async () => {
    const reload = vi.fn();
    vi.stubGlobal("location", { ...window.location, reload });
    await open();
    const button = screen.getByRole("button", { name: en["auth.logout"] });
    expect(rows().at(-1)!.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await act(async () => {
      fireEvent.click(button);
    });
    expect(signOut).toHaveBeenCalledTimes(1);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("is absent where nobody signs in, and beside the sidebar, which has its own", async () => {
    await open("/settings", { endable: false, relayed: false });
    expect(screen.queryByRole("button", { name: en["auth.logout"] })).toBeNull();
    cleanup();
    phone = false;
    await open("/settings/look");
    expect(screen.queryByRole("button", { name: en["auth.logout"] })).toBeNull();
  });

  it("says how the phone is signed in through the relay, where signing out goes nowhere", async () => {
    await open("/settings", { endable: false, relayed: true });
    expect(screen.queryByRole("button", { name: en["auth.logout"] })).toBeNull();
    expect(screen.getByTestId("session-relayed").textContent).toContain(en["auth.relaySignedIn"]);
  });
});

describe("the head", () => {
  it("is named after Settings on the list and leads back to the bar", async () => {
    await open();
    expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual([en["settings.title"]]);
    expect(document.querySelector(".glim-page-head a")?.getAttribute("href")).toBe("/dashboard");
  });

  it("is named after an open page and leads back to the list", async () => {
    await open("/settings/look");
    const heading = screen.getByRole("heading", { level: 1, name: en["settings.tab.look"] });
    fireEvent.click(heading.closest("header")!.querySelector("a")!);
    expect(where()).toBe("/settings");
  });
});
