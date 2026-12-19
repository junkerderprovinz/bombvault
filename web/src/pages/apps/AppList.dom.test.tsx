// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";
import type { AndroidApp } from "../../lib/api";

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, getAndroidApps: vi.fn(), getAndroidVersions: vi.fn(), setAndroidLabels: vi.fn() };
});
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

const api = await import("../../lib/api");
const { AppList } = await import("./AppList");

const apps: AndroidApp[] = [
  { package: "org.example.notes", label: "Notes", versionName: "2", system: false, lastBackup: 0, bytes: 0, parts: [], labels: ["work"] },
];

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
