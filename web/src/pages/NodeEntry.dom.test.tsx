// @vitest-environment jsdom
// The page of an entry on a node restores a container over what is there on a
// second press of the backup's button, and a folder set opens its window,
// where replacing the original asks the same way.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { NODE_ENTRY_ROUTE } from "../lib/nodeEntries";
import { ToastProvider } from "../lib/toast";

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    listNodes: vi.fn(),
    getContainer: vi.fn(),
    listSnapshots: vi.fn(),
    listFileSets: vi.fn(),
    fileSetSnapshots: vi.fn(),
    browse: vi.fn(),
    restore: vi.fn(),
    restoreFileSet: vi.fn(),
    backupNow: vi.fn(),
  };
});

const api = await import("../lib/api");
const { NodeEntryPage } = await import("./NodeEntry");

const SNAPSHOT = { id: "snap1abcdef", time: "2026-12-01T10:00:00Z", paths: [], tags: [], hostname: "vps" };

beforeEach(() => {
  localStorage.setItem("bv-lang", "en");
  vi.mocked(api.listNodes).mockResolvedValue({ ok: true, nodes: [{ id: "n1", name: "vps-falkenstein", createdAt: 1, adoptedAt: 2, online: true }] });
  vi.mocked(api.getContainer).mockResolvedValue({
    ok: true,
    container: { name: "nextcloud", image: "nextcloud:29", state: "running", ip: "", installed: true, includeInSchedule: true, lastBackup: 1 },
  } as never);
  vi.mocked(api.listSnapshots).mockResolvedValue({ ok: true, snapshots: [SNAPSHOT] } as never);
  vi.mocked(api.listFileSets).mockResolvedValue({
    ok: true,
    fileSets: [{ id: "s1", name: "Website uploads", path: "srv/uploads", excludes: [], enabled: true, lastBackup: 0, pathExists: true }],
  } as never);
  vi.mocked(api.fileSetSnapshots).mockResolvedValue({ ok: true, snapshots: [SNAPSHOT] } as never);
  vi.mocked(api.browse).mockResolvedValue({ ok: true, root: "/host/user" } as never);
  vi.mocked(api.restore).mockResolvedValue({ ok: true, started: true });
  vi.mocked(api.restoreFileSet).mockResolvedValue({ ok: true, started: true } as never);
  vi.mocked(api.backupNow).mockResolvedValue({ ok: true, started: true } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  localStorage.clear();
});

async function renderPage(path: string) {
  await act(async () => {
    render(
      <MemoryRouter initialEntries={[path]}>
        <I18nProvider>
          <ToastProvider>
            <Routes>
              <Route path={NODE_ENTRY_ROUTE} element={<NodeEntryPage />} />
            </Routes>
          </ToastProvider>
        </I18nProvider>
      </MemoryRouter>,
    );
  });
}

const press = (el: HTMLElement) => act(async () => fireEvent.click(el));

describe("a container on a node", () => {
  it("is replaced from a backup on the second press of its button", async () => {
    await renderPage("/nodes/n1/backups/container/nextcloud");
    const list = await screen.findByRole("list", { name: en["backups.title"] });
    await press(within(list).getByRole("button", { name: en["snapshots.restore"] }));
    expect(api.restore).not.toHaveBeenCalled();
    await press(within(list).getByRole("button", { name: new RegExp(en["nodes.replaceAsk"].replace("{name}", "nextcloud")) }));
    expect(api.restore).toHaveBeenCalledWith("nextcloud", SNAPSHOT.id, true);
  });
});

describe("backing up a container on a node", () => {
  it("asks once on its button that the container stops, then backs it up", async () => {
    await renderPage("/nodes/n1/backups/container/nextcloud");
    await press(await screen.findByRole("button", { name: en["containers.backupNow"] }));
    expect(api.backupNow).not.toHaveBeenCalled();
    expect(screen.getByText(en["containers.stopWarn"])).toBeTruthy();
    await press(screen.getByRole("button", { name: en["containers.stopAsk"] }));
    expect(api.backupNow).toHaveBeenCalledWith("nextcloud");

    await press(screen.getByRole("button", { name: en["containers.backupNow"] }));
    expect(api.backupNow).toHaveBeenCalledTimes(2);
  });
});

describe("a folder set on a node", () => {
  it("replaces the original from its window on a second press", async () => {
    await renderPage("/nodes/n1/backups/files/s1");
    const list = await screen.findByRole("list", { name: en["backups.title"] });
    await screen.findByText("vps-falkenstein", { exact: false });
    await press(within(list).getByRole("button", { name: en["snapshots.restore"] }));
    const window = screen.getByRole("dialog");
    await press(within(window).getByRole("button", { name: en["snapshots.restore"] }));
    expect(api.restoreFileSet).not.toHaveBeenCalled();
    await press(within(window).getByRole("button", { name: new RegExp(en["nodes.replaceAsk"].replace("{name}", "Website uploads")) }));
    expect(vi.mocked(api.restoreFileSet).mock.calls[0].slice(0, 3)).toEqual(["s1", SNAPSHOT.id, true]);
  });
});
