// @vitest-environment jsdom
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import type { BackupItem, Settings } from "../../lib/api";
import { I18nProvider, en, useT } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";

let answer: { ok: boolean; error?: string } = { ok: true };
const kit = vi.fn(() => Promise.resolve<string | null>(null));
let timeline: { ok: boolean; places: unknown[]; rows: unknown[] } = { ok: true, places: [], rows: [] };

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getSettings: () => Promise.resolve({ ok: true, settings: { configEnabled: true } }),
    putSettings: () => Promise.resolve(answer),
    getTimeline: () => Promise.resolve(timeline),
    downloadRecoveryKit: () => kit(),
  };
});
vi.mock("../../lib/useLocalName", () => ({ useLocalName: () => "Local" }));
vi.mock("../../lib/useOffsiteTargets", () => ({
  useOffsiteTargets: () => [{ name: "Backblaze B2" }],
  offsiteTargetLabel: (target: { name: string }) => target.name,
}));

const { ConfigSettingsCard } = await import("./ConfigSettingsCard");

const stored = { configEnabled: true, retentionKeepLast: 7, ownRetention: {} } as unknown as Settings;

function Harness({ item }: { item?: BackupItem }) {
  const { t } = useT();
  const [settings, setSettings] = useState(stored);
  return <ConfigSettingsCard t={t} settings={settings} setSettings={setSettings} item={item} />;
}

function show(props: { item?: BackupItem } = {}) {
  render(
    <MemoryRouter>
      <I18nProvider>
        <ToastProvider>
          <Harness {...props} />
        </ToastProvider>
      </I18nProvider>
    </MemoryRouter>
  );
  return screen.getByRole("switch", { name: en["config.enabled"] });
}

afterEach(() => {
  cleanup();
  timeline = { ok: true, places: [], rows: [] };
  kit.mockClear();
});

describe("the self-backup switch", () => {
  it("goes back after a refused save", async () => {
    answer = { ok: false, error: "refused" };
    const toggle = show();
    fireEvent.click(toggle);
    await screen.findByText("refused");
    // The shake remounts the row, so the switch is read again.
    await waitFor(() => expect(screen.getByRole("switch", { name: en["config.enabled"] }).getAttribute("aria-checked")).toBe("true"), { timeout: 5000 });
  });

  it("tells the shell after a save", async () => {
    answer = { ok: true };
    const changed = vi.fn();
    window.addEventListener("bv:settings-changed", changed);
    const toggle = show();
    fireEvent.click(toggle);
    await waitFor(() => expect(changed).toHaveBeenCalled());
    window.removeEventListener("bv:settings-changed", changed);
    expect(toggle.getAttribute("aria-checked")).toBe("false");
  });
});

const home = { place: "local", label: "Local", kind: "home", remote: false, enabled: true, appendOnly: false, state: "read" };
const nightly = (daysAgo: number) => ({
  key: `r${daysAgo}`,
  time: new Date(Date.now() - daysAgo * 86_400_000).toISOString(),
  places: [{ place: "local", snapshotIds: [`r${daysAgo}`], tags: [] }],
});

describe("the self-backup card", () => {
  it("says it backs up automatically and counts the kept backups against the rule", async () => {
    timeline = { ok: true, places: [home], rows: [nightly(1), nightly(2), nightly(3)] };
    show({ item: { lastBackup: Math.floor(Date.now() / 1000) - 3600, effectiveSchedule: { kind: "domain", spec: "0 3 * * *" } } as BackupItem });
    expect(screen.getByText(en["autoBackupCard.selfOn"])).toBeTruthy();
    expect(await screen.findByText("3 of 7 kept")).toBeTruthy();
  });

  it("names the backup that is still missing", () => {
    show({ item: { lastBackup: 0, effectiveSchedule: { kind: "none", spec: "" } } as BackupItem });
    expect(screen.getByText(en["autoBackupCard.selfNone"])).toBeTruthy();
  });

  it("lists where the backups go and how many stay", () => {
    show({
      item: { lastBackup: 0, effectiveSchedule: { kind: "none", spec: "" } } as BackupItem,
    });
    expect(screen.getByText("Local")).toBeTruthy();
    expect(screen.getByText("Backblaze B2")).toBeTruthy();
    expect(screen.getByText("7 backups")).toBeTruthy();
  });

  it("says the keep rule is the shared one when no number is set", () => {
    stored.retentionKeepLast = 0;
    show({ item: { lastBackup: 0, effectiveSchedule: { kind: "none", spec: "" } } as BackupItem });
    expect(screen.getByText(en["placement.followsDefault"])).toBeTruthy();
    stored.retentionKeepLast = 7;
  });

  it("hides the tiles while the self-backup is off", () => {
    const toggle = show();
    fireEvent.click(toggle);
    expect(screen.queryByText(en["autoBackupCard.tilePlaces"])).toBeNull();
    expect(screen.getByText(en["autoBackupCard.selfOff"])).toBeTruthy();
  });

  it("downloads the recovery kit from the protection band", () => {
    show();
    fireEvent.click(screen.getByRole("button", { name: en["recovery.download"] }));
    expect(kit).toHaveBeenCalledTimes(1);
  });
});
