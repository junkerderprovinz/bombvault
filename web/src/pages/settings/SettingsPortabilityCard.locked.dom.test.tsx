// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";

const api = vi.hoisted(() => ({
  exportSettings: vi.fn(),
  importSettingsPreview: vi.fn(),
  getEncryption: vi.fn(),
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

async function show(exportLocked: boolean) {
  api.getEncryption.mockResolvedValue({ ok: true, exportLocked });
  renderWithProviders(<Harness />);
  await act(async () => {});
}

const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;

beforeEach(() => {
  api.exportSettings.mockReset().mockResolvedValue(null);
});
afterEach(cleanup);

describe("the password of the sign-in", () => {
  it("locks an export without asking for one", async () => {
    await show(true);
    expect(screen.getByText(en["settingsIO.sealed"])).toBeTruthy();
    await act(async () => {
      fireEvent.click(button(en["settingsIO.exportButton"]));
    });
    expect(api.exportSettings).toHaveBeenCalledWith("");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("leaves the question to an instance without one", async () => {
    await show(false);
    expect(screen.queryByText(en["settingsIO.sealed"])).toBeNull();
    await act(async () => {
      fireEvent.click(button(en["settingsIO.exportButton"]));
    });
    expect(api.exportSettings).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});
