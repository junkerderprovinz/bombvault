// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { I18nProvider, en } from "../lib/i18n";
import { STOP_ACK_KEY } from "./BackupButton";
import { QuickSearch } from "./QuickSearch";
import { openQuickSearch } from "../lib/quickSearchOpen";
import type { BackupItem } from "../lib/api";

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return { ...actual, listItems: vi.fn(), backupNow: vi.fn(), backupVMNow: vi.fn(), backupEverythingNow: vi.fn(), restore: vi.fn() };
});

const pushed: { message: string; severity?: string }[] = [];
vi.mock("../lib/toast", () => ({
  useToast: () => ({ push: (message: string, severity?: string) => pushed.push({ message, severity }) }),
}));

const api = await import("../lib/api");
const listItems = vi.mocked(api.listItems);
const backupNow = vi.mocked(api.backupNow);
const backupEverythingNow = vi.mocked(api.backupEverythingNow);
const restore = vi.mocked(api.restore);

function item(over: Partial<BackupItem>): BackupItem {
  return { kind: "container", key: "plex", name: "plex", included: true, paused: false, lastBackup: 100, runs: [], ...over } as BackupItem;
}

function Where() {
  const { pathname, search } = useLocation();
  return <output data-testid="where">{pathname + search}</output>;
}

function renderApp() {
  return render(
    <I18nProvider>
      <MemoryRouter initialEntries={["/dashboard"]}>
        <button>opener</button>
        <QuickSearch settings={null} desktopApp={false} />
        <Where />
      </MemoryRouter>
    </I18nProvider>,
  );
}

const field = () => screen.getByRole("combobox", { name: en["quick.placeholder"] });
const type = (text: string) => fireEvent.change(field(), { target: { value: text } });
const where = () => screen.getByTestId("where").textContent;

