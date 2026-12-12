// @vitest-environment jsdom
/**
 * A person who is no administrator of the computer gets no disks from the
 * disk reader, and the image set says why instead of an empty list.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return { ...actual, listStorageLocations: vi.fn(async () => ({ ok: true, locations: [] })) };
});

vi.mock("../lib/disks", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/disks")>();
  return {
    ...actual,
    listDisks: vi.fn(async () => ({ ok: false, disks: [], reason: "admins-only" })),
    listDiskSets: vi.fn(async () => ({ ok: true, sets: [] })),
    rescueMedia: vi.fn(async () => ({ ok: false })),
  };
});

const { DiskSetPage } = await import("./DiskSet");

class NoopEventSource {
  onmessage: ((ev: MessageEvent<string>) => void) | null = null;
  close() {}
}

beforeEach(() => vi.stubGlobal("EventSource", NoopEventSource));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("an image set the disk reader refuses", () => {
  it("says that only an administrator can read the disks", async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={["/disks/sets/new"]}>
            <Routes>
              <Route path="/disks/sets/:id" element={<DiskSetPage />} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    );
    expect(await screen.findByText(en["disks.refuse.adminsOnly"])).toBeTruthy();
  });
});
