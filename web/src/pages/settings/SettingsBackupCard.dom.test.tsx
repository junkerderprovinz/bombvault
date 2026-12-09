// @vitest-environment jsdom
// The desktop app's settings backup: GlimStone's card, whose Export writes
// every setting to one file, locked with a password if one is typed, and whose
// Import puts such a file back after asking for its password.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { componentText } from "@glimstone/core";
import { I18nProvider, en } from "../../lib/i18n";

const api = vi.hoisted(() => ({ exportSettingsFile: vi.fn() }));
vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { SettingsBackupCard } = await import("./SettingsBackupCard");

const words = componentText("en").backupCard;
const LOCKED = "-----BEGIN AGE ENCRYPTED FILE-----\nYWdl\n-----END AGE ENCRYPTED FILE-----\n";

beforeEach(() => {
  api.exportSettingsFile.mockReset();
  URL.createObjectURL = vi.fn(() => "blob:settings");
  URL.revokeObjectURL = vi.fn();
});
afterEach(cleanup);

function renderCard(applyImport = vi.fn()) {
  render(
    <I18nProvider>
      <SettingsBackupCard applyImport={applyImport} />
    </I18nProvider>
  );
  return applyImport;
}

function windowNamed(title: string): HTMLElement {
  return screen.getByRole("dialog", { name: title });
}

async function pick(text: string) {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
  const file = new File([text], "bombvault-2026-12-09.json", { type: "application/json" });
  Object.defineProperty(file, "text", { value: () => Promise.resolve(text) });
  await act(async () => {
    fireEvent.change(input, { target: { files: [file] } });
  });
}

// The repeat field shows once the first one holds something.
function typePassword(dialog: HTMLElement, value: string) {
  const [first] = dialog.querySelectorAll<HTMLInputElement>('input[type="password"]');
  fireEvent.input(first!, { target: { value } });
  fireEvent.change(first!, { target: { value } });
  const repeat = dialog.querySelectorAll<HTMLInputElement>('input[type="password"]')[1];
  if (repeat) fireEvent.change(repeat, { target: { value } });
}

describe("SettingsBackupCard", () => {
  it("is GlimStone's settings backup card, named after BombVault", () => {
    renderCard();
    expect(screen.getByText(en["settingsIO.title"])).toBeTruthy();
    expect(document.querySelector('[data-glim="BackupCard"]')).not.toBeNull();
    expect(screen.getByRole("button", { name: words.export })).toBeTruthy();
    expect(screen.getByRole("button", { name: words.import })).toBeTruthy();
  });

  it("exports every setting, locked with the password typed twice", async () => {
    api.exportSettingsFile.mockResolvedValue(new Blob(["locked"]));
    renderCard();
    fireEvent.click(screen.getByRole("button", { name: words.export }));
    const dialog = windowNamed(words.export);
    typePassword(dialog, "correct horse");
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: words.export }));
    });
    expect(api.exportSettingsFile).toHaveBeenCalledWith("correct horse");
  });

  it("asks for the password of a locked file, and again when it does not open it", async () => {
    const applyImport = renderCard(
      vi
        .fn()
        .mockResolvedValueOnce({ ok: false, code: "import-password", error: "wrong" })
        .mockResolvedValueOnce({ ok: true, applied: true })
    );
    await pick(LOCKED);
    let dialog = windowNamed(words.import);
    expect(within(dialog).getByText(words.locked)).toBeTruthy();
    typePassword(dialog, "wrong");
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: words.import }));
    });
    expect(applyImport).toHaveBeenLastCalledWith(LOCKED, "wrong");
    dialog = await waitFor(() => windowNamed(words.import));
    expect(within(dialog).getByText(words.wrongPassword)).toBeTruthy();
    typePassword(dialog, "correct horse");
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: words.import }));
    });
    expect(applyImport).toHaveBeenLastCalledWith(LOCKED, "correct horse");
  });

  it("says in words why an import was refused", async () => {
    renderCard(vi.fn().mockResolvedValue({ ok: false, code: "import-unreadable", error: "malformed" }));
    await pick("{}");
    const dialog = windowNamed(words.import);
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: words.import }));
    });
    expect((await screen.findByRole("alert")).textContent).toBe(en["settingsIO.problem.unreadable"]);
  });

  it("sets Export and Import apart on one line and its refusal in the failure colour, as GlimStone does", () => {
    const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "..", "index.css"), "utf8");
    const rule = (selector: string) => css.split(`\n  ${selector} {`)[1]?.split("}")[0] ?? "";
    expect(rule(".glim-backup-actions")).toMatch(/display: flex;[\s\S]*gap: var\(--space-6\);/);
    expect(rule(".glim-backup-said")).toContain("color: var(--status-fail-text);");
  });
});
