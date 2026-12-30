// @vitest-environment jsdom
/**
 * The page of one storage location.
 *
 * A location is read from one of four kinds of object, and each kind is
 * written through its own route. A card has to show only where its object has
 * something to say, and a change has to reach the route that owns it, with
 * what that route wants sent back.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import type { Destination, NamedRepo, OffsiteTarget, Provider, Settings, StorageLocation, StorageLocationSection } from "../lib/api";
import { ApiError } from "../lib/api";
import { I18nProvider, en } from "../lib/i18n";
import { readAskKeepLess } from "../lib/keepAsk";
import { ToastProvider } from "../lib/toast";

// jsdom has no EventSource, and the page follows the progress stream.
class NoopEventSource {
  onmessage: unknown = null;
  onerror: unknown = null;
  close() {}
  addEventListener() {}
  removeEventListener() {}
}
(globalThis as unknown as { EventSource: unknown }).EventSource = NoopEventSource;

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getStorageLocation: vi.fn(),
    listOffsiteTargets: vi.fn(),
    listDestinations: vi.fn(),
    updateDestination: vi.fn(),
    updateOffsiteTarget: vi.fn(),
    updateRepo: vi.fn(),
    listRepos: vi.fn(),
    adoptIntoDestination: vi.fn(),
    getSettings: vi.fn(),
    putSettings: vi.fn(),
    saveFolderCard: vi.fn(),
    getProviders: vi.fn(),
    getCloud: vi.fn(),
    getCloudCredSets: vi.fn(),
    setCloudCredSets: vi.fn(),
    getRcloneSections: vi.fn(),
    testOffsiteTarget: vi.fn(),
    tamperTestOffsiteTarget: vi.fn(),
    startOverAtLocation: vi.fn(),
    confirmPlacementDefault: vi.fn(),
  };
});

const api = await import("../lib/api");
const getStorageLocation = vi.mocked(api.getStorageLocation);
const listOffsiteTargets = vi.mocked(api.listOffsiteTargets);
const listDestinations = vi.mocked(api.listDestinations);
const updateDestination = vi.mocked(api.updateDestination);
const updateOffsiteTarget = vi.mocked(api.updateOffsiteTarget);
const updateRepo = vi.mocked(api.updateRepo);
const listRepos = vi.mocked(api.listRepos);
const adoptIntoDestination = vi.mocked(api.adoptIntoDestination);
const getSettings = vi.mocked(api.getSettings);
const putSettings = vi.mocked(api.putSettings);
const saveFolderCard = vi.mocked(api.saveFolderCard);
const getProviders = vi.mocked(api.getProviders);
const getCloud = vi.mocked(api.getCloud);
const getCloudCredSets = vi.mocked(api.getCloudCredSets);
const getRcloneSections = vi.mocked(api.getRcloneSections);
const testOffsiteTarget = vi.mocked(api.testOffsiteTarget);
const tamperTestOffsiteTarget = vi.mocked(api.tamperTestOffsiteTarget);
const startOverAtLocation = vi.mocked(api.startOverAtLocation);
const confirmPlacementDefault = vi.mocked(api.confirmPlacementDefault);

const { StorageLocationPage } = await import("./StorageLocation");

const GB = 1024 ** 3;
const LONG = { keepLast: 0, keepDaily: 14, keepWeekly: 8, keepMonthly: 12, keepYearly: 3 };
const SHORT = { keepLast: 0, keepDaily: 7, keepWeekly: 4, keepMonthly: 3, keepYearly: 0 };
const BALANCED = { keepLast: 0, keepDaily: 7, keepWeekly: 4, keepMonthly: 6, keepYearly: 2 };

function section(over: Partial<StorageLocationSection> = {}): StorageLocationSection {
  return {
    domain: "containers",
    use: "copy",
    where: "",
    enabled: true,
    immutable: false,
    retention: LONG,
    compression: "auto",
    limitUpload: 0,
    limitDownload: 0,
    own: [],
    ...over,
  };
}

function location(over: Partial<StorageLocation> = {}): StorageLocation {
  return {
    id: "destination:box",
    object: "destination",
    kind: "offsite",
    provider: "storagebox",
    mark: "IconHetzner",
    backend: "rclone",
    name: "Storage Box",
    where: "rclone:storagebox:bombvault",
    enabled: true,
    offPremises: true,
    sections: [
      section({ domain: "containers", targetId: "t-containers", primary: true, own: ["retention", "compression", "limits", "enabled"] }),
      section({ domain: "flash", targetId: "t-flash", retention: BALANCED, own: ["retention"] }),
    ],
    retention: LONG,
    compression: "auto",
    limitUpload: 0,
    limitDownload: 0,
    protection: { immutable: false, testable: false },
    capacity: { usedBytes: 268 * GB, totalBytes: 1024 * GB },
    ...over,
  };
}

function target(over: Partial<OffsiteTarget> = {}): OffsiteTarget {
  return {
    id: "t-flash",
    domain: "flash",
    name: "Storage Box",
    repo: "rclone:storagebox:bombvault/flash",
    credsRef: "",
    storageClass: "",
    immutable: false,
    schedule: "",
    retentionKeepLast: 0,
    retentionKeepDaily: 7,
    retentionKeepWeekly: 4,
    retentionKeepMonthly: 6,
    retentionKeepYearly: 1,
    compression: "auto",
    limitUpload: 0,
    limitDownload: 0,
    growthBudgetGb: 0,
    enabled: true,
    createdAt: 1,
    sortOrder: 1,
    destinationId: "box",
    ...over,
  };
}

const BOX = { id: "box", name: "Storage Box", storageClass: "", immutable: false } as Destination;
const PROVIDERS = [{ id: "storagebox", name: "Hetzner Storage Box", backend: "sftp", group: "server", route: "rclone" }] as Provider[];

const LOCAL = location({
  id: "path:abc",
  object: "path",
  kind: "local",
  provider: "",
  mark: undefined,
  backend: "local",
  name: "bombvault",
  where: "/mnt/user/backups/bombvault",
  offPremises: false,
  sections: [section({ use: "home" }), section({ domain: "vms", use: "home", retention: SHORT, own: ["retention"] })],
  retention: BALANCED,
  compression: undefined,
  limitUpload: undefined,
  limitDownload: undefined,
});

const REST = location({
  id: "target:t-rest",
  object: "target",
  provider: "",
  mark: undefined,
  backend: "rest",
  name: "NAS",
  where: "rest:https://nas:8000/tower",
  sections: [section({ domain: "vms", targetId: "t-rest", immutable: true })],
  protection: { immutable: true, testable: true, lastTamper: { at: Math.floor(Date.now() / 1000) - 3 * 86400, protected: true } },
});

function stage(loc: StorageLocation, targets: OffsiteTarget[] = [target()]) {
  getStorageLocation.mockResolvedValue({ ok: true, location: loc });
  listOffsiteTargets.mockResolvedValue({ ok: true, targets });
}

async function renderPage(id: string) {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={[`/storage/${encodeURIComponent(id)}`]}>
            <Routes>
              <Route path="/storage/:id" element={<StorageLocationPage />} />
              <Route path="/storage" element={<p>the list</p>} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>
    );
  });
  await act(async () => {});
}

/** The card whose heading badge reads `title`. */
function card(title: string): HTMLElement {
  const heading = screen.getAllByRole("heading", { level: 2 }).find((h) => h.textContent === title);
  if (!heading) throw new Error(`no card titled ${title}`);
  return heading!.closest<HTMLElement>(".glim-notch-card")!;
}

