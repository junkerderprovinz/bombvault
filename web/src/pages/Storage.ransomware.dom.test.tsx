// @vitest-environment jsdom
// The guide to a protected folder belongs to the desktop app, which keeps its
// backups on the computer it protects. A server has no use for it.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";

let desktop = true;
let sandboxed = false;

vi.mock("../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/usePlatform")>()),
  useDesktopApp: () => desktop,
  useSandboxed: () => sandboxed,
}));
vi.mock("../lib/useStorageLocations", () => ({
  useStorageLocations: () => ({ locations: [], loaded: true, failed: false, retry: () => {} }),
}));
vi.mock("../lib/offsiteChoice", () => ({ useOffsiteKeptOff: () => true }));
vi.mock("../components/storage/LocationCards", () => ({ LocationCards: () => null }));
vi.mock("../components/storage/RansomwareGuide", () => ({ RansomwareGuide: () => <p>guide</p> }));

const { StoragePage } = await import("./Storage");

afterEach(cleanup);

function show() {
  render(
    <I18nProvider>
      <MemoryRouter>
        <StoragePage />
      </MemoryRouter>
    </I18nProvider>
  );
}

it("offers the guide in the desktop app", () => {
  desktop = true;
  show();
  expect(screen.queryByText("guide")).not.toBeNull();
});

it("leaves it out everywhere else", () => {
  desktop = false;
  show();
  expect(screen.queryByText("guide")).toBeNull();
});

it("points to the AppImage in the Flatpak, until dismissed", () => {
  desktop = true;
  sandboxed = true;
  show();
  expect(screen.queryByText("guide")).toBeNull();
  expect(screen.queryByText(en["flatpak.vault"])).not.toBeNull();
  fireEvent.click(screen.getByRole("button"));
  expect(screen.queryByText(en["ransom.title"])).toBeNull();
});
