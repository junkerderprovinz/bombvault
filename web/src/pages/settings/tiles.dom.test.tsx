// @vitest-environment jsdom
// The tiles that are new or took cards over: Instances, Storage locations,
// Restore and System. Each page is mounted on a store the test holds, so what
// a control sends is read straight off the store's functions.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ComponentType } from "react";
import { componentText } from "@glimstone/core";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { RegistryAuthEntry, Settings } from "../../lib/api";
import { SettingsStoreContext, type SettingsStore } from "./settingsStore";

const api = vi.hoisted(() => ({
  downloadRecoveryKit: vi.fn(),
  listStorageLocations: vi.fn(),
}));

vi.mock("./SnapshotPlansCard", async () => {
  const { Card } = await import("./shared");
  return { SnapshotPlansCard: () => <Card title="Plans">{null}</Card> };
});

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { InstancesPage } = await import("./pages/InstancesPage");
const { RestorePage } = await import("./pages/RestorePage");
const { SnapshotsPage } = await import("./pages/SnapshotsPage");
const { SystemPage } = await import("./pages/SystemPage");
const { PageLinkCard } = await import("./SidebarTile");
const { dismissedNoticeCount, restoreNotices } = await import("../../lib/notice");

const PINS = "bombvault.navPins";

function settings(over: Partial<Settings> = {}): Settings {
  return {
    containersEnabled: true,
    receiverEnabled: false,
    fleetEnabled: false,
    pullEnabled: false,
    restoreFolder: "restore",
    registryAuths: [],
    resticCacheMaxMB: 4096,
    backupCores: 0,
    backupMemoryMB: 0,
    exportEncryptEnabled: false,
    exportAgeRecipients: "",
    ...over,
  } as unknown as Settings;
}

const save = vi.fn();
const toggleDomainEnabled = vi.fn();
const autoSaveField = vi.fn();

function store(s: Settings): SettingsStore {
  return {
    settings: s,
    setSettings: vi.fn(),
    hostMountRoot: "/host/user",
    save,
    debouncedSave: (_key: string, run: () => void) => run(),
    cancelDebounce: vi.fn(),
    fieldPulse: {},
    toggleDomainEnabled,
    domainToggleBusy: {},
    domainToggleShake: {},
    autoSaveField,
    mergedFieldBusy: {},
    mergedFieldShake: {},
    applyImportedSettings: vi.fn(),
  } as unknown as SettingsStore;
}

function Where() {
  const { pathname } = useLocation();
  return <output data-testid="where">{pathname}</output>;
}

async function renderTile(Page: ComponentType, s: Settings = settings()) {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={["/settings"]}>
            <Routes>
              <Route
                path="*"
                element={
                  <SettingsStoreContext.Provider value={store(s)}>
                    <Page />
                    <Where />
                  </SettingsStoreContext.Provider>
                }
              />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>
    );
  });
}

function card(title: string): HTMLElement {
  const el = document.querySelector<HTMLElement>(`[data-search-card="${title}"]`);
  if (!el) throw new Error(`no card ${title}`);
  return el;
}

/** The titles of the page's cards from top to bottom, null for one without. */
function cardTitles(): (string | null)[] {
  return [...document.querySelectorAll(".glim-notch-card")].map((el) => el.getAttribute("data-search-card"));
}

function entry(over: Partial<RegistryAuthEntry>): RegistryAuthEntry {
  return { host: "", username: "", token: "", tokenSet: true, kind: "", ...over };
}

beforeEach(() => {
  localStorage.setItem("bv-lang", "en");
  // A window opens as a box at desktop widths and as a sheet on a phone.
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
  save.mockResolvedValue(true);
  api.listStorageLocations.mockResolvedValue({ ok: true, locations: [] });
});

afterEach(() => {
  cleanup();
  restoreNotices();
  localStorage.clear();
  for (const fn of [save, toggleDomainEnabled, autoSaveField, ...Object.values(api)]) fn.mockReset();
});

