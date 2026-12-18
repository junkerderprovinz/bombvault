// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";

const api = vi.hoisted(() => ({
  exportSettings: vi.fn(),
  importSettingsPreview: vi.fn(),
  getBackupPassword: vi.fn(),
  putBackupPassword: vi.fn(),
}));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { SettingsPortabilityCard } = await import("./SettingsPortabilityCard");
const { useT } = await import("../../lib/i18n");

function Harness() {
  const { t } = useT();
  return <SettingsPortabilityCard t={t} applyImport={async () => ({ ok: true })} />;
}

async function show(locked: boolean) {
  api.getBackupPassword.mockResolvedValue({ ok: true, locked });
  renderWithProviders(<Harness />);
  await act(async () => {});
}

const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;
const field = () => screen.getAllByLabelText(en["settingsBackup.password"])[0]!;
const repeat = () => document.querySelector('input[id$="-confirm"]') as HTMLInputElement;

beforeEach(() => {
  api.exportSettings.mockReset().mockResolvedValue(null);
  api.putBackupPassword.mockReset();
});
afterEach(cleanup);

describe("a stored backup password", () => {
  it("exports at once with an empty password and asks for none", async () => {
    await show(true);
    expect(screen.getByPlaceholderText(en["settingsTransfer.storedTitle"])).toBeTruthy();
    await act(async () => {
      fireEvent.click(button(en["settingsIO.exportButton"]));
    });
    expect(api.exportSettings).toHaveBeenCalledWith("");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks twice before it removes the password", async () => {
    api.putBackupPassword.mockResolvedValue({ ok: true, locked: false });
    await show(true);
    await act(async () => {
      fireEvent.click(button(en["settingsTransfer.remove"]));
    });
    expect(api.putBackupPassword).not.toHaveBeenCalled();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["confirmButton.remove"] }));
    });
    expect(api.putBackupPassword).toHaveBeenCalledWith("");
    expect(screen.queryByPlaceholderText(en["settingsTransfer.storedTitle"])).toBeNull();
    expect(screen.queryByRole("button", { name: en["settingsTransfer.remove"] })).toBeNull();
  });

  it("replaces the password after a change typed twice", async () => {
    api.putBackupPassword.mockResolvedValue({ ok: true, locked: true });
    await show(true);
    expect(button(en["settingsTransfer.change"]).disabled).toBe(true);
    fireEvent.change(field(), { target: { value: "new words" } });
    expect(button(en["settingsTransfer.change"]).disabled).toBe(true);
    fireEvent.change(repeat(), { target: { value: "new words" } });
    await act(async () => {
      fireEvent.click(button(en["settingsTransfer.change"]));
    });
    expect(api.putBackupPassword).toHaveBeenCalledWith("new words");
  });
});

describe("no stored password", () => {
  it("keeps a typed password on the server once it is typed twice", async () => {
    api.putBackupPassword.mockResolvedValue({ ok: true, locked: true });
    await show(false);
    fireEvent.change(field(), { target: { value: "stored words" } });
    expect(button(en["settingsTransfer.keep"]).disabled).toBe(true);
    fireEvent.change(repeat(), { target: { value: "stored words" } });
    await act(async () => {
      fireEvent.click(button(en["settingsTransfer.keep"]));
    });
    expect(api.putBackupPassword).toHaveBeenCalledWith("stored words");
    expect(screen.getByPlaceholderText(en["settingsTransfer.storedTitle"])).toBeTruthy();
    expect(screen.getByRole("button", { name: en["settingsTransfer.remove"] })).toBeTruthy();
  });
});
