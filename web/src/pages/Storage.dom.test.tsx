// @vitest-environment jsdom
/**
 * The Storage locations page.
 *
 * A row says where a location is, who uses it and how full it is. A backend
 * that reports no size must not look like an empty one, and a list that did
 * not load must not look like no locations.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useParams } from "react-router-dom";

import type { Settings, StorageLocation, StreamingSettings } from "../lib/api";
import { I18nProvider } from "../lib/i18n";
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
    listStorageLocations: vi.fn(),
    getStreaming: vi.fn(),
    setStreaming: vi.fn(),
    getSettings: vi.fn(),
    listOffsiteTargets: vi.fn(),
  };
});

const api = await import("../lib/api");
const listStorageLocations = vi.mocked(api.listStorageLocations);
const getStreaming = vi.mocked(api.getStreaming);
const setStreaming = vi.mocked(api.setStreaming);
const getSettings = vi.mocked(api.getSettings);
const listOffsiteTargets = vi.mocked(api.listOffsiteTargets);

function settingsAnswer(over: Partial<Settings> = {}) {
  return { ok: true, settings: settings(over), hostMountRoot: "" };
}

function settings(over: Partial<Settings> = {}): Settings {
  return {
    containersOffsite: "",
    vmsOffsite: "",
    flashOffsite: "",
    filesOffsite: "",
    zfsOffsite: "",
    configOffsite: "",
    noOffsiteByChoice: false,
    ...over,
  } as unknown as Settings;
}

const { StoragePage } = await import("./Storage");

const GB = 1024 ** 3;
const KEEP = { keepLast: 0, keepDaily: 7, keepWeekly: 4, keepMonthly: 6, keepYearly: 1 };

function location(over: Partial<StorageLocation> = {}): StorageLocation {
  return {
    id: "path:abc",
    object: "path",
    kind: "local",
    provider: "",
    backend: "local",
    name: "bombvault",
    where: "/mnt/user/backups/bombvault",
    enabled: true,
    offPremises: false,
    sections: [],
    retention: KEEP,
    protection: { immutable: false, testable: false },
    capacity: {},
    ...over,
  };
}

function uses(domain: "containers" | "vms" | "files") {
  return {
    domain,
    use: "home" as const,
    where: "",
    enabled: true,
    immutable: false,
    retention: KEEP,
    compression: "auto" as const,
    limitUpload: 0,
    limitDownload: 0,
    own: [],
  };
}

const STREAMING: StreamingSettings = {
  enabled: false,
  mediaServers: [],
  mediaServersAuto: true,
  thresholdMbit: 2,
  limitKiB: 512,
  holdMin: 5,
};

function Opened() {
  return <p>opened {useParams().id}</p>;
}

async function renderPage() {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={["/storage"]}>
            <Routes>
              <Route path="/storage" element={<StoragePage />} />
              <Route path="/storage/:id" element={<Opened />} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>
    );
  });
}

function row(name: string): HTMLElement {
  return screen.getByRole("link", { name }).closest("li")!;
}

beforeEach(() => {
  localStorage.clear();
  getStreaming.mockResolvedValue({ ok: true, settings: STREAMING, candidates: [], streaming: "" });
  setStreaming.mockResolvedValue({ ok: true });
  getSettings.mockResolvedValue(settingsAnswer());
  listOffsiteTargets.mockResolvedValue({ ok: true, targets: [] });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("the list", () => {
  it("shows where a location is and how full it is", async () => {
    listStorageLocations.mockResolvedValue({
      ok: true,
      locations: [
        location({
          sections: [uses("containers"), uses("vms")],
          capacity: { usedBytes: 412 * GB, totalBytes: 3584 * GB, weeksToFull: 33 },
        }),
      ],
    });
    await renderPage();

    const local = row("Local");
    expect(within(local).getByText("/mnt/user/backups/bombvault")).toBeTruthy();
    expect(within(local).getByText("412 GB in use")).toBeTruthy();
    expect(within(local).getByText("3.1 TB of 3.5 TB free")).toBeTruthy();
    expect(within(local).getByRole("meter").closest(".glim-meter-space")).toBeTruthy();
    expect(within(local).getByRole("meter").getAttribute("aria-valuenow")).toBe("11");
    expect(local.closest(".glim-connection-list")).toBeTruthy();
    expect(within(local).getByLabelText("11 % used. At the growth of the last weeks, full in about 33 weeks.")).toBeTruthy();
  });

  it("says how much a measured location holds, and that the size of another is unknown", async () => {
    listStorageLocations.mockResolvedValue({
      ok: true,
      locations: [
        location({ capacity: { usedBytes: 10 * GB, totalBytes: 100 * GB } }),
        location({ id: "destination:b2", name: "B2", kind: "offsite", backend: "s3", capacity: { unsupported: true, storedBytes: 2 * GB } }),
      ],
    });
    await renderPage();

    expect(within(row("Local")).getByText("90 GB of 100 GB free")).toBeTruthy();
    expect(within(row("Local")).queryByText(/Size unknown/)).toBeNull();
    const b2 = row("B2");
    expect(within(b2).getByText("2.0 GB · Size unknown")).toBeTruthy();
    expect(within(b2).queryByRole("meter")).toBeNull();
    expect(
      within(b2).getByLabelText('This storage location does not report how big it is. That is why the "full" line is missing.')
    ).toBeTruthy();
  });

  it("does not claim a remote reports no size when nobody has asked it yet", async () => {
    listStorageLocations.mockResolvedValue({
      ok: true,
      locations: [location({ id: "target:t1", name: "NAS", kind: "offsite", backend: "sftp", capacity: {} })],
    });
    await renderPage();

    expect(
      within(row("NAS")).getByLabelText(
        "BombVault has not measured how full this storage location is yet. It does when you open the location's page."
      )
    ).toBeTruthy();
  });

  it("warns when a location fills within weeks", async () => {
    listStorageLocations.mockResolvedValue({
      ok: true,
      locations: [location({ capacity: { usedBytes: 95 * GB, totalBytes: 100 * GB, weeksToFull: 3 } })],
    });
    await renderPage();

    expect(row("Local").querySelector(".glim-badge--warn")?.textContent).toBe("full in about 3 weeks");
  });

  it("says a location is off and names delete protection", async () => {
    listStorageLocations.mockResolvedValue({
      ok: true,
      locations: [location({ enabled: false, protection: { immutable: true, testable: false } })],
    });
    await renderPage();

    const local = row("Local");
    expect(within(local).getByText("Off")).toBeTruthy();
    expect(within(local).getByText("Delete protection")).toBeTruthy();
    expect(within(local).queryByLabelText(/% used/)).toBeNull();
  });

  it("opens a location from its row and from Open", async () => {
    listStorageLocations.mockResolvedValue({ ok: true, locations: [location({ id: "destination:4f2a", object: "destination", kind: "offsite", name: "Box" })] });
    await renderPage();

    const link = screen.getByRole("link", { name: "Box" });
    expect(link.getAttribute("href")).toBe("/storage/destination%3A4f2a");
    fireEvent.click(link);
    expect(await screen.findByText("opened destination:4f2a")).toBeTruthy();
    cleanup();

    await renderPage();
    fireEvent.click(within(row("Box")).getByRole("button", { name: "Open" }));
    expect(await screen.findByText("opened destination:4f2a")).toBeTruthy();
  });

  it("calls the one folder on this host Local, and several by their folder names", async () => {
    listStorageLocations.mockResolvedValue({ ok: true, locations: [location()] });
    await renderPage();
    expect(screen.getByRole("link", { name: "Local" })).toBeTruthy();
    expect(screen.queryByRole("link", { name: "bombvault" })).toBeNull();
    cleanup();

    listStorageLocations.mockResolvedValue({
      ok: true,
      locations: [location(), location({ id: "path:vms", name: "domains", where: "/mnt/user/domains" })],
    });
    await renderPage();
    expect(screen.getByRole("link", { name: "bombvault" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "domains" })).toBeTruthy();
  });

  it("says so when there is no location", async () => {
    listStorageLocations.mockResolvedValue({ ok: true, locations: [] });
    await renderPage();

    expect(screen.getByText("No storage location yet")).toBeTruthy();
  });

  it("offers to try again when the list did not load, and loads it then", async () => {
    listStorageLocations.mockRejectedValueOnce(new Error("offline"));
    await renderPage();

    expect(screen.getByText("The storage locations could not be loaded")).toBeTruthy();
    expect(screen.queryByText("No storage location yet.")).toBeNull();

    listStorageLocations.mockResolvedValue({ ok: true, locations: [location()] });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    });
    expect(await screen.findByRole("link", { name: "Local" })).toBeTruthy();
  });
});

describe("streaming", () => {
  beforeEach(() => {
    listStorageLocations.mockResolvedValue({ ok: true, locations: [location()] });
  });

  it("shows the media servers and limits at rest while the switch is off", async () => {
    await renderPage();

    expect(screen.getByRole("switch", { name: "Slow off-site copies while streaming" }).getAttribute("aria-checked")).toBe("false");
    expect(screen.getByText("Media servers")).toBeTruthy();
    expect((screen.getByRole("button", { name: "Choose media servers" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("saves the switch and frees what depends on it", async () => {
    await renderPage();

    await act(async () => {
      fireEvent.click(screen.getByRole("switch", { name: "Slow off-site copies while streaming" }));
    });
    await waitFor(() => expect(setStreaming).toHaveBeenCalledWith({ ...STREAMING, enabled: true }));
    expect((screen.getByRole("button", { name: "Choose media servers" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("leaves the card out while every backup stays on the premises by choice", async () => {
    getSettings.mockResolvedValue(settingsAnswer({ noOffsiteByChoice: true }));
    await renderPage();

    expect(screen.queryByRole("switch", { name: "Slow off-site copies while streaming" })).toBeNull();
    expect(screen.queryByText("Streaming")).toBeNull();
  });

  it("shows the card once a section copies off-site, where the choice does not count", async () => {
    getSettings.mockResolvedValue(settingsAnswer({ noOffsiteByChoice: true, filesOffsite: "rest:http://box:8000/files" }));
    await renderPage();

    expect(screen.getByRole("switch", { name: "Slow off-site copies while streaming" })).toBeTruthy();
  });

  it("shows the card when the settings cannot be read", async () => {
    getSettings.mockRejectedValue(new Error("offline"));
    await renderPage();

    expect(screen.getByRole("switch", { name: "Slow off-site copies while streaming" })).toBeTruthy();
  });

  it("leaves the card out when its settings cannot be read", async () => {
    getStreaming.mockResolvedValue({ ok: false, error: "no docker" });
    await renderPage();

    expect(screen.queryByText("Streaming")).toBeNull();
  });
});