beforeEach(() => {
  window.localStorage.setItem("bv-lang", "en");
  window.localStorage.setItem(STOP_ACK_KEY, "1");
  pushed.length = 0;
  listItems.mockResolvedValue({ ok: true, items: [item({}), item({ kind: "vm", key: "win11", name: "Windows 11" })] } as never);
  backupNow.mockResolvedValue({ ok: true } as never);
  backupEverythingNow.mockResolvedValue({ ok: true } as never);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("opening", () => {
  it("opens on Ctrl+K with the cursor in the field", () => {
    renderApp();
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    expect(screen.getByRole("dialog", { name: en["quick.title"] })).toBeTruthy();
    expect(document.activeElement).toBe(field());
  });

  it("opens on Cmd+K from inside a text field", () => {
    render(
      <I18nProvider>
        <MemoryRouter>
          <input aria-label="elsewhere" />
          <QuickSearch settings={null} desktopApp={false} />
        </MemoryRouter>
      </I18nProvider>,
    );
    const other = screen.getByLabelText("elsewhere");
    act(() => other.focus());
    expect(fireEvent.keyDown(other, { key: "k", metaKey: true })).toBe(false);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("opens when asked for by a control", () => {
    renderApp();
    act(() => openQuickSearch());
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("leaves other Ctrl combinations alone", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true, shiftKey: true });
    fireEvent.keyDown(document.body, { key: "j", ctrlKey: true });
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("keyboard", () => {
  it("closes on Escape and gives the focus back to what opened it", () => {
    renderApp();
    const opener = screen.getByText("opener");
    act(() => opener.focus());
    fireEvent.keyDown(opener, { key: "k", ctrlKey: true });
    fireEvent.keyDown(field(), { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
  });

  it("closes on Back and stays on the page", async () => {
    // jsdom steps back in the history a task later than the window closes.
    await new Promise((resolve) => setTimeout(resolve, 20));
    renderApp();
    act(() => openQuickSearch());
    await waitFor(() => expect(window.history.state?.bvLayers).toHaveLength(1));
    act(() => window.history.back());
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(where()).toBe("/dashboard");
  });

  it("keeps Tab inside the window", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    const close = screen.getByRole("button", { name: en["common.close"] });
    act(() => close.focus());
    fireEvent.keyDown(close, { key: "Tab" });
    expect(document.activeElement).toBe(field());
    fireEvent.keyDown(field(), { key: "Tab", shiftKey: true });
    expect(document.activeElement).toBe(close);
  });

  it("moves through the results with the arrow keys and wraps around", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    const options = screen.getAllByRole("option");
    expect(field().getAttribute("aria-activedescendant")).toBe(options[0].id);
    fireEvent.keyDown(field(), { key: "ArrowDown" });
    expect(field().getAttribute("aria-activedescendant")).toBe(options[1].id);
    fireEvent.keyDown(field(), { key: "ArrowUp" });
    fireEvent.keyDown(field(), { key: "ArrowUp" });
    expect(field().getAttribute("aria-activedescendant")).toBe(options[options.length - 1].id);
  });

  it("names the list and marks the chosen option for a screen reader", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    expect(screen.getByRole("listbox", { name: en["settings.search.results"] })).toBeTruthy();
    expect(screen.getAllByRole("option")[0].getAttribute("aria-selected")).toBe("true");
  });
});

describe("finding", () => {
  it("filters the pages and opens the one chosen with Enter", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("restor");
    fireEvent.keyDown(field(), { key: "Enter" });
    expect(where()).toBe("/restore");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("finds a setting from the settings index and opens its page", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type(en["settings.tab.security"]);
    fireEvent.click(screen.getAllByRole("option")[0]);
    expect(where()).toMatch(/^\/settings\/\w+/);
  });

  it("offers open, back up now and restore for an entry once the list has arrived", async () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plex");
    await screen.findByRole("option", { name: /plex: Open/ });
    const names = screen.getAllByRole("option").map((o) => o.textContent);
    expect(names).toEqual([
      expect.stringContaining("plex: Open"),
      expect.stringContaining("plex: Back up now"),
      expect.stringContaining("plex: Restore"),
    ]);
  });

  it("forgives a typo in an entry name", async () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plez");
    expect(await screen.findByRole("option", { name: /plex: Open/ })).toBeTruthy();
  });

  it("says so when nothing matches", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("qqqqzzzz");
    expect(screen.getByText(en["settings.search.noMatch"])).toBeTruthy();
  });
});

describe("running", () => {
  it("opens the entry on Enter", async () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plex open");
    await screen.findByRole("option", { name: /plex: Open/ });
    fireEvent.keyDown(field(), { key: "Enter" });
    expect(where()).toBe("/backups/container/plex");
  });

  it("starts the backup with the call of the Backups page", async () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plex back up");
    await screen.findByRole("option", { name: /plex: Back up now/ });
    fireEvent.keyDown(field(), { key: "Enter" });
    await waitFor(() => expect(backupNow).toHaveBeenCalledWith("plex"));
    expect(pushed).toEqual([]);
  });

  it("asks once in its row before a container stops for its backup, and backs up on the second Enter", async () => {
    window.localStorage.removeItem(STOP_ACK_KEY);
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plex back up");
    await screen.findByRole("option", { name: /plex: Back up now/ });
    fireEvent.keyDown(field(), { key: "Enter" });
    expect(backupNow).not.toHaveBeenCalled();
    expect(screen.getByRole("option", { name: en["containers.stopAsk"] })).toBeTruthy();
    expect(screen.getByText(en["containers.stopWarn"])).toBeTruthy();
    fireEvent.keyDown(field(), { key: "Enter" });
    await waitFor(() => expect(backupNow).toHaveBeenCalledWith("plex"));
    expect(window.localStorage.getItem(STOP_ACK_KEY)).toBe("1");
  });

  it("reports a refused backup the way the Backups page does", async () => {
    backupNow.mockResolvedValue({ ok: false, error: "disk full" } as never);
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plex back up");
    await screen.findByRole("option", { name: /plex: Back up now/ });
    fireEvent.keyDown(field(), { key: "Enter" });
    await waitFor(() => expect(pushed).toContainEqual({ message: "disk full", severity: "fail" }));
  });

  it("only opens the restore of an entry and never starts one", async () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type("plex restore");
    await screen.findByRole("option", { name: /plex: Restore/ });
    fireEvent.keyDown(field(), { key: "Enter" });
    expect(where()).toBe("/backups/container/plex?restore=newest");
    expect(restore).not.toHaveBeenCalled();
  });

  it("starts the full backup from the global action", async () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type(en["overview.pass.title"]);
    fireEvent.keyDown(field(), { key: "Enter" });
    await waitFor(() => expect(backupEverythingNow).toHaveBeenCalled());
    expect(pushed).toContainEqual({ message: en["settings.everythingStarted"], severity: "success" });
  });

  it("opens the recovery kit from the global action", () => {
    renderApp();
    fireEvent.keyDown(document.body, { key: "k", ctrlKey: true });
    type(en["quick.openKit"]);
    fireEvent.keyDown(field(), { key: "Enter" });
    expect(where()).toBe("/restore?emergency=access&way=kit");
  });
});
