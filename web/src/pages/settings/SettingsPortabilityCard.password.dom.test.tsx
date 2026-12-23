// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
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

function Harness({ applyImport }: { applyImport: () => Promise<{ ok: boolean }> }) {
  const { t } = useT();
  return <SettingsPortabilityCard t={t} applyImport={applyImport} credentials onCredentials={() => {}} {...COPIES} />;
}

const dialog = () => screen.getByRole("dialog");

function type(el: Element, value: string) {
  fireEvent.change(el, { target: { value } });
}

describe("importing a locked file", () => {
  afterEach(cleanup);

  it("asks for the password before the preview", async () => {
    api.importSettingsPreview.mockReset().mockResolvedValue({ ok: false, code: "import-password", error: "wrong" });
    renderWithProviders(<Harness applyImport={async () => ({ ok: true })} />);
    const input = document.querySelector('input[type="file"]') as HTMLInputElement;
    const locked = "-----BEGIN AGE ENCRYPTED FILE-----\nabc\n-----END AGE ENCRYPTED FILE-----";
    await act(async () => {
      fireEvent.change(input, { target: { files: [{ text: () => Promise.resolve(locked) }] } });
    });
    expect(api.importSettingsPreview).not.toHaveBeenCalled();
    type(within(dialog()).getByLabelText(en["settingsFile.password"]), "correct horse");
    await act(async () => {
      fireEvent.click(within(dialog()).getByRole("button", { name: en["settingsIO.importButton"] }));
    });
    expect(api.importSettingsPreview).toHaveBeenCalledWith(locked, "correct horse");
  });
});

describe("the preview of a file with a backup key", () => {
  afterEach(cleanup);

  async function previewWith(backupKey?: "same" | "replace") {
    api.importSettingsPreview.mockReset().mockResolvedValue({
      ok: true,
      summary: {
        schemaVersion: 1,
        exportedAt: "2026-09-18T10:00:00Z",
        appVersion: "v10.0.0",
        offsiteTargets: 0,
        namedRepos: 0,
        destinations: null,
        credentials: { present: true, cloud: true, rclone: false, notify: false, mqtt: false },
        settingsGroups: [],
        placementDefaults: null,
        copyRules: null,
        newTargets: [],
        backupKey,
      },
    });
    renderWithProviders(<Harness applyImport={async () => ({ ok: true })} />);
    const input = document.querySelector('input[type="file"]') as HTMLInputElement;
    await act(async () => {
      fireEvent.change(input, { target: { files: [{ text: () => Promise.resolve("{}") }] } });
    });
  }

  it("says that the key replaces the current one", async () => {
    await previewWith("replace");
    expect(screen.getByText(en["settingsIO.previewKeyReplace"])).toBeTruthy();
  });

  it("says that it is the key in use", async () => {
    await previewWith("same");
    expect(screen.getByText(en["settingsIO.previewKeySame"])).toBeTruthy();
  });

  it("says nothing without a key", async () => {
    await previewWith();
    expect(screen.queryByText(en["settingsIO.previewKeyReplace"])).toBeNull();
    expect(screen.queryByText(en["settingsIO.previewKeySame"])).toBeNull();
  });
});
