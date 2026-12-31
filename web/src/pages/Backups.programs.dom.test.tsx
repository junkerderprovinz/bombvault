// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import type { BackupItem } from "../lib/api";
import { AnomalyProvider } from "../lib/useAnomalies";

let items: BackupItem[] = [];

vi.mock("../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/usePlatform")>()),
  usePlatform: () => "desktop",
  useDesktopApp: () => true,
}));
vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  listItems: () => Promise.resolve({ ok: true, items, unlisted: [] }),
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
  matches: true,
  media,
  addEventListener: () => {},
  removeEventListener: () => {},
}));

const { Backups } = await import("./Backups");

afterEach(cleanup);

function folder(name: string, program?: string): BackupItem {
  return {
    kind: "files",
    key: name,
    name,
    program,
    included: true,
    paused: false,
    effectiveSchedule: { kind: "everything", spec: "daily@03:00" },
    lastBackup: 0,
    lastRunStatus: "",
    sourceBytes: null,
    runs: [],
  };
}

async function show(...list: BackupItem[]) {
  items = list;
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

const card = (title: string) => screen.queryByRole("heading", { name: title })?.closest<HTMLElement>(".glim-notch-card");
const names = (title: string) =>
  within(card(title)!)
    .getAllByTestId("backup-row")
    .map((row) => within(row).getByRole("link").textContent);

it("lists the programs in a card of their own over the folders", async () => {
  await show(folder("Documents"), folder("Thunderbird", "thunderbird"), folder("Firefox", "firefox"));
  expect(names(en["nav.programs"])).toEqual(["Firefox", "Thunderbird"]);
  expect(names(en["nav.files"])).toEqual(["Documents"]);
  expect(card(en["nav.programs"])!.compareDocumentPosition(card(en["nav.files"])!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("shows no card without an entry", async () => {
  await show(folder("Firefox", "firefox"));
  expect(card(en["nav.programs"])).toBeTruthy();
  expect(card(en["nav.files"])).toBeUndefined();
  cleanup();
  await show(folder("Documents"));
  expect(card(en["nav.programs"])).toBeUndefined();
  expect(card(en["nav.files"])).toBeTruthy();
});

it("draws a program's row with its logo and a folder's with the folder", async () => {
  await show(folder("Documents"), folder("Firefox", "firefox"));
  expect(card(en["nav.programs"])!.querySelector("[data-logo] svg")).toBeTruthy();
  expect(card(en["nav.files"])!.querySelector("[data-logo]")).toBeNull();
});

it("draws a program without a logo of ours with its own icon, or a plain one when that fails", async () => {
  await show(folder("Obsidian", "app:obsidian"));
  const icon = card(en["nav.programs"])!.querySelector("[data-logo] img")!;
  expect(icon.getAttribute("src")).toContain("/api/files/programs/icon?id=app%3Aobsidian");
  fireEvent.error(icon);
  expect(card(en["nav.programs"])!.querySelector("[data-logo] img")).toBeNull();
  expect(card(en["nav.programs"])!.querySelector("[data-logo] svg")).toBeTruthy();
});
