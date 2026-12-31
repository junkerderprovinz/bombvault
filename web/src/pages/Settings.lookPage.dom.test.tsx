// @vitest-environment jsdom
// What the person owns (language, theme, shape, motion, labels, colours)
// stands on a Look page of its own, second among the tiles after General.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { Settings } from "../lib/api";
import { LABEL_MODES } from "../lib/controls";
import { collect } from "../lib/displayPrefs";
import { humanRate } from "../lib/numberFormat";
import { storedScene } from "../lib/signInScene";
import { componentText } from "@glimstone/core";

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
    zfsSchedule: "off",
    containersOffsiteSchedule: "",
    vmsOffsiteSchedule: "",
    flashOffsiteSchedule: "",
    configOffsiteSchedule: "",
    filesOffsiteSchedule: "",
    zfsOffsiteSchedule: "",
    everythingSchedule: "daily 03:00",
    everythingPreHook: "",
    everythingPostHook: "",
    catchUpMissed: true,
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


vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: () =>
      Promise.resolve({ ok: true, settings: baseSettings(), hostMountRoot: "/host/user", platform: "unraid" }),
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
    // A window wide enough for the sidebar.
    matches: query.includes("min-width"),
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

async function renderAt(path: string) {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[path]}>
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

/** The card headings of the open page, top to bottom. */
function headings(): string[] {
  return screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent?.trim() ?? "");
}

beforeEach(() => {
  stubBrowser();
  localStorage.setItem("bv-lang", "en");
});

afterEach(() => {
  cleanup();
  localStorage.removeItem("bv-lang");
});

it("puts Look second among the settings tiles, after General", async () => {
  await renderAt("/settings/general");
  const tiles = screen.getByRole("navigation", { name: en["settings.title"] });
  const links = within(tiles).getAllByRole("link");
  expect(links.slice(0, 2).map((link) => link.textContent?.trim())).toEqual([
    en["settings.tab.general"],
    en["settings.tab.look"],
  ]);
});

it("opens the Look page on one Appearance card that holds language, theme, corners and animation", async () => {
  await renderAt("/settings/look");
  await screen.findByRole("heading", { name: new RegExp(`^${en["tile.look.title"]}`) });
  expect(headings().slice(0, 3)).toEqual([en["tile.look.title"], en["settings.labels"], en["settings.colors"]]);
  const card = document.querySelector<HTMLElement>(`[data-search-card="${en["tile.look.title"]}"]`);
  expect(card).not.toBeNull();
  const rows = within(card as HTMLElement);
  expect(rows.getByRole("combobox", { name: en["language.label"] })).toBeTruthy();
  for (const key of ["settings.theme", "settings.shape", "settings.motion"] as const) {
    expect(rows.getByRole("tablist", { name: en[key] }), key).toBeTruthy();
  }
  expect(rows.getByRole("switch", { name: en["settings.quietToasts"] })).toBeTruthy();
});

it("keeps language, theme, shape, motion and colours off the General page", async () => {
  await renderAt("/settings/general");
  await screen.findByRole("heading", { name: new RegExp(`^${en["settings.domains"]}`) });
  const general = headings();
  for (const key of ["tile.look.title", "settings.labels", "settings.colors"] as const) {
    expect(general, key).not.toContain(en[key]);
  }
  expect(screen.queryByRole("combobox", { name: en["language.label"] })).toBeNull();
});

it("sets each label axis in a row of its own, the name at the start and its selector beside it", async () => {
  await renderAt("/settings/look");
  await screen.findByRole("heading", { name: new RegExp(`^${en["settings.labels"]}`) });
  const card = document.querySelector<HTMLElement>(`[data-search-card="${en["settings.labels"]}"]`)!;
  for (const axis of ["buttons", "sidebar", "tabs"] as const) {
    const name = en[`settings.labels.${axis}`];
    const selector = within(card).getByRole("tablist", { name });
    const row = selector.closest(".justify-between")!;
    expect(within(row as HTMLElement).getByText(name), axis).toBeTruthy();
  }
});

// The strips are card-sized, so they follow the Buttons label mode. Text mode
// shows the words alone; the others show the glyph, with or without them.
it.each(LABEL_MODES)("gives each corner and motion choice its glyph and keeps its name in %s mode", async (mode) => {
  localStorage.setItem("bv-labels-buttons", mode);
  try {
    await renderAt("/settings/look");
    for (const [axis, choices] of [
      ["settings.shape", ["round", "soft", "square"]],
      ["settings.motion", ["off", "subtle", "wild"]],
    ] as const) {
      const strip = await screen.findByRole("tablist", { name: en[axis] });
      for (const choice of choices) {
        const name = en[`${axis}.${choice}`];
        const segment = within(strip).getByRole("tab", { name });
        expect(segment.querySelector("svg") !== null, `${name} glyph`).toBe(mode !== "text");
        const words = segment.querySelector("[data-sel-label]");
        expect(words !== null, `${name} words`).toBe(mode !== "glyph");
      }
    }
  } finally {
    localStorage.removeItem("bv-labels-buttons");
  }
});

