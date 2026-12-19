// @vitest-environment jsdom
// On a phone the add window offers folders of the phone's own storage and
// nothing about ZFS or shares.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, screen, waitFor } from "@testing-library/react";
import { DESKTOP_QUERY } from "../../lib/useMediaQuery";
import { renderWithProviders } from "../../lib/placement.testsupport";

const fake = await vi.hoisted(async () => (await import("../../lib/placement.testsupport")).createPlacementApi());
const calls = vi.hoisted(() => ({
  browse: vi.fn(),
  listFileSets: vi.fn(),
  getFileSetPreset: vi.fn(),
  zfsHostDatasets: vi.fn(),
}));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...fake.api,
  ...calls,
  listRepos: () => Promise.resolve({ ok: true, repos: [] }),
}));

const platform = vi.hoisted(() => ({ kind: "android" }));
vi.mock("../../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/usePlatform")>()),
  usePlatform: () => platform.kind,
  useAndroid: () => platform.kind === "android",
  useDesktopApp: () => platform.kind === "desktop",
}));

const { AddWindow } = await import("./AddWindow");

window.matchMedia = ((query: string) => ({
  matches: query === DESKTOP_QUERY,
  media: query,
  onchange: null,
  addListener: () => {},
  removeListener: () => {},
  addEventListener: () => {},
  removeEventListener: () => {},
  dispatchEvent: () => false,
})) as unknown as typeof window.matchMedia;

const JUNK = {
  app: "systemJunk",
  entries: [
    { line: ".thumbnails", kind: "phoneThumbnails", optional: false },
    { line: ".trashed-*", kind: "phoneTrash", optional: false },
    { line: ".pending-*", kind: "phonePending", optional: false },
    { line: "*.tmp", kind: "tempFiles", optional: false },
  ],
};

beforeEach(() => {
  platform.kind = "android";
  fake.reset();
  vi.clearAllMocks();
  localStorage.setItem("bv-lang", "en");
  calls.browse.mockResolvedValue({ ok: true, dirs: [] });
  calls.listFileSets.mockResolvedValue({ ok: true, fileSets: [] });
  calls.getFileSetPreset.mockResolvedValue({ ok: true, offered: false, name: "", path: "", excludes: [], junk: JUNK });
  calls.zfsHostDatasets.mockResolvedValue({ ok: false });
});

afterEach(cleanup);

async function open() {
  await act(async () => {
    renderWithProviders(
      <AddWindow start="choose" enabled={{ files: true, zfs: true }} hostMountRoot="/storage/emulated/0" hostRoot="/sdcard" onClose={vi.fn()} onAdded={vi.fn()} />
    );
  });
}

describe("the add window on a phone", () => {
  it("goes straight to the folder form without a ZFS choice", async () => {
    await open();
    expect(screen.queryByText(/ZFS/i)).toBeNull();
    expect(screen.queryByText(/under \/mnt/i)).toBeNull();
    expect(screen.getByPlaceholderText("DCIM/Camera")).toBeTruthy();
    expect(screen.queryByText(/VMs/)).toBeNull();
  });

  it("offers only the junk a phone leaves behind", async () => {
    await open();
    await waitFor(() => expect(screen.getByText(".trashed-*")).toBeTruthy());
    expect(screen.getByText(".thumbnails")).toBeTruthy();
    expect(screen.getByText(".pending-*")).toBeTruthy();
    expect(screen.queryByText("@eaDir")).toBeNull();
  });
});

describe("the user shares folder", () => {
  it("is not read on a phone, which has no such folder", async () => {
    await open();
    expect(calls.browse).not.toHaveBeenCalled();
  });

  it("is not read in the desktop app", async () => {
    platform.kind = "desktop";
    vi.stubGlobal("EventSource", class { close() {} });
    await open();
    expect(calls.browse).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it("is read where shares exist", async () => {
    platform.kind = "unraid";
    await open();
    expect(calls.browse).toHaveBeenCalledWith("user");
  });
});
