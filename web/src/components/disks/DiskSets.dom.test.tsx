// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

import { I18nProvider, en } from "../../lib/i18n";
import type { DiskSet, RescueMedia } from "../../lib/disks";

const set: DiskSet = {
  id: "s1",
  name: "Laptop",
  disks: [],
  linuxMode: "files",
  schedule: "",
  keep: {} as DiskSet["keep"],
  target: "",
  noTpm: false,
  lastImage: 0,
  lastOk: false,
  storedBytes: 0,
  imageCount: 0,
  drills: {} as DiskSet["drills"],
};

let answer: Promise<{ ok: boolean; media?: RescueMedia }> = new Promise(() => undefined);

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, listStorageLocations: vi.fn(async () => ({ ok: true, locations: [] })) };
});

vi.mock("../../lib/disks", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/disks")>();
  return {
    ...actual,
    listDisks: vi.fn(async () => ({ ok: true, disks: [] })),
    listDiskSets: vi.fn(async () => ({ ok: true, sets: [set] })),
    rescueMedia: vi.fn(() => answer),
  };
});

const { DiskSets } = await import("./DiskSets");

function show() {
  render(
    <I18nProvider>
      <MemoryRouter>
        <DiskSets firstHue={0} />
      </MemoryRouter>
    </I18nProvider>,
  );
}

afterEach(cleanup);

describe("the rescue stick card", () => {
  it("stands while the computer is still looking for sticks", async () => {
    answer = new Promise(() => undefined);
    show();
    expect(await screen.findByText(en["disks.stick.title"])).toBeTruthy();
    expect(screen.getByText(en["dashboard.checking"])).toBeTruthy();
  });

  it("stays away where the app makes no sticks", async () => {
    answer = Promise.resolve({ ok: false });
    show();
    await screen.findByText("Laptop");
    await answer;
    expect(screen.queryByText(en["disks.stick.title"])).toBeNull();
  });

  it("names a stick of the app's version as ready", async () => {
    const media: RescueMedia = {
      version: "10.8.1",
      isoBytes: 0,
      downloaded: true,
      sha256: "",
      sticks: [{ id: "3:x", model: "SanDisk", bytes: 1, where: "F:", version: "10.8.1" }],
    };
    answer = Promise.resolve({ ok: true, media });
    show();
    expect(await screen.findByText(en["disks.stick.ready"])).toBeTruthy();
  });
});
