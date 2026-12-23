// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider, en } from "../../../lib/i18n";
import { ToastProvider } from "../../../lib/toast";
import type { Settings } from "../../../lib/api";
import { SettingsStoreContext, type SettingsStore } from "../settingsStore";

vi.mock("../../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../../lib/api")>()),
  listItems: () => Promise.resolve({ ok: true, items: [] }),
}));
vi.mock("../WeekCard", () => ({ WeekCard: () => null }));
vi.mock("../IdleSection", () => ({ IdleSection: () => null }));
vi.mock("../../../components/containers/BackupOrderPanel", () => ({ BackupOrderPanel: () => null }));

const { SchedulesPage } = await import("./SchedulesPage");

const START = {
  containersEnabled: true,
  vmsEnabled: false,
  flashEnabled: false,
  filesEnabled: false,
  zfsEnabled: false,
  configEnabled: false,
  containersSchedule: "off",
  containersOffsiteSchedule: "",
  containersOffsite: "",
  everythingSchedule: "off",
  everythingPreHook: "",
  everythingPostHook: "",
  noOffsiteByChoice: true,
  restartHealthWait: true,
  restartHealthTimeoutSec: 120,
} as unknown as Settings;

let stored: Partial<Settings> = {};

function Harness() {
  const [settings, setSettings] = useState(START);
  const store = {
    settings,
    allTargets: [],
    containers: [],
    vms: [],
    fieldPulse: {},
    schedFieldBusy: {},
    schedFieldShake: {},
    mergedFieldBusy: {},
    mergedFieldShake: {},
    scheduleField: (key: keyof Settings, value: unknown) => {
      stored = { ...stored, [key]: value };
      setSettings((s) => ({ ...s, [key]: value }));
    },
    scheduleUpdate: vi.fn(),
    autoSaveScheduleField: vi.fn(),
    autoSaveField: vi.fn(),
  } as unknown as SettingsStore;
  return (
    <SettingsStoreContext.Provider value={store}>
      <SchedulesPage />
    </SettingsStoreContext.Provider>
  );
}

async function show() {
  await act(async () => {
    render(
      <MemoryRouter>
        <I18nProvider>
          <ToastProvider>
            <Harness />
          </ToastProvider>
        </I18nProvider>
      </MemoryRouter>
    );
  });
  return screen.getByLabelText(en["settings.restartHealthTimeoutLabel"]) as HTMLInputElement;
}

function type(field: HTMLInputElement, keys: string) {
  fireEvent.change(field, { target: { value: "" } });
  for (const k of keys) fireEvent.change(field, { target: { value: field.value + k } });
}

beforeEach(() => localStorage.setItem("bv-lang", "en"));
afterEach(() => {
  cleanup();
  localStorage.clear();
  stored = {};
});

it("takes a wait typed digit by digit even when it starts below the smallest one", async () => {
  const field = await show();
  type(field, "300");
  expect(field.value).toBe("300");
  expect(stored.restartHealthTimeoutSec).toBe(300);
});

it("raises a wait left below the smallest one when the field is left", async () => {
  const field = await show();
  type(field, "3");
  fireEvent.blur(field);
  expect(field.value).toBe("5");
  expect(stored.restartHealthTimeoutSec).toBe(5);
});

it("can be cleared while typing and goes back to the saved wait when left empty", async () => {
  const field = await show();
  type(field, "");
  expect(field.value).toBe("");
  fireEvent.blur(field);
  expect(field.value).toBe("120");
});
