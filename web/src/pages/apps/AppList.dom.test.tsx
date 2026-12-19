// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";
import type { AndroidApp } from "../../lib/api";

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, getAndroidApps: vi.fn(), getAndroidVersions: vi.fn(), setAndroidLabels: vi.fn(), runAndroidApps: vi.fn() };
});
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

const api = await import("../../lib/api");
const { AppList } = await import("./AppList");

const apps: AndroidApp[] = [
  { package: "org.example.notes", label: "Notes", versionName: "2", system: false, lastBackup: 0, bytes: 0, parts: [], labels: ["work"] },
];

async function pickNotesAndPermissions() {
  fireEvent.click(await screen.findByRole("checkbox", { name: "Notes" }));
  fireEvent.click(screen.getByRole("button", { name: en["android.part.perms"] }));
}

async function restore() {
  fireEvent.click(screen.getByRole("button", { name: en["android.apps.restore"] }));
  fireEvent.click(screen.getByRole("button", { name: en["android.apps.restoreAsk"] }));
}

describe("AppList device ID", () => {
  beforeEach(() => {
    vi.mocked(api.getAndroidApps).mockResolvedValue({ ok: true, apps });
    vi.mocked(api.runAndroidApps).mockResolvedValue({ ok: true });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("takes the device ID along by default on a rooted phone", async () => {
    render(
      <I18nProvider>
        <AppList root running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    await pickNotesAndPermissions();
    expect(screen.getByRole("switch", { name: en["android.ssaid"] }).getAttribute("aria-checked")).toBe("true");
    await restore();
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("restore", ["org.example.notes"], ["apk", "data", "devdata", "perms"], true));
  });

  it("leaves the device ID behind when the switch is turned off", async () => {
    render(
      <I18nProvider>
        <AppList root running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    await pickNotesAndPermissions();
    fireEvent.click(screen.getByRole("switch", { name: en["android.ssaid"] }));
    await restore();
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("restore", ["org.example.notes"], ["apk", "data", "devdata", "perms"], false));
  });

  it("does not offer the device ID without root", async () => {
    render(
      <I18nProvider>
        <AppList root={false} running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    await screen.findByRole("checkbox", { name: "Notes" });
    expect(screen.queryByRole("switch", { name: en["android.ssaid"] })).toBeNull();
  });

  it("restores permissions without root once Shizuku is ready, and backs up only the app", async () => {
    render(
      <I18nProvider>
        <AppList root={false} shizuku running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    await pickNotesAndPermissions();
    await restore();
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("restore", ["org.example.notes"], ["apk", "perms"], false));
    fireEvent.click(screen.getByRole("button", { name: en["android.apps.backUp"] }));
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenLastCalledWith("backup", ["org.example.notes"], ["apk"], false));
  });
});

describe("AppList details", () => {
  beforeEach(() => {
    vi.mocked(api.getAndroidApps).mockResolvedValue({ ok: true, apps });
    vi.mocked(api.getAndroidVersions).mockResolvedValue({ ok: true, versions: [] });
    vi.mocked(api.setAndroidLabels).mockResolvedValue({ ok: true });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("opens the labels and versions of one app and saves a new label", async () => {
    render(
      <I18nProvider>
        <AppList root running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    fireEvent.click(await screen.findByRole("button", { name: en["android.versions.show"] }));
    expect(await screen.findByText(en["android.versions.none"])).toBeTruthy();
    const field = screen.getByLabelText(en["android.labels.add"]);
    fireEvent.change(field, { target: { value: "Banking" } });
    fireEvent.keyDown(field, { key: "Enter" });
    await waitFor(() => expect(api.setAndroidLabels).toHaveBeenCalledWith("org.example.notes", ["work", "Banking"]));
  });
});