it("sets the light, the icons and the layout at the root and keeps each choice", async () => {
  try {
    await renderAt("/settings/look");
    const pick = async (axis: "settings.light" | "settings.glyphs" | "settings.layout", choice: string) => {
      const strip = await screen.findByRole("tablist", { name: en[axis] });
      await act(async () => within(strip).getByRole("tab", { name: choice }).click());
    };
    await pick("settings.light", en["settings.light.glow"]);
    await pick("settings.glyphs", en["settings.glyphs.line"]);
    await pick("settings.layout", en["settings.layout.flat"]);
    const root = document.documentElement;
    expect([root.dataset.light, root.dataset.glyphs, root.dataset.layout]).toEqual(["glow", "line", "flat"]);
    expect(["bv-light", "bv-glyphs", "bv-layout"].map((k) => localStorage.getItem(k))).toEqual(["glow", "line", "flat"]);
  } finally {
    for (const k of ["bv-light", "bv-glyphs", "bv-layout"]) localStorage.removeItem(k);
  }
});

it("offers the stone only after five more clicks on a chosen glow", async () => {
  localStorage.setItem("bv-light", "glow");
  try {
    await renderAt("/settings/look");
    const strip = await screen.findByRole("tablist", { name: en["settings.light"] });
    expect(within(strip).queryByRole("tab", { name: en["settings.light.stone"] })).toBeNull();
    for (let i = 0; i < 5; i++) await act(async () => within(strip).getByRole("tab", { name: en["settings.light.glow"] }).click());
    expect(document.documentElement.dataset.light).toBe("stone");
    expect(within(strip).getByRole("tab", { name: en["settings.light.stone"] })).toBeTruthy();
  } finally {
    localStorage.removeItem("bv-light");
  }
});

const TONE = componentText("en").tone;

it("sets the ground tone's strength in the Appearance card, beside the design it tints", async () => {
  await renderAt("/settings/look");
  const card = (el: HTMLElement) => el.closest("[data-search-card]");
  const strength = await screen.findByRole("tablist", { name: TONE.strength });
  expect(card(strength)).toBe(card(screen.getByRole("tablist", { name: en["settings.theme"] })));
});

it("keeps the ground tone's colours in the Colors card, under the accent", async () => {
  await renderAt("/settings/look");
  const card = (el: HTMLElement) => el.closest("[data-search-card]");
  const tone = await screen.findByRole("radiogroup", { name: TONE.label });
  expect(card(tone)?.getAttribute("data-search-card")).toBe(en["settings.colors"]);
});

// A settings card parts its rows by room alone, as GlimStone's card does.
// Lists of things keep their hairlines, so a `ul` is left out.
const LINE = /(^|[\s:])(divide-y|border-t)(\s|$)/;

it.each(["look", "general", "schedules", "system"])("draws no line between the rows of a card on the %s page", async (page) => {
  await renderAt(`/settings/${page}`);
  await screen.findAllByRole("heading", { level: 2 });
  const cards = document.querySelectorAll<HTMLElement>("[data-search-card]");
  expect(cards.length).toBeGreaterThan(0);
  for (const card of cards) {
    for (const el of [card, ...card.querySelectorAll<HTMLElement>("*")]) {
      if (el.closest("ul")) continue;
      expect(LINE.test(el.getAttribute("class") ?? ""), `${card.dataset.searchCard}: ${el.className}`).toBe(false);
    }
  }
});

it("shows speeds in megabits once that is chosen, and keeps the choice", async () => {
  try {
    await renderAt("/settings/look");
    const text = componentText("en").speedUnit;
    const strip = await screen.findByRole("tablist", { name: text.label });
    expect(within(strip).getByRole("tab", { name: "MB/s" }).getAttribute("aria-selected")).toBe("true");
    expect(humanRate(512)).toBe("512 KB/s");
    await act(async () => within(strip).getByRole("tab", { name: "Mbit/s" }).click());
    expect(within(strip).getByRole("tab", { name: "Mbit/s" }).getAttribute("aria-selected")).toBe("true");
    expect(humanRate(512)).toBe("4.2 Mbit/s");
    expect(collect()["bv-speed-unit"]).toBe("bits");
  } finally {
    localStorage.removeItem("bv-speed-unit");
  }
});

it("picks the sign-in screen in one field and keeps it in this browser", async () => {
  // jsdom has no popovers.
  HTMLElement.prototype.showPopover = () => undefined;
  try {
    await renderAt("/settings/look");
    const { label } = componentText("en").signInScene;
    await act(async () => screen.getByRole("button", { name: `${label}: Particles` }).click());
    const picture = within(screen.getByRole("dialog", { hidden: true }));
    await act(async () => picture.getByRole("button", { name: "Paper cut", hidden: true }).click());
    expect(screen.getByRole("button", { name: `${label}: Paper cut` })).toBeTruthy();
    expect(storedScene()).toBe("paper");
  } finally {
    Reflect.deleteProperty(HTMLElement.prototype, "showPopover");
    localStorage.removeItem("bv-sign-in-scene");
  }
});
