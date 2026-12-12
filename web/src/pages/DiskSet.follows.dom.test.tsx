// @vitest-environment jsdom
/**
 * An image set's page follows its images: the line under its name counts what
 * the list below shows, and both catch up once an image run ends.
 */
import { useSyncExternalStore } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import { I18nProvider } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { DiskImage, DiskSet } from "../lib/disks";
import type { ProgressMap } from "../lib/progress";

let progress: ProgressMap = {};
const watchers = new Set<() => void>();
function setProgress(next: ProgressMap) {
  progress = next;
  watchers.forEach((w) => w());
}

const base: DiskSet = {
  id: "s1",
  name: "system",
  disks: [],
  linuxMode: "files",
  schedule: "weekly Sun 13:00",
  keep: [3, 7, 4, 6, 0],
  target: "loc",
  noTpm: false,
  lastImage: 0,
  lastOk: false,
  storedBytes: 0,
  imageCount: 0,
  drills: { image: { at: 0, ok: false }, boot: { at: 0, ok: false } },
};
const image = (id: string, at: number): DiskImage => ({ id, setId: "s1", at, addedBytes: 1024, disks: [] });

const server = { set: base, images: [] as DiskImage[], setAfterImages: null as DiskSet | null, fail: "" };

vi.mock("../lib/progress", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/progress")>();
  return {
    ...actual,
    useProgress: () =>
      useSyncExternalStore(
        (w) => {
          watchers.add(w);
          return () => watchers.delete(w);
        },
        () => progress,
      ),
  };
});

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return { ...actual, listStorageLocations: vi.fn(async () => ({ ok: true, locations: [] })) };
});

vi.mock("../lib/disks", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/disks")>();
  return {
    ...actual,
    listDisks: vi.fn(async () => ({ ok: true, disks: [] })),
    listDiskSets: vi.fn(async () => ({ ok: true, sets: [server.set] })),
    listDiskImages: vi.fn(async () => {
      if (server.fail) return { ok: false, error: server.fail, images: [] };
      if (server.setAfterImages) server.set = server.setAfterImages;
      return { ok: true, images: server.images };
    }),
    getImager: vi.fn(async () => ({ ok: true, state: "ready" })),
    rescueMedia: vi.fn(async () => ({ ok: false })),
  };
});

const { DiskSetPage } = await import("./DiskSet");

function show() {
  render(
    <I18nProvider>
      <ToastProvider>
        <MemoryRouter initialEntries={["/disks/sets/s1"]}>
          <Routes>
            <Route path="/disks/sets/:id" element={<DiskSetPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </I18nProvider>,
  );
}

beforeEach(() => {
  progress = {};
  server.set = base;
  server.images = [];
  server.setAfterImages = null;
  server.fail = "";
});
afterEach(cleanup);

describe("an image set's page", () => {
  it("counts the images its list shows, though the set was read before them", async () => {
    server.images = [image("b", 1_700_000_100), image("a", 1_700_000_000)];
    server.setAfterImages = { ...base, imageCount: 2, lastImage: 1_700_000_100, lastOk: true };
    show();
    expect(await screen.findByText(/· 2 images/)).toBeTruthy();
  });

  it("shows the new image once the image run ends", async () => {
    show();
    expect(await screen.findByText(/No image yet · 0 images/)).toBeTruthy();
    const run = { phase: "backup" as const, percent: 10, active: true, lastSeen: Date.now() };
    act(() => setProgress({ "disks:system": run }));
    server.images = [image("a", 1_700_000_000)];
    server.setAfterImages = { ...base, imageCount: 1, lastImage: 1_700_000_000, lastOk: true };
    act(() => setProgress({}));
    expect(await screen.findByText(/· 1 image$/)).toBeTruthy();
    expect(await screen.findByText(/^Look inside$/)).toBeTruthy();
  });

  it("keeps the images it showed and says the list failed when a new one cannot be read", async () => {
    server.set = { ...base, imageCount: 1, lastImage: 1_700_000_000, lastOk: true };
    server.images = [image("a", 1_700_000_000)];
    show();
    expect(await screen.findByText(/^Look inside$/)).toBeTruthy();
    const run = { phase: "backup" as const, percent: 10, active: true, lastSeen: Date.now() };
    act(() => setProgress({ "disks:system": run }));
    server.fail = "repository is unreachable";
    act(() => setProgress({}));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Couldn't read the images.*repository is unreachable/);
    expect(screen.getByText(/^Look inside$/)).toBeTruthy();
    expect(screen.queryByText("No image yet")).toBeNull();
  });
});
