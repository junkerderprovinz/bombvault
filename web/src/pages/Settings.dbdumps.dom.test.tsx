// @vitest-environment jsdom
// The switch that stops every database dump at once sits with the domains, and
// switching it off has to name the databases whose dump is the only consistent
// copy there is, by name, before it is too late to notice.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { Container, Settings } from "../lib/api";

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
    containersPath: "backups/containers",
    vmsPath: "backups/vms",
    flashPath: "backups/flash",
    filesPath: "backups/files",
    configPath: "backups/config",
    restoreFolder: "restore",
    containersSchedule: "off",
    vmsSchedule: "off",
    flashSchedule: "off",
    filesSchedule: "off",
    configSchedule: "off",
    containersOffsite: "",
    vmsOffsite: "",
    flashOffsite: "",
    configOffsite: "",
    filesOffsite: "",
    containersOffsiteSchedule: "",
    vmsOffsiteSchedule: "",
    flashOffsiteSchedule: "",
    configOffsiteSchedule: "",
    filesOffsiteSchedule: "",
    everythingSchedule: "",
    everythingPreHook: "",
    everythingPostHook: "",
    retentionKeepLast: 5,
    retentionKeepDaily: 7,
    retentionKeepWeekly: 4,
    retentionKeepMonthly: 6,
    retentionKeepYearly: 0,
    defaultLanguage: "en",
    registryAuths: [],
    ...over,
  } as unknown as Settings;
}

function container(over: Partial<Container> = {}): Container {
  return {
    name: "immich_postgres",
    image: "postgres:16",
    state: "running",
    status: "Up",
    ip: "",
    installed: true,
    includeInSchedule: true,
    lastBackup: null,
    lastBackupStarted: null,
    preHook: "",
    postHook: "",
    stopContainers: [],
    excludes: [],
    lastUpdateCheck: 0,
    lastUpdateResult: "",
    stack: "",
    dbEngine: "postgres",
    dbSuggestedEngine: "",
    dbTier: "curated",
    dbDumpOff: false,
    dbDumpEngine: "",
    dbDumpLabelOff: false,
    dbDumpsGlobalOff: false,
    dbDataCoverage: "live",
    dbDumpHookOverlap: false,
    ...over,
  };
}

const putBodies: Settings[] = [];
let settingsOnServer = baseSettings();
let containersOnServer: Container[] = [];

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: () =>
      Promise.resolve({ ok: true, settings: settingsOnServer, hostMountRoot: "/host/user", platform: "unraid" }),
    putSettings: (s: Settings) => {
      putBodies.push(s);
      return Promise.resolve({ ok: true });
    },
    getAuth: () => Promise.resolve({ enabled: false, authed: false }),
    listContainers: () => Promise.resolve({ ok: true, containers: containersOnServer }),
    listVMs: () => Promise.resolve({ ok: true, vms: [] }),
    listFileSets: () => Promise.resolve({ ok: true, fileSets: [] }),
    listZFSDatasets: () => Promise.resolve({ ok: true, datasets: [] }),
    getStatus: () => Promise.resolve({ ok: true }),
  };
});

const { SettingsPage } = await import("./Settings");

function stubMatchMedia() {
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
}

function stubResizeObserver() {
  window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
}

async function renderGeneralPage() {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={["/settings/general"]}>
        <Routes>
          <Route
            path="/settings/:page"
            element={
              <I18nProvider>
                <ToastProvider>
                  <SettingsPage />
                </ToastProvider>
              </I18nProvider>
            }
          />
        </Routes>
      </MemoryRouter>
    );
  });
}

function dumpsToggle() {
  return screen.getAllByRole("switch", { name: en["settings.dbDumps"] })[0];
}

beforeEach(() => {
  stubMatchMedia();
  stubResizeObserver();
  putBodies.length = 0;
  settingsOnServer = baseSettings();
  containersOnServer = [];
});

afterEach(cleanup);