function cardTitles(): string[] {
  return screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent ?? "");
}

async function click(el: HTMLElement) {
  await act(async () => {
    fireEvent.click(el);
  });
}

function keepRule(): HTMLElement {
  return screen.getByRole("radiogroup", { name: "How long to keep" });
}

beforeEach(() => {
  localStorage.clear();
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: async () => ({ ok: true }) }));
  listDestinations.mockResolvedValue({ ok: true, destinations: [BOX] });
  updateDestination.mockResolvedValue({ ok: true, warnings: [] });
  updateOffsiteTarget.mockResolvedValue({ ok: true, warnings: [] });
  updateRepo.mockResolvedValue({ ok: true });
  listRepos.mockResolvedValue({ ok: true, repos: [] });
  putSettings.mockResolvedValue({ ok: true });
  saveFolderCard.mockResolvedValue({ ok: true });
  getSettings.mockResolvedValue({
    ok: true,
    settings: { flashOffsiteSchedule: "daily 03:00", containersOffsiteSchedule: "", ownRetention: { vms: SHORT } } as unknown as Settings,
    hostMountRoot: "",
    platform: "",
  });
  getProviders.mockResolvedValue({ ok: true, providers: PROVIDERS });
  getCloud.mockResolvedValue({ ok: true, restUser: "tower" });
  getCloudCredSets.mockResolvedValue({ ok: true, sets: [] });
  getRcloneSections.mockResolvedValue({
    ok: true,
    sections: [
      { name: "storagebox", type: "sftp", options: [{ name: "host", value: "u123.your-storagebox.de" }, { name: "pass", hidden: true }] },
      { name: "nas", type: "smb", options: [] },
    ],
  });
  testOffsiteTarget.mockResolvedValue({ ok: true, reachable: true, initialized: true });
  tamperTestOffsiteTarget.mockResolvedValue({ ok: true, testable: true, protected: true });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

