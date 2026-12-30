// @vitest-environment jsdom
// Settings > Schedule: the full backup as a plan sentence, the sections that
// run on a plan of their own as exceptions, and the entries each section takes
// along. The api module is mocked, so every write is a captured PUT or PATCH.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { BackupItem, Settings } from "../lib/api";

function baseSettings(over: Partial<Settings> = {}): Settings {
  return {
    containersEnabled: false,
    vmsEnabled: false,
    flashEnabled: false,
    filesEnabled: true,
    zfsEnabled: true,
    configEnabled: true,
    receiverEnabled: false,
    fleetEnabled: false,
    containersSchedule: "off",
    vmsSchedule: "off",
    flashSchedule: "off",
    filesSchedule: "off",
    zfsSchedule: "off",
    configSchedule: "weekly Sun 04:00",
    containersOffsiteSchedule: "",
    vmsOffsiteSchedule: "",
    flashOffsiteSchedule: "",
    configOffsiteSchedule: "",
    filesOffsiteSchedule: "",
    zfsOffsiteSchedule: "",
    everythingSchedule: "daily 03:00",
    everythingPreHook: "",
    everythingPostHook: "",
    everythingPreHookSet: false,
    everythingPostHookSet: false,
    catchUpMissed: true,
    registryAuths: [],
    ...over,
  } as unknown as Settings;
}

function item(over: Partial<BackupItem>): BackupItem {
  return {
    kind: "zfs",
    key: "z1",
    name: "tank/appdata",
    included: true,
    paused: false,
    effectiveSchedule: { kind: "everything", spec: "daily 03:00" },
    lastBackup: 0,
    lastRunStatus: "",
    sourceBytes: null,
    ...over,
  } as BackupItem;
}

const putBodies: Settings[] = [];
const patches: [string, unknown][] = [];
let settingsOnServer = baseSettings();
let itemsOnServer: BackupItem[] | Error = [];
let settingsReads = 0;
let settingsFailFor = 0;
let putAnswer: Record<string, unknown> = { ok: true };

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: () =>
      ++settingsReads <= settingsFailFor
        ? Promise.reject(new Error("offline"))
        : Promise.resolve({ ok: true, settings: settingsOnServer, hostMountRoot: "/host/user", platform: "unraid" }),
    putSettings: (s: Settings) => {
      putBodies.push(s);
      return Promise.resolve(putAnswer);
    },
    getAuth: () => Promise.resolve({ enabled: false, authed: false }),
    listContainers: () => Promise.resolve({ ok: true, containers: [] }),
    listVMs: () => Promise.resolve({ ok: true, vms: [] }),
    listItems: () =>
      itemsOnServer instanceof Error
        ? Promise.reject(itemsOnServer)
        : Promise.resolve({ ok: true, items: itemsOnServer, unlisted: [] }),
    setEntryIncluded: (kind: string, key: string, included: boolean) => {
      patches.push([`${kind}/${key}`, included]);
      return Promise.resolve({ ok: true });
    },
    getStatus: () => Promise.resolve({ ok: true }),
    getIdle: () => Promise.resolve({ ok: true, settings: { cpuPct: 5, netKiB: 250, quietMin: 5 } }),
  };
});

const { SettingsPage } = await import("./Settings");

