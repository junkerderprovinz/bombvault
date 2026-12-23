// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { componentText } from "@glimstone/core";
import type { Settings } from "../../lib/api";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";
import { SettingsStoreContext, type SettingsStore } from "./settingsStore";

const api = vi.hoisted(() => ({
  getEncryption: vi.fn(),
  getSettingsCopies: vi.fn(),
  browse: vi.fn(),
}));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { SystemPage } = await import("./pages/SystemPage");

const words = componentText("en").autoBackupCard;
const save = vi.fn();
const autoSaveToggle = vi.fn();
const scheduleField = vi.fn();

const NONE = { ok: true, folder: "/config/settings-copies", files: [] };

function store(over: Partial<Settings>): SettingsStore {
  return {
    settings: {
      exportCredentials: true,
      copiesOn: true,
      copiesEveryDays: 1,
      copiesAt: "03:00",
      copiesKeep: 7,
      copiesFolder: "",
      ...over,
    },
    setSettings: vi.fn(),
    hostMountRoot: "/host/user",
    save,
    autoSaveToggle,
    scheduleField,
    debouncedSave: (_key: string, run: () => void) => run(),
    applyImportedSettings: vi.fn(),
    autoSaveField: vi.fn(),
  } as unknown as SettingsStore;
}

async function show(over: Partial<Settings> = {}) {
  renderWithProviders(
    <SettingsStoreContext.Provider value={store(over)}>
      <SystemPage />
    </SettingsStoreContext.Provider>
  );
  await act(async () => {});
}

const folder = () => screen.getByRole("textbox", { name: words.folder }) as HTMLInputElement;

async function type(value: string) {
  await act(async () => {
    fireEvent.change(folder(), { target: { value } });
  });
}

beforeEach(() => {
  api.getEncryption.mockReset().mockResolvedValue({ ok: true, exportLocked: true });
  api.getSettingsCopies.mockReset().mockResolvedValue(NONE);
  api.browse.mockReset().mockResolvedValue({ ok: true, dirs: [{ name: "backups", path: "user/backups" }] });
  save.mockReset().mockResolvedValue(true);
  autoSaveToggle.mockReset();
  scheduleField.mockReset();
});
afterEach(cleanup);

describe("the plan of the automatic backups", () => {
  it("saves each part of the plan on its own", async () => {
    await show();
    fireEvent.click(screen.getByRole("switch", { name: words.on }));
    expect(autoSaveToggle.mock.calls[0].slice(0, 2)).toEqual(["copiesOn", false]);
    fireEvent.change(screen.getByLabelText(words.everyDays), { target: { value: "3" } });
    fireEvent.change(screen.getByLabelText(words.keep), { target: { value: "14" } });
    expect(scheduleField.mock.calls).toEqual([["copiesEveryDays", 3], ["copiesKeep", 14]]);
    expect(save).not.toHaveBeenCalled();
  });

  it("shows how many copies there are and the folder a blank field stands for", async () => {
    api.getSettingsCopies.mockResolvedValue({
      ...NONE,
      files: [{ name: "bombvault-auto-20260302-030000.json", made: "2026-03-02T03:00:00Z" }],
    });
    await show();
    expect(document.querySelectorAll('[data-slot="kept"]').length).toBe(1);
    expect(folder().placeholder).toBe("/config/settings-copies");
  });

  it("says why the last copy could not be written", async () => {
    api.getSettingsCopies.mockResolvedValue({ ...NONE, failed: "no space left on device" });
    await show();
    expect(screen.getByRole("alert").textContent).toBe(
      en["settingsCopies.failed"].replace("{error}", "no space left on device")
    );
  });

  it("asks for the copies again after a save", async () => {
    await show();
    await act(async () => {
      window.dispatchEvent(new Event("bv:settings-changed"));
    });
    expect(api.getSettingsCopies).toHaveBeenCalledTimes(2);
  });
});

describe("the folder of the automatic backups", () => {
  it("keeps a refused folder in the field with the reason under it", async () => {
    save.mockImplementation(async (_patch, _state, _error, _echo, refused: (message: string) => void) => {
      refused("not writable");
      return false;
    });
    await show();
    await type("user/readonly");
    expect(save.mock.calls[0][0]).toEqual({ copiesFolder: "user/readonly" });
    expect(folder().value).toBe("user/readonly");
    expect(screen.getByText("not writable")).toBeTruthy();

    save.mockResolvedValue(true);
    save.mockImplementation(async () => true);
    await type("user/backups");
    expect(screen.queryByText("not writable")).toBeNull();
  });

  it("comes from the window that browses the server", async () => {
    await show();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: words.pick }));
    });
    const picker = within(screen.getByRole("dialog"));
    await act(async () => {
      fireEvent.click(picker.getByRole("button", { name: /backups/ }));
    });
    expect(api.browse).toHaveBeenLastCalledWith("user/backups", false);
    await act(async () => {
      fireEvent.click(picker.getByRole("button", { name: en["folder.use"] }));
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(save.mock.calls[0][0]).toEqual({ copiesFolder: "user/backups" });
  });

  it("stays as it is when the window is closed", async () => {
    await show({ copiesFolder: "user/old" });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: words.pick }));
    });
    await act(async () => {
      fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: en["common.cancel"] }));
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(save).not.toHaveBeenCalled();
    expect(folder().value).toBe("user/old");
  });
});
