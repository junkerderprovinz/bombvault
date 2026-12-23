// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { Settings } from "../../lib/api";
import { I18nProvider, en, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";

const START = { flashZipExportEnabled: true, flashZipExportPath: "/backups/old", flashZipExportKeep: 0, exportEncryptEnabled: true } as Settings;
const server = { settings: START, revision: 1 };
let held: Promise<void> = Promise.resolve();
let exportLocked = false;

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getEncryption: () => Promise.resolve({ ok: true, exportLocked }),
  getSettings: () => Promise.resolve({ ok: true, settings: { ...server.settings }, revision: String(server.revision), hostMountRoot: "/host/user" }),
  putSettings: async (s: Settings, revision?: string) => {
    await held;
    if (revision !== undefined && revision !== String(server.revision)) return { ok: false, code: "settings-stale" };
    server.settings = s;
    server.revision++;
    return { ok: true, revision: String(server.revision) };
  },
}));

const { FlashZipExportCard } = await import("./FlashZipExportCard");

function Harness() {
  const { t } = useT();
  return <FlashZipExportCard t={t} hueIndex={0} />;
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  server.settings = START;
  server.revision = 1;
  held = Promise.resolve();
  exportLocked = false;
});

it("keeps a new folder when history is switched on while the folder is still being saved", async () => {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>
    );
  });
  let release: () => void = () => undefined;
  held = new Promise((resolve) => (release = resolve));
  vi.useFakeTimers();
  fireEvent.change(screen.getByDisplayValue("/backups/old"), { target: { value: "/backups/new" } });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(900);
  });
  await act(async () => {
    fireEvent.click(screen.getByRole("switch", { name: en["flash.zipExport.keepHistory"] }));
  });
  await act(async () => {
    release();
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(server.settings).toMatchObject({ flashZipExportPath: "/backups/new", flashZipExportKeep: 7 });
});

it("keeps a change made elsewhere since the card was opened", async () => {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>
    );
  });
  let release: () => void = () => undefined;
  held = new Promise((resolve) => (release = resolve));
  await act(async () => {
    fireEvent.click(screen.getByRole("switch", { name: en["flash.zipExport.keepHistory"] }));
  });
  server.settings = { ...server.settings, exportEncryptEnabled: false };
  server.revision++;
  await act(async () => release());
  expect(server.settings).toMatchObject({ exportEncryptEnabled: false, flashZipExportKeep: 7 });
});

it.each([
  { password: false, ownKeys: false, warns: true },
  { password: true, ownKeys: false, warns: false },
  { password: false, ownKeys: true, warns: false },
])("warns about a readable zip only while nothing locks it: %o", async ({ password, ownKeys, warns }) => {
  exportLocked = password;
  server.settings = { ...START, exportEncryptEnabled: ownKeys };
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </I18nProvider>
    );
  });
  expect(screen.queryByText(en["flash.zipExport.plaintextWarn"]) !== null).toBe(warns);
});