describe("a destination", () => {
  beforeEach(() => stage(location()));

  it("says what it is and shows the cards of a place that takes copies", async () => {
    await renderPage("destination:box");

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Storage Box");
    expect(await screen.findByText("Hetzner Storage Box · Used by Containers and Flash")).toBeTruthy();
    expect(screen.getByText("268 GB of 1 TB")).toBeTruthy();
    expect(cardTitles()).toEqual(["Own folders", "Connection", "rclone.conf", "Delete protection", "Copy", "How long to keep", "Rules per section"]);
  });

  it("puts More before the connection test in the header, so the action ends the row", async () => {
    await renderPage("destination:box");

    const test = screen.getByRole("button", { name: "Test connection" });
    const more = screen.getAllByRole("button", { name: /^More/ }).find((b) => b.closest("[data-new='location-remove']"))!;
    expect(more.compareDocumentPosition(test) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("shows its section of the rclone.conf without the secret, and nothing to type into", async () => {
    await renderPage("destination:box");

    const conf = card("rclone.conf");
    expect(within(conf).getByText("[storagebox]")).toBeTruthy();
    expect(within(conf).getByLabelText("[storagebox]").textContent).toBe(
      ["type = sftp", "host = u123.your-storagebox.de", "pass = hidden"].join("\n")
    );
    expect(within(conf).getByText("storagebox · nas")).toBeTruthy();
    expect(within(conf).queryByRole("textbox")).toBeNull();
    expect(within(conf).queryByRole("button")).toBeNull();
  });

  it("names the remote alone when the config has no such section", async () => {
    getRcloneSections.mockResolvedValue({ ok: true, sections: [{ name: "nas", type: "smb", options: [] }] });
    await renderPage("destination:box");

    const conf = card("rclone.conf");
    expect(within(conf).getByText("[storagebox]")).toBeTruthy();
    expect(within(conf).queryByLabelText("[storagebox]")).toBeNull();
  });

  it("asks the remote for its room once the page is up", async () => {
    await renderPage("destination:box");

    await waitFor(() => expect(getStorageLocation).toHaveBeenCalledWith("destination:box", true));
  });

  it("shows the address without a control to change it", async () => {
    await renderPage("destination:box");

    const connection = card("Connection");
    expect(within(connection).getByText("rclone:storagebox:bombvault")).toBeTruthy();
    expect(within(connection).queryByDisplayValue("rclone:storagebox:bombvault")).toBeNull();
  });

  it("saves a switch through the destination's route with what that route wants back", async () => {
    await renderPage("destination:box");

    await click(within(card("Connection")).getByRole("switch", { name: "Available" }));
    expect(updateDestination).toHaveBeenCalledWith("box", { name: "Storage Box", storageClass: "", immutable: false, enabled: false });
  });

  it("asks before a shorter rule is saved, and saves nothing when the answer is no", async () => {
    await renderPage("destination:box");
    expect(within(keepRule()).getByRole("radio", { name: "Long" }).getAttribute("aria-checked")).toBe("true");

    await click(within(keepRule()).getByRole("radio", { name: "Short" }));
    const dialog = screen.getByRole("dialog");
    expect(dialog.textContent).toContain("Keep less?");
    expect(dialog.textContent).toContain("Storage Box");

    await click(within(dialog).getByRole("button", { name: "Back" }));
    expect(updateDestination).not.toHaveBeenCalled();
    expect(within(keepRule()).getByRole("radio", { name: "Long" }).getAttribute("aria-checked")).toBe("true");
  });

  it("saves the shorter rule on yes and keeps asking", async () => {
    await renderPage("destination:box");

    await click(within(keepRule()).getByRole("radio", { name: "Short" }));
    await click(within(screen.getByRole("dialog")).getByRole("button", { name: "Save anyway" }));
    expect(updateDestination).toHaveBeenCalledWith("box", expect.objectContaining({ retention: SHORT }));
    expect(readAskKeepLess()).toBe(true);
  });

  it("stops asking when the answer says so, and the card's switch shows it", async () => {
    await renderPage("destination:box");

    await click(within(keepRule()).getByRole("radio", { name: "Short" }));
    const dialog = screen.getByRole("dialog");
    await click(within(dialog).getByRole("checkbox", { name: "Don't ask again" }));
    await click(within(dialog).getByRole("button", { name: "Save anyway" }));

    expect(readAskKeepLess()).toBe(false);
    const ask = within(card("How long to keep")).getByRole("switch", { name: "Ask before keeping less" });
    expect(ask.getAttribute("aria-checked")).toBe("false");

    await click(within(keepRule()).getByRole("radio", { name: "Balanced" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(updateDestination).toHaveBeenLastCalledWith("box", expect.objectContaining({ retention: BALANCED }));
  });

  it("does not remember the box of a question answered with no", async () => {
    await renderPage("destination:box");

    await click(within(keepRule()).getByRole("radio", { name: "Short" }));
    const dialog = screen.getByRole("dialog");
    await click(within(dialog).getByRole("checkbox", { name: "Don't ask again" }));
    await click(within(dialog).getByRole("button", { name: "Back" }));
    expect(readAskKeepLess()).toBe(true);
  });

  it("saves a rule that keeps more without a question", async () => {
    stage(location({ retention: SHORT }));
    await renderPage("destination:box");

    await click(within(keepRule()).getByRole("radio", { name: "Long" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(updateDestination).toHaveBeenCalledWith("box", expect.objectContaining({ retention: LONG }));
  });

  it("shows the five counts under Custom and saves one that was changed", async () => {
    localStorage.setItem("bombvault.askKeepLess", "off");
    await renderPage("destination:box");

    await click(within(keepRule()).getByRole("radio", { name: "Custom values" }));
    expect(updateDestination).not.toHaveBeenCalled();
    const days = within(card("How long to keep")).getByRole("spinbutton", { name: "Daily" });
    expect((days as HTMLInputElement).value).toBe("14");
    fireEvent.change(days, { target: { value: "30" } });

    await waitFor(
      () => expect(updateDestination).toHaveBeenCalledWith("box", expect.objectContaining({ retention: { ...LONG, keepDaily: 30 } })),
      { timeout: 3000 }
    );
  });

  it("lists a section's own value with the way back, and takes it through the target's route", async () => {
    await renderPage("destination:box");

    const keep = card("How long to keep");
    expect(within(keep).getByText("Custom values · Keeps 0 latest, 7 daily, 4 weekly, 6 monthly, 2 yearly.")).toBeTruthy();
    const back = within(keep).getAllByRole("button", { name: "Reset to the storage location" });
    // Containers, the copy its domain's off-site settings describe, goes back for its keep rules too.
    expect(back).toHaveLength(2);

    await click(back[1]);
    expect(updateOffsiteTarget).toHaveBeenCalledWith("t-flash", target(), undefined, ["retention"]);
    expect(await screen.findByText("Back to the storage location’s rules")).toBeTruthy();
  });

  it("asks before a section that keeps more goes back to the location's rule", async () => {
    stage(location({ sections: [section({ domain: "flash", targetId: "t-flash", retention: { ...LONG, keepYearly: 6 }, own: ["retention"] })] }));
    await renderPage("destination:box");

    const reset = () => within(card("How long to keep")).getByRole("button", { name: "Reset to the storage location" });
    await click(reset());
    await click(within(screen.getByRole("dialog")).getByRole("button", { name: "Back" }));
    expect(updateOffsiteTarget).not.toHaveBeenCalled();

    await click(reset());
    await click(within(screen.getByRole("dialog")).getByRole("button", { name: "Save anyway" }));
    expect(updateOffsiteTarget).toHaveBeenCalledWith("t-flash", target(), undefined, ["retention"]);
  });

  it("offers the primary copy no way back on a setting other than its keep rules", async () => {
    await renderPage("destination:box");

    for (const title of ["Connection", "Copy"]) {
      expect(within(card(title)).getAllByText("Containers").length).toBeGreaterThan(0);
      expect(within(card(title)).queryByRole("button", { name: "Reset to the storage location" })).toBeNull();
    }
  });

  it("says when each section copies", async () => {
    await renderPage("destination:box");

    const when = within(card("Copy")).getByText("When to copy").closest("div.flex-wrap") as HTMLElement;
    expect(await within(when).findByText("After every backup")).toBeTruthy();
    expect(within(when).getByText("Daily at 03:00")).toBeTruthy();
  });

  it("tests the connection through one of its sections and shows the verdict", async () => {
    await renderPage("destination:box");

    await click(screen.getByRole("button", { name: "Test connection" }));
    expect(testOffsiteTarget).toHaveBeenCalledWith("t-containers");
    expect(await screen.findByRole("button", { name: "Connected" })).toBeTruthy();
  });

  it("turns delete protection on for every section that follows", async () => {
    await renderPage("destination:box");

    await click(within(card("Delete protection")).getByRole("switch", { name: "Delete protection (append-only)" }));
    expect(updateDestination).toHaveBeenCalledWith("box", expect.objectContaining({ immutable: true }));
    expect(await screen.findByText("Delete protection on, also for Containers and Flash")).toBeTruthy();
  });

  it("shows a failed save and leaves the switch where the server has it", async () => {
    updateDestination.mockResolvedValue({ ok: false, error: "destination is in use" });
    await renderPage("destination:box");

    await click(within(card("Connection")).getByRole("switch", { name: "Off the premises" }));
    expect(await screen.findByText("destination is in use")).toBeTruthy();
    expect(within(card("Connection")).getByRole("switch", { name: "Off the premises" }).getAttribute("aria-checked")).toBe("true");
  });
});

describe("a destination that holds own folders", () => {
  const own = (domain: StorageLocationSection["domain"]) =>
    section({ domain, use: "home", where: `rclone:storagebox:bombvault/${domain}`, retention: BALANCED });
  const NONE = { keepLast: 0, keepDaily: 0, keepWeekly: 0, keepMonthly: 0, keepYearly: 0 };

  it("describes no copy when it holds only own folders, and says this location's card prunes them", async () => {
    stage(location({ sections: [own("containers"), own("flash")], retention: NONE }), []);
    await renderPage("destination:box");

    expect(cardTitles()).toEqual(["Own folders", "Connection", "rclone.conf", "Delete protection", "Bandwidth", "How long to keep", "Rules per section"]);
    expect(screen.queryByText("The first copy brings everything along, each later one only what is new.")).toBeNull();
    const prunes = card("Delete protection").textContent ?? "";
    expect(prunes).toContain(
      "BombVault prunes the own folders of Containers and Flash after each backup, by this location's How long to keep card.",
    );
    expect(prunes).not.toContain("Nothing prunes this copy");
  });

  it("describes its copies and its own folders apart when it holds both", async () => {
    stage(location({ sections: [own("vms"), section({ domain: "containers", targetId: "t-containers", retention: NONE })], retention: NONE }), []);
    await renderPage("destination:box");

    expect(cardTitles()).toContain("Copy");
    const prunes = card("Delete protection").textContent ?? "";
    expect(prunes).toContain("Nothing prunes this copy.");
    expect(prunes).toContain("BombVault prunes the own folder of VMs after each backup, by this location's How long to keep card.");
  });

  it("goes by a copy's own values, not the card, for who prunes it", async () => {
    const copy = { domain: "containers", targetId: "t-containers", own: ["retention"] } as const;
    stage(location({ sections: [section({ ...copy, retention: BALANCED })], retention: NONE }), []);
    await renderPage("destination:box");
    expect(card("Delete protection").textContent).toContain(en["storage.lock.pruneHere"]);
    cleanup();

    stage(location({ sections: [section({ ...copy, retention: NONE })], retention: BALANCED }), []);
    await renderPage("destination:box");
    expect(card("Delete protection").textContent).toContain(en["storage.lock.pruneNone"]);
  });

  it("names the sections when their copies are pruned differently", async () => {
    stage(location({
      sections: [
        section({ domain: "containers", targetId: "t-containers", retention: NONE }),
        section({ domain: "vms", targetId: "t-vms", retention: BALANCED }),
      ],
      retention: NONE,
    }), []);
    await renderPage("destination:box");
    const prunes = card("Delete protection").textContent ?? "";
    expect(prunes).toContain(`Containers: ${en["storage.lock.pruneNone"]}`);
    expect(prunes).toContain(`VMs: ${en["storage.lock.pruneHere"]}`);
  });

  it("says a section keeps everything by its own rule, and where to change that", async () => {
    stage(location({ sections: [{ ...own("vms"), retention: NONE, own: ["retention"] }], retention: BALANCED }), []);
    await renderPage("destination:box");

    expect(card("Delete protection").textContent).toContain(
      "Nothing prunes the own folder of VMs. Every keep value of that section is 0, so it grows until the space runs out. That is the section's own rule: change it under Rules per section.",
    );
  });

  it("leaves the section's own rule out when only the card is at zero", async () => {
    stage(location({ sections: [{ ...own("vms"), retention: NONE }], retention: NONE }), []);
    await renderPage("destination:box");

    const prunes = card("Delete protection").textContent ?? "";
    expect(prunes).toContain("Nothing prunes the own folder of VMs.");
    expect(prunes).not.toContain("own rule");
  });

  it("names a section that prunes by values of its own apart from those on the card", async () => {
    stage(location({ sections: [own("containers"), { ...own("vms"), own: ["retention"] }], retention: BALANCED }), []);
    await renderPage("destination:box");

    const prunes = card("Delete protection").textContent ?? "";
    expect(prunes).toContain("BombVault prunes the own folder of Containers after each backup, by this location's How long to keep card.");
    expect(prunes).toContain("BombVault prunes the own folder of VMs after each backup, by that section's own values under Rules per section.");
  });
});

describe("a folder on this host", () => {
  beforeEach(() => stage(LOCAL, []));

  it("has only the cards a folder has", async () => {
    await renderPage("path:abc");

    expect(cardTitles()).toEqual(["Connection", "How long to keep", "Rules per section"]);
    expect(screen.getByText("Local folder · Used by Containers and VMs")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Test connection" })).toBeNull();
    expect(getStorageLocation).toHaveBeenCalledTimes(1);
  });

  it("shows delete protection once the folder carries one", async () => {
    stage({ ...LOCAL, protection: { immutable: true, testable: false } }, []);
    await renderPage("path:abc");

    const protection = card("Delete protection");
    expect(within(protection).getByText("Delete protection (append-only)")).toBeTruthy();
    expect(within(protection).queryByText("Who prunes")).toBeNull();
  });

  it("asks before a folder's card keeps less, and saves it for that folder alone", async () => {
    await renderPage("path:abc");

    await click(within(keepRule()).getByRole("radio", { name: "Short" }));
    const question = await screen.findByRole("dialog");
    expect(saveFolderCard).not.toHaveBeenCalled();
    await click(within(question).getByRole("button", { name: "Save anyway" }));
    await waitFor(() => expect(saveFolderCard).toHaveBeenCalledWith("path:abc", expect.objectContaining({ keepMonthly: 3, keepYearly: 0 })));
    expect(putSettings).not.toHaveBeenCalled();
  });

  it("lets a section with a local rule of its own go back to the shared one", async () => {
    await renderPage("path:abc");

    await click(within(card("How long to keep")).getByRole("button", { name: "Reset to the storage location" }));
    await waitFor(() => expect(putSettings).toHaveBeenCalledWith(expect.objectContaining({ ownRetention: {} })));
  });
});

describe("a named repository", () => {
  const ARCHIVE = location({
    id: "repo:archive",
    object: "repo",
    kind: "local",
    provider: "",
    mark: undefined,
    backend: "local",
    name: "Archive",
    where: "/mnt/disks/archive",
    sections: [],
    retention: BALANCED,
    offPremises: false,
  });

  beforeEach(() => stage(ARCHIVE, []));

  it("shows the rule it ages by without offering to change it", async () => {
    await renderPage("repo:archive");

    expect(cardTitles()).toEqual(["Connection", "How long to keep", "Rules per section"]);
    expect(screen.queryByRole("radiogroup", { name: "How long to keep" })).toBeNull();
    expect(within(card("How long to keep")).getByText("Balanced")).toBeTruthy();
  });

  it("asks before switching off a repository entries still back up to", async () => {
    listRepos.mockResolvedValue({ ok: true, repos: [{ id: "archive", inUse: 2 } as NamedRepo] });
    await renderPage("repo:archive");

    await click(within(card("Connection")).getByRole("switch", { name: "Available" }));

    expect(await screen.findByText(en["repos.disableWarn"].replace("{n}", "2"))).toBeTruthy();
    expect(screen.getByText(en["storage.offAsk"])).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(updateRepo).not.toHaveBeenCalled();

    await click(within(card("Connection")).getByRole("switch", { name: "Available" }));
    expect(updateRepo).toHaveBeenCalledWith("archive", { enabled: false });
  });

  it("can switch off the protection a local repository already carries, through the repository's route", async () => {
    stage({ ...ARCHIVE, protection: { immutable: true, testable: false } }, []);
    await renderPage("repo:archive");

    await click(within(card("Delete protection")).getByRole("switch", { name: "Delete protection (append-only)" }));
    expect(updateRepo).toHaveBeenCalledWith("archive", { immutable: false });
  });

  it("saves delete protection of a remote repository through the repository's route", async () => {
    stage({ ...ARCHIVE, kind: "offsite", backend: "sftp", where: "sftp:nas:/archive" }, []);
    await renderPage("repo:archive");

    await click(within(card("Delete protection")).getByRole("switch", { name: "Delete protection (append-only)" }));
    expect(updateRepo).toHaveBeenCalledWith("archive", { immutable: true });
  });
});

describe("a rest-server set up for one section", () => {
  const OWN = target({ id: "t-rest", domain: "vms", destinationId: undefined, repo: "rest:https://nas:8000/tower", immutable: true });

  beforeEach(() => {
    stage(REST, [OWN]);
    getCloudCredSets.mockResolvedValue({
      ok: true,
      sets: [
        { id: "set-default", name: "Default sign-in", s3KeyId: "", s3Region: "", restUser: "tower", s3StorageClass: "", s3SecretSet: false, restPasswordSet: true, default: true },
        { id: "set-nas", name: "NAS login", s3KeyId: "", s3Region: "", restUser: "backup", s3StorageClass: "", s3SecretSet: false, restPasswordSet: true },
      ],
    });
  });

  it("says when delete protection was last proven and proves it again against its own target", async () => {
    await renderPage("target:t-rest");

    const protection = card("Delete protection");
    expect(within(protection).getByText("Last: delete refused, 3 days ago")).toBeTruthy();
    await click(within(protection).getByRole("button", { name: "Test" }));
    expect(tamperTestOffsiteTarget).toHaveBeenCalledWith("t-rest");
    expect(await within(protection).findByRole("button", { name: "Passed" })).toBeTruthy();
  });

  it("says why when the far side does not refuse", async () => {
    tamperTestOffsiteTarget.mockResolvedValue({ ok: true, testable: true, protected: false, detail: "DELETE answered 200" });
    await renderPage("target:t-rest");

    await click(within(card("Delete protection")).getByRole("button", { name: "Test" }));
    expect(await screen.findByText("DELETE answered 200")).toBeTruthy();
    expect(within(card("Delete protection")).getByRole("button", { name: "Failed" })).toBeTruthy();
  });

  it("names the default sign-in a location without one uses and points it at another", async () => {
    await renderPage("target:t-rest");

    const signIn = card("Sign-in");
    expect(await within(signIn).findByText("tower")).toBeTruthy();
    expect(within(signIn).getByRole("combobox", { name: "Signs in with" }).textContent).toContain("Default sign-in (default)");
    await click(within(signIn).getByRole("combobox", { name: "Signs in with" }));
    await click(screen.getByRole("option", { name: "NAS login" }));
    expect(updateOffsiteTarget).toHaveBeenCalledWith("t-rest", expect.objectContaining({ credsRef: "set-nas", repo: OWN.repo }));
  });

  it("opens the sign-in it uses in the window the settings page opens too", async () => {
    await renderPage("target:t-rest");

    const signIn = card("Sign-in");
    await within(signIn).findByText("tower");
    expect(within(signIn).queryByRole("button", { name: "New sign-in" })).toBeNull();
    await click(within(signIn).getByRole("button", { name: "Edit" }));
    const window = screen.getByRole("dialog", { name: "Default sign-in" });
    expect((within(window).getByLabelText("User name") as HTMLInputElement).value).toBe("tower");
    expect(within(window).getByRole("button", { name: /^Test/ })).toBeTruthy();
  });

  it("writes a changed rule back as the target's five columns", async () => {
    localStorage.setItem("bombvault.askKeepLess", "off");
    await renderPage("target:t-rest");

    await click(within(keepRule()).getByRole("radio", { name: "Short" }));
    expect(updateOffsiteTarget).toHaveBeenCalledWith("t-rest", expect.objectContaining({ retentionKeepDaily: 7, retentionKeepMonthly: 3 }));
  });
});

describe("the copy a section's off-site settings describe", () => {
  const PRIMARY = location({
    id: "target:t-primary",
    object: "target",
    provider: "",
    mark: undefined,
    backend: "sftp",
    name: "Old NAS",
    where: "sftp:backup@nas:/srv/restic",
    sections: [section({ domain: "files", targetId: "t-primary", primary: true })],
  });

  it("lets its keep rules and its accepted risk be changed here and nothing else", async () => {
    stage(PRIMARY, [target({ id: "t-primary", domain: "files", destinationId: undefined, sortOrder: 0 })]);
    await renderPage("target:t-primary");

    expect(screen.getAllByRole("switch").map((s) => s.getAttribute("aria-label"))).toEqual(["Accept without delete protection", "Ask before keeping less"]);
    expect(screen.getAllByRole("radiogroup")).toHaveLength(1);
    expect(within(card("How long to keep")).getByRole("radio", { name: "Long" })).toBeTruthy();
    expect(
      screen.getByLabelText(
        "This is the copy from the off-site field of Folders. Here you set its name, how long it keeps backups and whether you accept it without delete protection. Its other values come from Settings, Storage locations."
      )
    ).toBeTruthy();
  });
});

describe("a copy kept on a folder of this host", () => {
  it("can be accepted without delete protection like a copy anywhere else", async () => {
    const usb = location({
      id: "target:t-usb",
      object: "target",
      kind: "offsite",
      provider: "",
      mark: undefined,
      backend: "local",
      name: "USB disk",
      where: "/mnt/disks/usb/bv/containers",
      protection: { immutable: false, testable: false },
      sections: [section({ domain: "containers", targetId: "t-usb" })],
    });
    stage(usb, [target({ id: "t-usb", repo: "/mnt/disks/usb/bv/containers", destinationId: undefined })]);
    await renderPage("target:t-usb");

    expect(within(card("Delete protection")).getByRole("switch", { name: "Accept without delete protection" })).toBeTruthy();
    expect(screen.queryByRole("switch", { name: "Delete protection (append-only)" })).toBeNull();
  });
});

describe("rules per section", () => {
  function ruleRow(domain: string): HTMLElement {
    return within(card("Rules per section")).getByText(domain).parentElement!.parentElement!;
  }

  async function openRules(domain: string): Promise<HTMLElement> {
    await click(within(ruleRow(domain)).getByRole("button", { name: "Change rules" }));
    return screen.findByRole("dialog", { name: `Rules for ${domain}` });
  }

  describe("on a destination", () => {
    beforeEach(() =>
      stage(
        location({
          sections: [
            section({ domain: "containers", targetId: "t-containers", primary: true, own: ["retention", "compression", "limits", "enabled"] }),
            section({ domain: "flash", targetId: "t-flash", retention: BALANCED, own: ["retention"] }),
            section({ domain: "vms", targetId: "t-vms", where: "rclone:storagebox:bombvault/vms" }),
          ],
        }),
        [target(), target({ id: "t-vms", domain: "vms" })]
      )
    );

    it("says for each section whether it follows the location or holds rules of its own", async () => {
      await renderPage("destination:box");

      expect(ruleRow("VMs").textContent).toContain("Follows the storage location");
      expect(ruleRow("Flash").textContent).toContain("Own rules: How long to keep");
      expect(within(card("Rules per section")).getByRole("link", { name: "Open storage locations" }).getAttribute("href")).toBe("/storage");
    });

    it("offers the copy from a section's off-site field no window", async () => {
      await renderPage("destination:box");

      expect(within(ruleRow("Containers")).queryByRole("button", { name: "Change rules" })).toBeNull();
      expect(within(ruleRow("VMs")).getByRole("button", { name: "Change rules" })).toBeTruthy();
    });

    it("gives a section its own compression through its target, and takes it back", async () => {
      await renderPage("destination:box");
      const window = await openRules("VMs");

      expect(within(window).getByText("Apply only to VMs on Storage Box.")).toBeTruthy();
      expect(within(window).getByText("rclone:storagebox:bombvault/vms")).toBeTruthy();
      const compression = within(window).getByRole("radiogroup", { name: "Compression" });
      expect(within(compression).getByRole("radio", { name: "Like the storage location" }).getAttribute("aria-checked")).toBe("true");

      await click(within(compression).getByRole("radio", { name: "Maximum" }));
      await waitFor(() => expect(updateOffsiteTarget).toHaveBeenCalledTimes(1));
      expect(updateOffsiteTarget.mock.calls[0][0]).toBe("t-vms");
      expect(updateOffsiteTarget.mock.calls[0][1]).toMatchObject({ compression: "max" });
    });

    it("lets a section keep fewer backups than its location only after the question", async () => {
      await renderPage("destination:box");
      const window = await openRules("VMs");

      await click(within(within(window).getByRole("radiogroup", { name: "How long to keep" })).getByRole("radio", { name: "Custom values" }));
      vi.useFakeTimers();
      fireEvent.change(within(window).getByRole("spinbutton", { name: "Monthly" }), { target: { value: "2" } });
      await act(async () => {
        vi.runAllTimers();
      });
      vi.useRealTimers();

      const question = await screen.findByText(/^Keep less\?/);
      expect(updateOffsiteTarget).not.toHaveBeenCalled();
      await click(within(question.closest("[role=dialog]") as HTMLElement).getByRole("button", { name: "Save anyway" }));
      await waitFor(() => expect(updateOffsiteTarget).toHaveBeenCalledTimes(1));
      expect(updateOffsiteTarget.mock.calls[0][0]).toBe("t-vms");
      expect(updateOffsiteTarget.mock.calls[0][1]).toMatchObject({ retentionKeepDaily: 14, retentionKeepMonthly: 2 });
    });

    it("gives everything a section holds back to the location in one step", async () => {
      await renderPage("destination:box");
      const window = await openRules("Flash");

      expect(within(within(window).getByRole("radiogroup", { name: "How long to keep" })).getByRole("radio", { name: "Custom values" }).getAttribute("aria-checked")).toBe("true");
      await click(within(window).getByRole("button", { name: "Reset to the storage location" }));

      await waitFor(() => expect(updateOffsiteTarget).toHaveBeenCalledTimes(1));
      expect(updateOffsiteTarget.mock.calls[0][0]).toBe("t-flash");
      expect(updateOffsiteTarget.mock.calls[0][3]).toEqual(["retention"]);
    });

    it("closes on Done", async () => {
      await renderPage("destination:box");
      const window = await openRules("VMs");
      await click(within(window).getByRole("button", { name: "Done" }));

      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });

  describe("on a destination that holds own folders", () => {
    beforeEach(() =>
      stage(
        location({
          sections: [
            section({ domain: "containers", use: "home", where: "rclone:storagebox:bombvault/containers" }),
            section({ domain: "vms", use: "home", where: "rclone:storagebox:bombvault/vms", retention: SHORT, own: ["retention"] }),
          ],
        }),
        []
      )
    );

    it("gives an own folder a keep rule of its own in the settings", async () => {
      await renderPage("destination:box");
      expect(ruleRow("Containers").textContent).toContain("Follows the storage location");
      const window = await openRules("Containers");

      await click(within(within(window).getByRole("radiogroup", { name: "How long to keep" })).getByRole("radio", { name: "Custom values" }));
      vi.useFakeTimers();
      fireEvent.change(within(window).getByRole("spinbutton", { name: "Daily" }), { target: { value: "30" } });
      await act(async () => {
        vi.runAllTimers();
      });
      vi.useRealTimers();

      await waitFor(() => expect(putSettings).toHaveBeenCalledTimes(1));
      expect(putSettings.mock.calls[0][0].ownRetention).toEqual({ vms: SHORT, containers: { ...LONG, keepDaily: 30 } });
      expect(updateOffsiteTarget).not.toHaveBeenCalled();
    });

    it("puts an own folder with its own rule back on the How long to keep card", async () => {
      await renderPage("destination:box");

      await click(within(card("How long to keep")).getByRole("button", { name: "Reset to the storage location" }));

      await waitFor(() => expect(putSettings).toHaveBeenCalledTimes(1));
      expect(putSettings.mock.calls[0][0].ownRetention).toEqual({});
    });
  });

  describe("on a folder of this host", () => {
    beforeEach(() => stage(LOCAL, []));

    it("writes a section's own local rule into the settings, and offers no compression of its own", async () => {
      await renderPage("path:abc");
      const window = await openRules("Containers");

      expect(within(window).queryByRole("radiogroup", { name: "Compression" })).toBeNull();
      await click(within(within(window).getByRole("radiogroup", { name: "How long to keep" })).getByRole("radio", { name: "Custom values" }));
      vi.useFakeTimers();
      fireEvent.change(within(window).getByRole("spinbutton", { name: "Daily" }), { target: { value: "30" } });
      await act(async () => {
        vi.runAllTimers();
      });
      vi.useRealTimers();

      await waitFor(() => expect(putSettings).toHaveBeenCalledTimes(1));
      expect(putSettings.mock.calls[0][0].ownRetention).toEqual({ vms: SHORT, containers: { ...LONG, keepDaily: 30 } });
    });

    it("takes a section back to the shared rule", async () => {
      await renderPage("path:abc");
      const window = await openRules("VMs");

      await click(within(within(window).getByRole("radiogroup", { name: "How long to keep" })).getByRole("radio", { name: "Like the storage location" }));

      await waitFor(() => expect(putSettings).toHaveBeenCalledTimes(1));
      expect(putSettings.mock.calls[0][0].ownRetention).toEqual({});
    });
  });

  it("has no card where the location is the target of one section alone", async () => {
    stage(REST, [target({ id: "t-rest", domain: "vms", destinationId: "" })]);
    await renderPage("target:t-rest");

    expect(cardTitles()).not.toContain("Rules per section");
  });

  it("says so when no section backs up to the location yet", async () => {
    stage(location({ sections: [] }), []);
    await renderPage("destination:box");

    expect(within(card("Rules per section")).getByText("No section backs up here yet.")).toBeTruthy();
    expect(within(card("Rules per section")).queryByRole("button", { name: "Change rules" })).toBeNull();
  });
});

describe("a target typed in by hand under a destination", () => {
  const LOOSE = { id: "t-loose", domain: "vms", name: "appdata-2024", repo: "rclone:storagebox:bombvault/appdata-2024", primary: false };

  beforeEach(() => {
    stage(location());
    listDestinations.mockResolvedValue({ ok: true, destinations: [{ ...BOX, adoptable: [LOOSE] }] });
    adoptIntoDestination.mockResolvedValue({ ok: true });
  });

  it("is offered with its address, asks on the button and is taken over on the second press", async () => {
    await renderPage("destination:box");

    const adopt = card("Already under this storage location");
    expect(within(adopt).getByText("rclone:storagebox:bombvault/appdata-2024")).toBeTruthy();
    await click(within(adopt).getByRole("button", { name: "Take over" }));
    expect(adoptIntoDestination).not.toHaveBeenCalled();
    await click(within(adopt).getByRole("button", { name: new RegExp(en["storage.adopt.takeAsk"]) }));

    await waitFor(() => expect(adoptIntoDestination).toHaveBeenCalledWith("box", "t-loose"));
    expect(await screen.findByText("Now following Storage Box: VMs")).toBeTruthy();
  });

  it("leaves the card out where there is none", async () => {
    listDestinations.mockResolvedValue({ ok: true, destinations: [BOX] });
    await renderPage("destination:box");

    expect(cardTitles()).not.toContain("Already under this storage location");
  });
});

describe("a location that cannot be shown", () => {
  it("says so when it no longer exists, with the way back to the list", async () => {
    getStorageLocation.mockRejectedValue(new ApiError(404, "HTTP 404"));
    await renderPage("destination:gone");

    expect(screen.getByText("This storage location no longer exists.")).toBeTruthy();
    await click(screen.getByRole("button", { name: "Back to Storage locations" }));
    expect(screen.getByText("the list")).toBeTruthy();
  });

  it("offers to try again when the read failed, and shows the location then", async () => {
    getStorageLocation.mockRejectedValueOnce(new Error("offline"));
    await renderPage("path:abc");
    expect(screen.getByText("The storage locations could not be loaded")).toBeTruthy();

    stage(LOCAL, []);
    await click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Local folder · Used by Containers and VMs")).toBeTruthy();
  });
});

describe("a location whose repository went away", () => {
  beforeEach(() => stage(location()));

  it("offers to start a new repository, asks on the button with a warning and tests again on the second press", async () => {
    testOffsiteTarget.mockResolvedValueOnce({ ok: false, code: "repo-gone", error: "server text" });
    testOffsiteTarget.mockResolvedValueOnce({ ok: true, reachable: true, initialized: false });
    startOverAtLocation.mockResolvedValue({ ok: true });
    await renderPage("destination:box");

    await click(screen.getByRole("button", { name: "Test connection" }));
    expect(await screen.findByText(/The repository that was here is gone/)).toBeTruthy();
    expect(startOverAtLocation).not.toHaveBeenCalled();

    await click(screen.getByRole("button", { name: "Start a new repository here" }));
    expect(startOverAtLocation).not.toHaveBeenCalled();
    expect(screen.getByText(en["storage.startOverWarn"])).toBeTruthy();
    await click(screen.getByRole("button", { name: new RegExp(en["storage.startOverAsk"]) }));

    await waitFor(() => expect(startOverAtLocation).toHaveBeenCalledWith("destination:box"));
    expect(await screen.findByText("The repository does not exist yet. The first replication creates it.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Start a new repository here" })).toBeNull();
  });

  it("asks whether the backups found of a section are this server's own, and takes them on", async () => {
    confirmPlacementDefault.mockResolvedValue({ ok: true });
    stage(location({ sections: [section({ domain: "files", targetId: "t-files", awaitsDecision: true })] }));
    await renderPage("destination:box");

    const decision = within(screen.getByTestId("copy-decision"));
    expect(decision.getByText(en["copyDecision.title"].replace("{domain}", en["nav.files"]))).toBeTruthy();
    expect(decision.getByText(en["copyDecision.body"].replace("{domain}", en["nav.files"]))).toBeTruthy();
    await click(decision.getByRole("button", { name: en["copyDecision.take"] }));

    expect(confirmPlacementDefault).toHaveBeenCalledWith("files", []);
    expect(await screen.findByText(en["copyDecision.taken"].replace("{domain}", en["nav.files"]))).toBeTruthy();
  });

  it("leads from the decision to the section's rules without taking anything on", async () => {
    stage(location({ sections: [section({ domain: "files", targetId: "t-files", awaitsDecision: true })] }));
    await renderPage("destination:box");

    await click(within(screen.getByTestId("copy-decision")).getByRole("button", { name: en["copyDecision.check"] }));

    expect(screen.getByText("the list")).toBeTruthy();
    expect(confirmPlacementDefault).not.toHaveBeenCalled();
  });

  it("asks nothing while no copy here waits", async () => {
    stage(location());
    await renderPage("destination:box");
    expect(screen.queryByTestId("copy-decision")).toBeNull();
  });

  it.each([
    ["repo-wrong-key", /this instance's key does not open it/],
    ["bucket-missing", /This bucket does not exist on the server/],
  ])("says why the last copy was refused before any test, %s", async (refused, says) => {
    stage(location({ refused }));
    await renderPage("destination:box");

    expect(screen.getByText(says)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Start a new repository here" })).toBeNull();
  });

  it.each([
    ["repo-wrong-key", /this instance's key does not open it/],
    ["bucket-missing", /This bucket does not exist on the server/],
  ])("translates what the test was refused for, %s", async (code, says) => {
    testOffsiteTarget.mockResolvedValueOnce({ ok: false, code, error: "server text" });
    await renderPage("destination:box");

    await click(screen.getByRole("button", { name: "Test connection" }));
    expect(await screen.findByText(says)).toBeTruthy();
    expect(screen.queryByText("server text")).toBeNull();
  });

  it("says so before any test when a run found it gone, also for a named repository", async () => {
    const bucket = location({
      id: "repo:r1",
      object: "repo",
      backend: "s3",
      name: "Bucket",
      where: "s3:s3.example.com/bucket",
      sections: [section({ use: "home", repoId: "r1" })],
      gone: true,
    });
    stage(bucket);
    startOverAtLocation.mockImplementation(async () => {
      stage({ ...bucket, gone: false });
      return { ok: true };
    });
    await renderPage("repo:r1");

    expect(screen.getByText(/The repository that was here is gone/)).toBeTruthy();
    await click(screen.getByRole("button", { name: "Start a new repository here" }));
    await click(screen.getByRole("button", { name: new RegExp(en["storage.startOverAsk"]) }));

    await waitFor(() => expect(startOverAtLocation).toHaveBeenCalledWith("repo:r1"));
    expect(await screen.findByText("The next backup or copy here creates a new repository.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Start a new repository here" })).toBeNull();
    expect(screen.queryByText(/The repository that was here is gone/)).toBeNull();
  });

  it("offers nothing when a test only finds no repository yet", async () => {
    testOffsiteTarget.mockResolvedValue({ ok: true, reachable: true, initialized: false });
    await renderPage("destination:box");

    await click(screen.getByRole("button", { name: "Test connection" }));
    expect(await screen.findByText("The repository does not exist yet. The first replication creates it.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Start a new repository here" })).toBeNull();
  });
});
