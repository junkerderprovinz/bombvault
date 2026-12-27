// @vitest-environment jsdom
// The Flatpak of the desktop app reaches no disks, so its Backups page names
// the AppImage where the images of whole disks would be.
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { AnomalyProvider } from "../lib/useAnomalies";

let sandboxed = true;

vi.mock("../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/usePlatform")>()),
  usePlatform: () => "desktop",
  useDesktopApp: () => true,
  useSandboxed: () => sandboxed,
}));
vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  listItems: () => Promise.resolve({ ok: true, items: [], unlisted: [] }),
  getSettings: () => Promise.resolve({ ok: true, platform: "desktop", hostMountRoot: "/", settings: { filesEnabled: true } }),
  getAnomalies: () => Promise.resolve({ ok: true, anomalies: [] }),
  getAnomalySummary: () => Promise.resolve({ ok: true, open: { critical: 0, warning: 0, info: 0 } }),
  getAnomalyItems: () => Promise.resolve({ ok: true, items: [] }),
}));
vi.stubGlobal(
  "EventSource",
  class {
    close() {}
  }
);
vi.stubGlobal("matchMedia", (media: string) => ({
  matches: false,
  media,
  addEventListener: () => {},
  removeEventListener: () => {},
}));

const { Backups } = await import("./Backups");

afterEach(cleanup);

async function show() {
  await act(async () => {
    render(
      <I18nProvider>
        <MemoryRouter initialEntries={["/backups"]}>
          <AnomalyProvider>
            <Backups />
          </AnomalyProvider>
        </MemoryRouter>
      </I18nProvider>
    );
  });
}

it("points to the AppImage for disk images in the Flatpak", async () => {
  sandboxed = true;
  await show();
  expect(screen.queryByText(en["flatpak.disks"])).not.toBeNull();
});

it("says nothing about the AppImage in the other desktop apps", async () => {
  sandboxed = false;
  await show();
  expect(screen.queryByText(en["backups.empty"])).not.toBeNull();
  expect(screen.queryByText(en["flatpak.disks"])).toBeNull();
});
