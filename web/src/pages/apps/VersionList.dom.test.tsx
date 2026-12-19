// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";
import type { AppVersion } from "../../lib/api";

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, getAndroidVersions: vi.fn(), patchAndroidVersion: vi.fn(), restoreAndroidVersion: vi.fn() };
});
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

const api = await import("../../lib/api");
const { VersionList } = await import("./VersionList");

const versions: AppVersion[] = [
  { id: 7, package: "a.b", part: "data", repo: "", snapshot: "s2", at: 1700000200, bytes: 2048, note: "", protected: false },
  { id: 6, package: "a.b", part: "apk", repo: "", snapshot: "s1", at: 1700000100, bytes: 1024, note: "before the update", protected: true },
];

function mount(root = true) {
  render(
    <I18nProvider>
      <VersionList pkg="a.b" root={root} running={false} onStarted={() => {}} />
    </I18nProvider>,
  );
}

describe("VersionList", () => {
  beforeEach(() => {
    vi.mocked(api.getAndroidVersions).mockResolvedValue({ ok: true, versions });
    vi.mocked(api.patchAndroidVersion).mockResolvedValue({ ok: true });
    vi.mocked(api.restoreAndroidVersion).mockResolvedValue({ ok: true });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("lists every version with its note and protect state", async () => {
    mount();
    const notes = (await screen.findAllByLabelText(en["android.versions.note"])) as HTMLInputElement[];
    expect(notes.map((n) => n.value)).toEqual(["", "before the update"]);
    const toggles = screen.getAllByRole("switch") as HTMLInputElement[];
    expect(toggles.map((x) => x.getAttribute("aria-checked"))).toEqual(["false", "true"]);
  });

  it("restores only the app part of a version without root", async () => {
    mount(false);
    const restores = (await screen.findAllByRole("button", { name: en["android.versions.restore"] })) as HTMLButtonElement[];
    expect(restores.map((b) => b.disabled)).toEqual([true, false]);
  });

  it("saves a note when the field is left", async () => {
    mount();
    const [first] = await screen.findAllByLabelText(en["android.versions.note"]);
    fireEvent.change(first, { target: { value: "stable" } });
    fireEvent.blur(first);
    await waitFor(() => expect(api.patchAndroidVersion).toHaveBeenCalledWith(7, { note: "stable" }));
  });

  it("does not save a note that did not change", async () => {
    mount();
    const [first] = await screen.findAllByLabelText(en["android.versions.note"]);
    fireEvent.blur(first);
    expect(api.patchAndroidVersion).not.toHaveBeenCalled();
  });

  it("protects a version", async () => {
    mount();
    const toggles = await screen.findAllByRole("switch");
    fireEvent.click(toggles[0]);
    await waitFor(() => expect(api.patchAndroidVersion).toHaveBeenCalledWith(7, { protected: true }));
  });

  it("restores a version after the second press", async () => {
    mount();
    const buttons = await screen.findAllByRole("button", { name: en["android.versions.restore"] });
    fireEvent.click(buttons[1]);
    fireEvent.click(await screen.findByRole("button", { name: en["android.versions.restoreAsk"] }));
    await waitFor(() => expect(api.restoreAndroidVersion).toHaveBeenCalledWith(6));
  });

  it("says so when the app has no backup", async () => {
    vi.mocked(api.getAndroidVersions).mockResolvedValue({ ok: true, versions: [] });
    mount();
    expect(await screen.findByText(en["android.versions.none"])).toBeTruthy();
  });
});

describe("VersionList with Shizuku", () => {
  const perms: AppVersion = { id: 8, package: "a.b", part: "perms", repo: "", snapshot: "s3", at: 1700000300, bytes: 64, note: "", protected: false };

  beforeEach(() => {
    vi.mocked(api.getAndroidVersions).mockResolvedValue({ ok: true, versions: [perms, ...versions] });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("restores the permissions of a version without root once Shizuku is ready", async () => {
    render(
      <I18nProvider>
        <VersionList pkg="a.b" root={false} shizuku running={false} onStarted={() => {}} />
      </I18nProvider>,
    );
    const restores = (await screen.findAllByRole("button", { name: en["android.versions.restore"] })) as HTMLButtonElement[];
    expect(restores.map((b) => b.disabled)).toEqual([false, true, false]);
  });
});