describe("the Instances tile", () => {
  it("leaves the page out of the sidebar until a module or the switch brings it in", async () => {
    await renderTile(InstancesPage);
    const pin = screen.getByRole("switch", { name: en["tile.sidebar.show"] });
    expect(pin.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(pin);
    expect(JSON.parse(localStorage.getItem(PINS) ?? "{}")).toEqual({ instances: true });
    expect(screen.getByRole("switch", { name: en["tile.sidebar.show"] }).getAttribute("aria-checked")).toBe("true");
  });

  it("shows the page in the sidebar once a module is on, and lets it be taken out again", async () => {
    await renderTile(InstancesPage, settings({ receiverEnabled: true }));
    const pin = screen.getByRole("switch", { name: en["tile.sidebar.show"] });
    expect(pin.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(pin);
    expect(JSON.parse(localStorage.getItem(PINS) ?? "{}")).toEqual({ instances: false });
  });

  it("holds the way to the page, the modules and the sidebar switch on one card", async () => {
    await renderTile(InstancesPage);
    expect(cardTitles()).toEqual([en["tile.instances.modules"]]);
    const only = within(card(en["tile.instances.modules"]));
    expect(only.getByRole("button", { name: en["instances.open"] })).toBeTruthy();
    expect(only.getAllByRole("switch").at(-1)?.getAttribute("aria-label")).toBe(en["tile.sidebar.show"]);
  });

  it("holds the three module switches under the names their tabs carry", async () => {
    await renderTile(InstancesPage);
    const modules = within(card(en["tile.instances.modules"]));
    for (const key of ["instances.title", "receiver.title", "pull.title"] as const) {
      expect(modules.getByRole("switch", { name: en[key] }), key).toBeTruthy();
    }
    fireEvent.click(modules.getByRole("switch", { name: en["receiver.title"] }));
    expect(toggleDomainEnabled).toHaveBeenCalledWith("receiverEnabled", true);
  });

  it("says which modules are on in the row that opens the page", async () => {
    await renderTile(InstancesPage, settings({ fleetEnabled: true, pullEnabled: true }));
    expect(screen.getByText(`${en["instances.title"]}, ${en["pull.title"]}`)).toBeTruthy();
    cleanup();
    await renderTile(InstancesPage);
    expect(screen.getByText(en["tile.instances.none"])).toBeTruthy();
  });

  it("opens the Instances page and leaves Pairing to its own tile", async () => {
    await renderTile(InstancesPage);
    expect(screen.queryByRole("link", { name: en["pairing.title"] })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: en["instances.open"] }));
    expect(screen.getByTestId("where").textContent).toBe("/instances");
  });
});