describe("the switch for every database dump", () => {
  it("stands on General right under the switch for the containers it acts on", async () => {
    await renderGeneralPage();

    const row = dumpsToggle().closest("[data-search-row]");
    expect(row?.closest("[data-search-card]")?.getAttribute("data-search-card")).toBe(en["settings.domains"]);
    expect(row?.previousElementSibling?.getAttribute("data-search-row")).toBe(en["settings.containersEnabled"]);
  });

  it("goes away while containers are switched off", async () => {
    settingsOnServer = baseSettings({ containersEnabled: false });
    await renderGeneralPage();

    expect(screen.queryByRole("switch", { name: en["settings.dbDumps"] })).toBeNull();
  });

  it("names the databases that are left with no consistent copy", async () => {
    containersOnServer = [
      container({ name: "immich_postgres", dbDataCoverage: "live" }),
      container({ name: "nextcloud_db", dbDataCoverage: "none" }),
      container({ name: "paperless_db", dbDataCoverage: "stopped" }),
    ];
    await renderGeneralPage();

    fireEvent.click(dumpsToggle());
    await screen.findByText(en["settings.dbDumpsOffAsk"]);
    const question = document.querySelector(".glim-confirm-warning")!;
    expect(question.textContent).toContain("immich_postgres");
    expect(question.textContent).toContain("nextcloud_db");
    expect(question.textContent).not.toContain("paperless_db");
    expect(putBodies).toHaveLength(0);
  });

  it("names only the databases whose dump runs and is the only consistent copy", async () => {
    containersOnServer = [
      container({ name: "immich_postgres", dbDataCoverage: "live" }),
      container({ name: "switched_off_db", dbDataCoverage: "live", dbDumpOff: true }),
      container({ name: "label_off_db", dbDataCoverage: "none", dbDumpLabelOff: true }),
      container({
        name: "unconfirmed_db",
        dbTier: "lookalike",
        dbEngine: "",
        dbSuggestedEngine: "mysql",
        dbDataCoverage: "live",
      }),
      container({
        name: "confirmed_db",
        dbTier: "lookalike",
        dbEngine: "",
        dbSuggestedEngine: "mysql",
        dbDumpEngine: "mysql",
        dbDataCoverage: "none",
      }),
      container({ name: "unknown_db", dbDataCoverage: "unknown" }),
      container({ name: "by_label_db", dbTier: "label", dbDumpOff: true, dbDataCoverage: "live" }),
    ];
    await renderGeneralPage();

    fireEvent.click(dumpsToggle());
    await screen.findByText(en["settings.dbDumpsOffAsk"]);
    const question = document.querySelector(".glim-confirm-warning")!;
    expect(question.textContent).toContain("immich_postgres");
    expect(question.textContent).toContain("confirmed_db");
    expect(question.textContent).toContain("by_label_db");
    for (const quiet of ["switched_off_db", "label_off_db", "unconfirmed_db", "unknown_db"]) {
      expect(question.textContent).not.toContain(quiet);
    }
  });

  it("asks beside the switch with no warning when no database depends on its dump", async () => {
    containersOnServer = [container({ dbDataCoverage: "stopped" })];
    await renderGeneralPage();

    fireEvent.click(dumpsToggle());
    expect(await screen.findByText(en["settings.dbDumpsOffAsk"])).toBeTruthy();
    expect(document.querySelector(".glim-confirm-warning")).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("switches every dump off on the second flip", async () => {
    await renderGeneralPage();

    fireEvent.click(dumpsToggle());
    expect(putBodies).toHaveLength(0);
    fireEvent.click(dumpsToggle());

    await waitFor(() => expect(putBodies).toHaveLength(1));
    expect(putBodies[0].dbDumpsEnabled).toBe(false);
  });

  it("leaves the switch on when the question is let go with Escape", async () => {
    await renderGeneralPage();

    fireEvent.click(dumpsToggle());
    fireEvent.keyDown(dumpsToggle(), { key: "Escape" });

    expect(screen.queryByText(en["settings.dbDumpsOffAsk"])).toBeNull();
    expect(dumpsToggle().getAttribute("aria-checked")).toBe("true");
    expect(putBodies).toHaveLength(0);
  });

  it("switches back on without asking", async () => {
    settingsOnServer = baseSettings({ dbDumpsEnabled: false });
    await renderGeneralPage();

    fireEvent.click(dumpsToggle());
    await waitFor(() => expect(putBodies).toHaveLength(1));
    expect(putBodies[0].dbDumpsEnabled).toBe(true);
  });
});