function stubBrowser() {
  window.matchMedia = ((query: string) => ({
    matches: true,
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

async function renderPage(page = "schedules") {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[`/settings/${page}`]}>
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

function card(titleKey: keyof typeof en): HTMLElement {
  const heading = screen.getByRole("heading", { name: new RegExp(`^${en[titleKey]}`) });
  return heading!.closest<HTMLElement>(".glim-notch-card")!;
}

const SAVED = { timeout: 3000 };

beforeEach(() => {
  stubBrowser();
  putBodies.length = 0;
  patches.length = 0;
  putAnswer = { ok: true };
  settingsOnServer = baseSettings();
  itemsOnServer = [];
  settingsReads = 0;
  settingsFailFor = 0;
});

afterEach(() => {
  cleanup();
});

describe("the full backup", () => {
  it("reads as one plan sentence and names only the sections without a plan of their own", async () => {
    await renderPage();
    const full = card("settings.everythingTitle");
    expect(within(full).getByRole("button", { name: /full backup.*daily at 3:00/i })).toBeTruthy();
    expect(within(full).getByText(/^Includes: Folders and ZFS$/)).toBeTruthy();
  });

  it("says when every section runs on a plan of its own", async () => {
    settingsOnServer = baseSettings({ filesSchedule: "daily 01:00", zfsSchedule: "daily 01:30" });
    await renderPage();
    expect(within(card("settings.everythingTitle")).getByText(en["schedules.fullAllOwn"])).toBeTruthy();
  });

  it("says that only own plans run while it is off", async () => {
    settingsOnServer = baseSettings({ everythingSchedule: "off" });
    await renderPage();
    expect(within(card("settings.everythingTitle")).getByText(en["schedules.fullOff"])).toBeTruthy();
  });

  it("opens the plan editor from its sentence and saves a new mode", async () => {
    await renderPage();
    fireEvent.click(within(card("settings.everythingTitle")).getByRole("button", { name: /daily at 3:00/i }));
    const editor = await screen.findByRole("dialog", { name: en["settings.everythingTitle"] });
    fireEvent.click(within(editor).getByRole("tab", { name: en["cadence.off"] }));
    await waitFor(() => expect(putBodies.at(-1)?.everythingSchedule).toBe("off"), SAVED);
  });
});

describe("plans per section", () => {
  it("lists only the sections with a plan of their own", async () => {
    await renderPage();
    const plans = card("schedules.plans");
    expect(within(plans).getByRole("button", { name: /self-backup.*weekly/i })).toBeTruthy();
    expect(within(plans).queryByRole("button", { name: /^ZFS:/ })).toBeNull();
    expect(within(plans).getByLabelText((tip) => tip.includes(en["schedules.plansRuleOthers"]))).toBeTruthy();
  });

  it("does not send the other sections to a full backup that is off", async () => {
    settingsOnServer = baseSettings({ everythingSchedule: "off" });
    await renderPage();
    const plans = card("schedules.plans");
    expect(within(plans).getByLabelText((tip) => tip.includes(en["schedules.plansRuleFullOff"]))).toBeTruthy();
    expect(within(plans).queryByLabelText((tip) => tip.includes(en["schedules.plansRuleOthers"]))).toBeNull();
    expect(within(plans).queryByLabelText((tip) => tip.includes(en["schedules.plansRuleAll"]))).toBeNull();
  });

  it("has no warning about a double backup, since a section with its own plan leaves the full backup", async () => {
    await renderPage();
    expect(within(card("schedules.plans")).queryByText(/backed up twice/)).toBeNull();
  });

  it("gives a section back to the full backup when its exception is removed", async () => {
    await renderPage();
    fireEvent.click(screen.getByRole("button", { name: `${en["exceptions.remove"]}: ${en["nav.config"]}` }));
    await waitFor(() => expect(putBodies.at(-1)?.configSchedule).toBe("off"), SAVED);
  });

  it("adds a section as an exception with a weekly plan", async () => {
    settingsOnServer = baseSettings({ configSchedule: "off" });
    await renderPage();
    const plans = card("schedules.plans");
    expect(plans.querySelector(".glim-empty")?.textContent).toBe(en["hostSnap.plans.none"]);
    expect(within(plans).getByLabelText((tip) => tip.includes(en["schedules.plansRuleAll"]))).toBeTruthy();
    fireEvent.click(within(plans).getAllByRole("button", { name: en["exceptions.add"] })[0]);
    fireEvent.click(await screen.findByRole("menuitem", { name: en["nav.zfs"] }));
    await waitFor(() => expect(putBodies.at(-1)?.zfsSchedule).toBe("weekly Sun 04:00"), SAVED);
  });

  it("gives an off-site copy a plan of its own and takes it back", async () => {
    settingsOnServer = baseSettings({ zfsOffsiteSchedule: "daily 05:00" });
    await renderPage();
    const copies = card("schedules.offsite");
    expect(within(copies).getByLabelText(en["schedules.offsiteRuleOthers"])).toBeTruthy();
    fireEvent.click(within(copies).getByRole("button", { name: `${en["exceptions.remove"]}: ${en["nav.zfs"]}` }));
    await waitFor(() => expect(putBodies.at(-1)?.zfsOffsiteSchedule).toBe(""), SAVED);
  });
});

describe("scheduled entries", () => {
  it("counts the entries of each section on the schedule", async () => {
    itemsOnServer = [item({}), item({ key: "z2", name: "tank/media", included: false })];
    await renderPage();
    await waitFor(() => expect(within(card("schedules.entries")).getByText("1 of 2 scheduled")).toBeTruthy());
    expect(within(card("schedules.entries")).getByText("0 of 0 scheduled")).toBeTruthy();
  });

  it("still draws the plans when the entries cannot be loaded", async () => {
    itemsOnServer = new Error("offline");
    await renderPage();
    expect(card("schedules.plans")).toBeTruthy();
    expect(within(card("schedules.entries")).getAllByText("0 of 0 scheduled")).toHaveLength(2);
  });

  it("switches an entry in and out of the schedule from its section's window", async () => {
    itemsOnServer = [item({ included: false, effectiveSchedule: { kind: "none", spec: "", reason: "excluded" } })];
    await renderPage();
    const row = document.querySelector<HTMLElement>("[data-kind=\"zfs\"]")!;
    fireEvent.click(within(row).getByRole("button", { name: en["schedules.entriesButton"] }));
    const window = await screen.findByRole("dialog");
    expect(within(window).getByText("tank/appdata")).toBeTruthy();
    fireEvent.click(within(window).getByRole("switch", { name: `${en["entry.settings.inSchedule"]}: tank/appdata` }));
    await waitFor(() => expect(patches).toEqual([["zfs/z1", true]]));
  });

  // The sub-card for the order has this name too.
  const containersCard = () => document.querySelector<HTMLElement>(`[data-search-card="${en["nav.containers"]}"]`)!;

  it("holds the snapshot switch and the update switches on one card, and the quiet time on its own", async () => {
    settingsOnServer = baseSettings({ containersEnabled: true });
    await renderPage();
    const rows = [...containersCard().querySelectorAll("[data-search-row]")].map((r) => r.getAttribute("data-search-row"));
    expect(rows).toEqual([
      en["settings.containerSnapshots"],
      en["settings.stacksTogether"],
      en["settings.includeNewContainers"],
      en["settings.updateEveryContainer"],
      en["settings.pruneImageAfterUpdate"],
      en["settings.reconcileUnraidStatus"],
    ]);
    expect(containersCard().querySelector('[data-new="stacks-together"]')?.getAttribute("data-search-row")).toBe(en["settings.stacksTogether"]);
    expect(containersCard().querySelector('[data-new="new-containers"]')?.getAttribute("data-search-row")).toBe(en["settings.includeNewContainers"]);
    expect(containersCard().querySelector('[data-new="schedule-snapshot"]')?.getAttribute("data-search-row")).toBe(en["settings.containerSnapshots"]);
    expect(card("idle.title").contains(containersCard())).toBe(false);
  });

  it("heads a group inside a card only with a sub-card", async () => {
    settingsOnServer = baseSettings({ containersEnabled: true, vmsEnabled: true, restartHealthWait: true });
    await renderPage();
    const headings = [...document.querySelectorAll("h3")];
    expect(headings.map((h) => h.textContent)).toEqual([en["nav.containers"], en["nav.vms"]]);
    expect(headings.every((h) => h.matches(".glim-subcard > .glim-subcard-head > .glim-subcard-title > h3"))).toBe(true);
    expect(document.querySelectorAll("h4")).toHaveLength(0);
  });

  it("has no containers card while containers are switched off", async () => {
    await renderPage();
    expect(containersCard()).toBeNull();
  });

  it("updates every container after its backup once switched on", async () => {
    settingsOnServer = baseSettings({ containersEnabled: true, updateContainersAfterBackup: false });
    await renderPage();
    const updates = containersCard();
    const toggle = within(updates).getByRole("switch", { name: en["settings.updateEveryContainer"] });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(toggle);
    await waitFor(() => expect(putBodies.at(-1)?.updateContainersAfterBackup).toBe(true));
  });

  it.each([
    ["settings.stacksTogether", "stacksTogether"],
    ["settings.includeNewContainers", "includeNewContainers"],
  ] as const)("saves %s once switched on", async (label, field) => {
    settingsOnServer = baseSettings({ containersEnabled: true, [field]: false });
    await renderPage();
    const toggle = within(containersCard()).getByRole("switch", { name: en[label] });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(toggle);
    await waitFor(() => expect(putBodies.at(-1)?.[field]).toBe(true));
  });

  it("stops containers on ZFS only for a snapshot until switched off", async () => {
    settingsOnServer = baseSettings({ containersEnabled: true, containerSnapshots: true });
    await renderPage();
    const snapshots = containersCard();
    const toggle = within(snapshots).getByRole("switch", { name: en["settings.containerSnapshots"] });
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(toggle);
    await waitFor(() => expect(putBodies.at(-1)?.containerSnapshots).toBe(false));
  });
});

describe("commands before and after", () => {
  it("removes a stored command once and keeps a command typed afterwards", async () => {
    settingsOnServer = baseSettings({ everythingPreHookSet: true });
    await renderPage();
    const hooks = card("settings.everythingTitle");
    fireEvent.click(within(hooks).getByRole("button", { name: en["offsite.targets.remove"] }));
    await waitFor(() => expect(putBodies.some((b) => b.everythingPreHookClear)).toBe(true), SAVED);
    expect(within(hooks).queryByRole("button", { name: en["offsite.targets.remove"] })).toBeNull();

    putBodies.length = 0;
    fireEvent.change(within(hooks).getByRole("textbox", { name: en["schedules.hookPre"] }), {
      target: { value: "/boot/new.sh" },
    });
    await waitFor(() => expect(putBodies.at(-1)?.everythingPreHook).toBe("/boot/new.sh"), SAVED);
    expect(putBodies.at(-1)?.everythingPreHookClear).toBeFalsy();
  });

  it("removes a command typed on the page when its field is emptied", async () => {
    settingsOnServer = baseSettings({ everythingPreHookSet: false });
    await renderPage();
    const hooks = card("settings.everythingTitle");
    const field = within(hooks).getByRole("textbox", { name: en["schedules.hookPre"] });
    fireEvent.change(field, { target: { value: "/boot/typed.sh" } });
    await waitFor(() => expect(putBodies.at(-1)?.everythingPreHook).toBe("/boot/typed.sh"), SAVED);
    await within(hooks).findByRole("button", { name: en["offsite.targets.remove"] });

    fireEvent.change(field, { target: { value: "" } });
    await waitFor(() => expect(putBodies.at(-1)?.everythingPreHookClear).toBe(true), SAVED);
    await waitFor(() => expect(within(hooks).queryByRole("button", { name: en["offsite.targets.remove"] })).toBeNull());
    expect(field.getAttribute("placeholder")).toBe("/boot/config/scripts/before.sh");
  });

  it("keeps a stored command when a field that was typed in is emptied before it saved", async () => {
    settingsOnServer = baseSettings({ everythingPreHookSet: true });
    await renderPage();
    const hooks = card("settings.everythingTitle");
    const field = within(hooks).getByRole("textbox", { name: en["schedules.hookPre"] });
    fireEvent.change(field, { target: { value: "x" } });
    fireEvent.change(field, { target: { value: "" } });
    await waitFor(() => expect(putBodies.length).toBeGreaterThan(0), SAVED);
    expect(putBodies.at(-1)?.everythingPreHookClear).toBeFalsy();
    expect(within(hooks).getByRole("button", { name: en["offsite.targets.remove"] })).toBeTruthy();
  });
});

describe("what a save answers", () => {
  it("puts a refused value back to what the server holds", async () => {
    putAnswer = { ok: false, error: "refused" };
    await renderPage();
    const field = within(card("settings.everythingTitle")).getByRole("textbox", { name: en["schedules.hookPre"] }) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "/boot/refused.sh" } });
    await waitFor(() => expect(putBodies.at(-1)?.everythingPreHook).toBe("/boot/refused.sh"), SAVED);
    await waitFor(() => expect(field.value).toBe(""));
  });

  it("keeps what was typed after a refused save went out", async () => {
    await renderPage();
    const field = within(card("settings.everythingTitle")).getByRole("textbox", { name: en["schedules.hookPre"] }) as HTMLInputElement;
    putAnswer = { ok: false, error: "refused" };
    fireEvent.change(field, { target: { value: "/boot/first.sh" } });
    await waitFor(() => expect(putBodies.at(-1)?.everythingPreHook).toBe("/boot/first.sh"), SAVED);
    fireEvent.change(field, { target: { value: "/boot/second.sh" } });
    expect(field.value).toBe("/boot/second.sh");
  });

  it("shows the number the server holds a value to", async () => {
    settingsOnServer = baseSettings({ backupCores: 0 });
    putAnswer = { ok: true, applied: { backupCores: 8 } };
    await renderPage("system");
    const cores = screen.getByLabelText(en["unitFields.cores"]) as HTMLInputElement;
    fireEvent.change(cores, { target: { value: "512" } });
    await waitFor(() => expect(putBodies.at(-1)?.backupCores).toBe(512), SAVED);
    await waitFor(() => expect(cores.value).toBe("8"));
  });
});

describe("a failed load", () => {
  it("says so in the reader's language and reads again on Retry", async () => {
    settingsFailFor = 1;
    await renderPage();
    expect(screen.getByText(en["settings.loadFailed"])).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["anomaly.retry"] }));
    });
    expect(screen.queryByText(en["settings.loadFailed"])).toBeNull();
    expect(card("settings.everythingTitle")).toBeTruthy();
  });
});