describe("the sidebar switch of Storage locations", () => {
  function Tile() {
    return <PageLinkCard to="/storage" label={en["storage.title"]} sub="" glyph={null} pin="storage" hueIndex={0} />;
  }

  it("starts on, takes the page out of the sidebar and still leads to it", async () => {
    await renderTile(Tile);
    const pin = screen.getByRole("switch", { name: en["tile.sidebar.show"] });
    expect(pin.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(pin);
    expect(JSON.parse(localStorage.getItem(PINS) ?? "{}")).toEqual({ storage: false });
    fireEvent.click(screen.getByRole("button", { name: en["instances.open"] }));
    expect(screen.getByTestId("where").textContent).toBe("/storage");
  });
});

describe("the Snapshots tile", () => {
  it("ends with one card that leads to the page and pins it to the sidebar", async () => {
    await renderTile(SnapshotsPage);
    expect(cardTitles()).toEqual(["Plans", null]);
    const link = within(card(en["hostSnap.title"]));
    fireEvent.click(link.getByRole("switch", { name: en["tile.sidebar.show"] }));
    expect(JSON.parse(localStorage.getItem(PINS) ?? "{}")).toEqual({ snapshots: true });
    fireEvent.click(link.getByRole("button", { name: en["instances.open"] }));
    expect(screen.getByTestId("where").textContent).toBe("/snapshots");
  });
});

describe("the Restore tile", () => {
  const registries = () => within(card(en["settings.registriesTitle"]));
  const openPicker = () => fireEvent.click(registries().getByRole("button", { name: en["settings.registryAdd"] }));
  const dialog = () => within(screen.getByRole("dialog"));

  it("ends with a card that leads to the Restore page and to Verify for the trial restore", async () => {
    await renderTile(RestorePage);
    expect(cardTitles()).toEqual([en["tile.restore.folders"], en["settings.registriesTitle"], en["tile.restore.emergency"]]);
    const last = within(card(en["tile.restore.emergency"]));
    expect(last.getByRole("link", { name: en["activityLog.typeVerify"] }).getAttribute("href")).toBe("/settings/integrity");
    fireEvent.click(last.getByRole("button", { name: en["instances.open"] }));
    expect(screen.getByTestId("where").textContent).toBe("/restore");
  });

  describe("the restore folders", () => {
    const folders = () => within(card(en["tile.restore.folders"]));
    const two = (over: Partial<Settings> = {}) =>
      settings({ vmsEnabled: true, restoreFolders: { containers: "restore/containers", vms: "restore/vms" }, ...over });
    const lastSave = () => save.mock.calls.at(-1)?.[0];

    it("holds the default folder and says where every section lands", async () => {
      await renderTile(RestorePage);
      expect(folders().getByText(en["settings.restoreFolder"])).toBeTruthy();
      expect(folders().getByDisplayValue("restore")).toBeTruthy();
      expect(card(en["tile.restore.folders"]).textContent).toContain("All sections end up in /host/user/restore.");
    });

    it("names the subfolder in that sentence once every section gets one", async () => {
      await renderTile(RestorePage, settings({ restoreFolderPerSection: true }));
      expect(card(en["tile.restore.folders"]).textContent).toContain("All sections end up in /host/user/restore/‹section›.");
    });

    it("saves the switch for a subfolder per section", async () => {
      await renderTile(RestorePage);
      fireEvent.click(folders().getByRole("switch", { name: en["tile.restore.perSection"] }));
      expect(lastSave()).toEqual({ restoreFolderPerSection: true });
    });

    it("gives a section a folder of its own, starting from where it lands today", async () => {
      await renderTile(RestorePage, two());
      fireEvent.click(folders().getByRole("button", { name: en["tile.restore.exception"] }));
      expect(screen.getAllByRole("menuitem").map((item) => item.textContent)).toEqual([en["nav.containers"], en["nav.vms"]]);

      fireEvent.click(screen.getByRole("menuitem", { name: en["nav.vms"] }));
      expect(lastSave()).toEqual({ restoreFolderOverrides: { vms: "restore/vms" } });
    });

    it("opens an empty field for a section with nowhere to start from, and saves once a folder is typed", async () => {
      await renderTile(RestorePage, settings({ restoreFolder: "" }));
      fireEvent.click(folders().getByRole("button", { name: en["tile.restore.exception"] }));
      fireEvent.click(screen.getByRole("menuitem", { name: en["nav.containers"] }));
      expect(save).not.toHaveBeenCalled();

      const field = folders().getAllByRole("textbox")[1];
      fireEvent.change(field, { target: { value: "restore/apps" } });
      expect(lastSave()).toEqual({ restoreFolderOverrides: { containers: "restore/apps" } });
    });

    it("lists a section that has its own folder and speaks of the others", async () => {
      await renderTile(RestorePage, two({ restoreFolderOverrides: { vms: "restore/machines" } }));
      expect(folders().getByDisplayValue("restore/machines")).toBeTruthy();
      expect(card(en["tile.restore.folders"]).textContent).toContain("All other sections end up in /host/user/restore.");

      fireEvent.click(folders().getByRole("button", { name: en["tile.restore.exception"] }));
      expect(screen.getAllByRole("menuitem").map((item) => item.textContent)).toEqual([en["nav.containers"]]);
    });

    it("puts a section back on the shared folder", async () => {
      await renderTile(RestorePage, two({ restoreFolderOverrides: { vms: "restore/machines", containers: "restore/apps" } }));
      expect(folders().queryByRole("button", { name: en["tile.restore.exception"] })).toBeNull();

      fireEvent.click(folders().getAllByRole("button", { name: en["tile.restore.removeException"] })[1]);
      expect(lastSave()).toEqual({ restoreFolderOverrides: { containers: "restore/apps" } });
    });
  });

  it("downloads the recovery kit and shows why the server refused it", async () => {
    api.downloadRecoveryKit.mockResolvedValue("set a login password first");
    await renderTile(RestorePage);
    await act(async () => {
      fireEvent.click(within(card(en["tile.restore.emergency"])).getByRole("button", { name: en["recovery.download"] }));
    });
    expect(api.downloadRecoveryKit).toHaveBeenCalledTimes(1);
    expect(screen.getByText("set a login password first")).toBeTruthy();
  });

  it("has no registries card while containers are off", async () => {
    await renderTile(RestorePage, settings({ containersEnabled: false }));
    expect(document.querySelector(`[data-search-card="${en["settings.registriesTitle"]}"]`)).toBeNull();
  });

  it("says so when no registry is stored", async () => {
    await renderTile(RestorePage);
    expect(registries().getByText(en["settings.registriesEmpty"])).toBeTruthy();
  });

  it("offers the registries as tiles in three groups, without a search", async () => {
    await renderTile(RestorePage);
    openPicker();
    for (const key of ["tile.registry.public", "tile.registry.selfHosted", "tile.registry.cloud"] as const) {
      expect(dialog().getByRole("heading", { name: en[key] }), key).toBeTruthy();
    }
    expect(dialog().getByRole("button", { name: "Docker Hub docker.io" })).toBeTruthy();
    expect(dialog().getByRole("button", { name: `${en["tile.registry.other"]} ${en["tile.registry.ownAddress"]}` })).toBeTruthy();

    expect(dialog().queryByRole("searchbox")).toBeNull();
  });

  it("goes from a tile to its form and back", async () => {
    await renderTile(RestorePage);
    openPicker();
    fireEvent.click(dialog().getByRole("button", { name: /Gitea/ }));
    expect(screen.getByRole("dialog").getAttribute("aria-label")).toBe("Add Gitea");
    expect(dialog().getByLabelText(en["settings.registryHost"]).getAttribute("placeholder")).toBe("git.example.org");
    fireEvent.click(dialog().getByRole("button", { name: en["common.back"] }));
    expect(dialog().getByRole("heading", { name: en["tile.registry.selfHosted"] })).toBeTruthy();
  });

  it("fills in the host of a public registry", async () => {
    await renderTile(RestorePage);
    openPicker();
    fireEvent.click(dialog().getByRole("button", { name: /Quay/ }));
    expect((dialog().getByLabelText(en["settings.registryHost"]) as HTMLInputElement).value).toBe("quay.io");
  });

  it("asks for a host before it saves", async () => {
    await renderTile(RestorePage);
    openPicker();
    fireEvent.click(dialog().getByRole("button", { name: /Gitea/ }));
    await act(async () => {
      fireEvent.click(dialog().getByRole("button", { name: en["settings.save"] }));
    });
    expect(save).not.toHaveBeenCalled();
    expect(dialog().getByText(en["tile.registry.hostFirst"])).toBeTruthy();
  });

  it("stores the picked kind with the entry and closes the window", async () => {
    await renderTile(RestorePage);
    openPicker();
    fireEvent.click(dialog().getByRole("button", { name: /Gitea/ }));
    fireEvent.change(dialog().getByLabelText(en["settings.registryHost"]), { target: { value: " git.home.lan " } });
    fireEvent.change(dialog().getByLabelText(en["settings.registryUser"]), { target: { value: "jdp" } });
    fireEvent.change(dialog().getByLabelText(en["settings.registryToken"]), { target: { value: "s3cret" } });
    await act(async () => {
      fireEvent.click(dialog().getByRole("button", { name: en["settings.save"] }));
    });
    expect(save.mock.calls[0][0]).toEqual({
      registryAuths: [{ host: "git.home.lan", username: "jdp", token: "s3cret", tokenSet: false, kind: "gitea" }],
    });
    // What stays on screen holds no token, only that one is stored.
    expect(save.mock.calls[0][3]()).toEqual({
      registryAuths: [{ host: "git.home.lan", username: "jdp", token: "", tokenSet: true, kind: "gitea" }],
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps the window open when the server refuses the entry", async () => {
    save.mockResolvedValue(false);
    await renderTile(RestorePage);
    openPicker();
    fireEvent.click(dialog().getByRole("button", { name: /Quay/ }));
    await act(async () => {
      fireEvent.click(dialog().getByRole("button", { name: en["settings.save"] }));
    });
    expect(save).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("dialog")).not.toBeNull();
  });

  it("names a self-hosted registry by its kind, a public one by its host and an unknown one by its address", async () => {
    await renderTile(
      RestorePage,
      settings({
        registryAuths: [
          entry({ host: "git.home.lan", username: "jdp", kind: "gitea" }),
          entry({ host: "ghcr.io" }),
          entry({ host: "registry.home.lan" }),
        ],
      })
    );
    const rows = registries().getAllByRole("listitem");
    expect(rows.map((row) => row.querySelector(".glim-connection-name")?.textContent)).toEqual([
      "Gitea",
      "GitHub",
      "registry.home.lan",
    ]);
    expect(rows[0].textContent).toContain("git.home.lan");
    expect(rows[0].textContent).toContain("User jdp");
    expect(rows[0].textContent).toContain(en["tile.registry.tokenSaved"]);
    expect(rows[0].querySelector(".glim-brand-svg")).not.toBeNull();
    expect(rows[2].querySelector(".glim-brand-svg")).toBeNull();
  });

  it("edits an entry without asking for its token again, and keeps its kind", async () => {
    const stored = [entry({ host: "git.home.lan", username: "jdp", kind: "gitea" }), entry({ host: "ghcr.io" })];
    await renderTile(RestorePage, settings({ registryAuths: stored }));
    fireEvent.click(registries().getAllByRole("button", { name: en["common.edit"] })[0]);
    expect(screen.getByRole("dialog", { name: "Edit Gitea" })).toBeTruthy();
    expect(dialog().queryByRole("button", { name: en["common.back"] })).toBeNull();
    expect(dialog().getByText(en["tile.registry.keepToken"])).toBeTruthy();
    fireEvent.change(dialog().getByLabelText(en["settings.registryUser"]), { target: { value: "other" } });
    await act(async () => {
      fireEvent.click(dialog().getByRole("button", { name: en["settings.save"] }));
    });
    expect(save.mock.calls[0][0]).toEqual({
      registryAuths: [entry({ host: "git.home.lan", username: "other", kind: "gitea" }), stored[1]],
    });
  });

  it("removes an entry at once", async () => {
    const stored = [entry({ host: "git.home.lan", kind: "gitea" }), entry({ host: "ghcr.io" })];
    await renderTile(RestorePage, settings({ registryAuths: stored }));
    await act(async () => {
      fireEvent.click(registries().getAllByRole("button", { name: en["settings.registryRemove"] })[0]);
    });
    expect(save.mock.calls[0][0]).toEqual({ registryAuths: [stored[1]] });
  });
});

describe("the System tile", () => {
  it("has a card for the settings file with the export encryption on it, and one for performance", async () => {
    await renderTile(SystemPage);
    expect(cardTitles()).toEqual([en["settingsIO.title"], en["tile.system.performance"]]);
  });

  it("holds the cache limit and the cores as Performance, and saves a number typed into them", async () => {
    await renderTile(SystemPage);
    const performance = within(card(en["tile.system.performance"]));
    const cache = performance.getByLabelText(en["unitFields.cacheLimit"]) as HTMLInputElement;
    expect(cache.value).toBe("4096");
    fireEvent.change(cache, { target: { value: "2048" } });
    expect(save.mock.calls[0][0]).toEqual({ resticCacheMaxMB: 2048 });
    fireEvent.change(performance.getByLabelText(en["unitFields.cores"]), { target: { value: "-3" } });
    expect(save.mock.calls[1][0]).toEqual({ backupCores: 0 });
    fireEvent.change(performance.getByLabelText(en["unitFields.memory"]), { target: { value: "1536" } });
    expect(save.mock.calls[2][0]).toEqual({ backupMemoryMB: 1536 });
    fireEvent.change(performance.getByLabelText(en["unitFields.memory"]), { target: { value: "-8" } });
    expect(save.mock.calls[3][0]).toEqual({ backupMemoryMB: 0 });
  });

  it("protects an export with a key from the export card", async () => {
    await renderTile(SystemPage);
    const data = within(card(en["settingsIO.title"]));
    fireEvent.click(data.getByRole("switch", { name: en["export.encrypt.enable"] }));
    expect(autoSaveField.mock.calls[0].slice(0, 2)).toEqual(["exportEncryptEnabled", true]);
    expect(data.queryByText(en["export.encrypt.recipients"])).toBeNull();
  });

  it("asks for the recipients while the protection is on", async () => {
    await renderTile(SystemPage, settings({ exportEncryptEnabled: true }));
    const data = within(card(en["settingsIO.title"]));
    expect(data.getByText(en["export.encrypt.recipients"])).toBeTruthy();
    expect(data.getByText(en["export.encrypt.recipientsRequired"])).toBeTruthy();
    expect(data.queryByText(en["export.encrypt.recipientsHint"])).toBeNull();
    expect(data.getByLabelText(en["export.encrypt.recipientsHint"])).toBeTruthy();
  });

  describe("the post-quantum hint", () => {
    const classic = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p";
    const postQuantum = "age1pq1cdqmqd7s0wq9jj6h4q4k2xhq8gq2x0f5rkdj4f9sqa3hl8w0syqz5ttp";

    async function renderRecipients(recipients: string) {
      await renderTile(SystemPage, settings({ exportEncryptEnabled: true, exportAgeRecipients: recipients }));
      return card(en["settingsIO.title"]);
    }
    const notice = (box: HTMLElement) => box.querySelector<HTMLElement>('[data-glim="Notice"]');

    it("suggests a post-quantum key while every recipient is a classic one", async () => {
      const box = await renderRecipients(`# laptop\n${classic}\n${classic.replace("ql3", "qx9")}`);
      expect(notice(box)!.textContent).toContain("age-keygen -pq -o key.txt");
    });

    it("stays away once a post-quantum key is in the list", async () => {
      const box = await renderRecipients(`${classic}\n${postQuantum}`);
      expect(notice(box)).toBeNull();
    });

    it("stays away while the list is empty", async () => {
      const box = await renderRecipients("  \n# nothing yet\n");
      expect(notice(box)).toBeNull();
    });

    it("closes with its cross and stays closed in this browser", async () => {
      let box = await renderRecipients(classic);
      fireEvent.click(within(notice(box)!).getByRole("button", { name: componentText("en").notice.dismiss }));
      expect(notice(box)).toBeNull();

      cleanup();
      box = await renderRecipients(classic);
      expect(notice(box)).toBeNull();
      expect(dismissedNoticeCount()).toBe(1);
    });
  });

  it("leaves the bug report to the Info page", async () => {
    await renderTile(SystemPage);
    expect(screen.queryByText(en["tile.info.bugReport"])).toBeNull();
  });
});
