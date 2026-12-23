// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";
import { COPIES } from "./copies.testsupport";

const api = vi.hoisted(() => ({ importSettingsPreview: vi.fn() }));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { SettingsPortabilityCard } = await import("./SettingsPortabilityCard");
const { useT } = await import("../../lib/i18n");

const LOCKED = "-----BEGIN AGE ENCRYPTED FILE-----\nabc\n-----END AGE ENCRYPTED FILE-----";

type Applied = { ok: boolean; code?: string; error?: string };

function Harness({ applyImport }: { applyImport: (text: string, password: string) => Promise<Applied> }) {
  const { t } = useT();
  return <SettingsPortabilityCard t={t} applyImport={applyImport} credentials onCredentials={() => {}} {...COPIES} simple />;
}

async function pick(text: string) {
  const input = document.querySelector('input[type="file"]') as HTMLInputElement;
  await act(async () => {
    fireEvent.change(input, { target: { files: [{ text: () => Promise.resolve(text) }] } });
  });
}

async function press(name: string) {
  await act(async () => {
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name }));
  });
}

beforeEach(() => api.importSettingsPreview.mockReset());
afterEach(cleanup);

describe("a card that applies a picked file after one question", () => {
  it("asks once and applies the file without reading a summary first", async () => {
    const applyImport = vi.fn(async () => ({ ok: true }));
    renderWithProviders(<Harness applyImport={applyImport} />);
    await pick('{"version":1}');
    expect(api.importSettingsPreview).not.toHaveBeenCalled();
    expect(screen.getByText(en["settingsIO.confirmWarning"])).toBeTruthy();
    expect(applyImport).not.toHaveBeenCalled();

    await press(en["settingsIO.confirmButton"]);
    await press(en["confirmButton.overwrite"]);

    expect(applyImport).toHaveBeenCalledWith('{"version":1}', "");
    expect(screen.getByText(en["settingsIO.importSuccess"])).toBeTruthy();
  });

  it("takes the password of a locked file and asks for it again when it does not open the file", async () => {
    const applyImport = vi
      .fn<(text: string, password: string) => Promise<Applied>>()
      .mockResolvedValueOnce({ ok: false, code: "import-password", error: "wrong" })
      .mockResolvedValueOnce({ ok: true });
    renderWithProviders(<Harness applyImport={applyImport} />);
    await pick(LOCKED);
    const field = () => within(screen.getByRole("dialog")).getByLabelText(en["settingsFile.password"]);
    fireEvent.change(field(), { target: { value: "wrong" } });
    await press(en["settingsIO.confirmButton"]);
    await press(en["confirmButton.overwrite"]);
    expect(applyImport).toHaveBeenLastCalledWith(LOCKED, "wrong");
    expect(screen.getByText(en["settingsFile.wrong"])).toBeTruthy();

    fireEvent.change(field(), { target: { value: "correct horse" } });
    await press(en["settingsIO.confirmButton"]);
    await press(en["confirmButton.overwrite"]);
    expect(applyImport).toHaveBeenLastCalledWith(LOCKED, "correct horse");
  });
});
