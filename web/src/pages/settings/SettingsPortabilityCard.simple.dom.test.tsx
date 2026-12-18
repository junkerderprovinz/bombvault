// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { en } from "../../lib/i18n";
import { renderWithProviders } from "../../lib/placement.testsupport";

const api = vi.hoisted(() => ({ exportSettings: vi.fn(), importSettingsPreview: vi.fn() }));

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
  return <SettingsPortabilityCard t={t} applyImport={applyImport} simple />;
}

async function pick(text: string) {
  const input = document.querySelector('input[type="file"]') as HTMLInputElement;
  await act(async () => {
    fireEvent.change(input, { target: { files: [{ text: () => Promise.resolve(text) }] } });
  });
}

async function press(name: string) {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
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
    const field = () => {
      const fields = screen.getAllByLabelText(en["settingsFile.password"]);
      return fields[fields.length - 1]!;
    };
    fireEvent.change(field(), { target: { value: "wrong" } });
    await press(en["settingsFile.import"]);
    await press(en["settingsIO.confirmButton"]);
    expect(applyImport).toHaveBeenLastCalledWith(LOCKED, "wrong");

    fireEvent.change(field(), { target: { value: "correct horse" } });
    await press(en["settingsFile.import"]);
    await press(en["settingsIO.confirmButton"]);
    expect(applyImport).toHaveBeenLastCalledWith(LOCKED, "correct horse");
  });
});
