// @vitest-environment jsdom
// The guide to a protected folder belongs to the desktop app, which keeps its
// backups on the computer it protects. A server has no use for it.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider } from "../lib/i18n";

let desktop = true;

vi.mock("../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/usePlatform")>()),
  useDesktopApp: () => desktop,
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
