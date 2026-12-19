// @vitest-environment jsdom
/**
 * The Apps page of a phone: the list with its filters and search, a backup
 * of a selection, and the templates beside it.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

import { I18nProvider, en } from "../lib/i18n";
import type { AndroidApp, AndroidStatus, AppTemplate } from "../lib/api";

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    getSettings: vi.fn(),
    getAndroidStatus: vi.fn(),
    getAndroidWifi: vi.fn(),
    getAndroidApps: vi.fn(),
    runAndroidApps: vi.fn(),
    getAndroidTemplates: vi.fn(),
    saveAndroidTemplate: vi.fn(),
    runAndroidTemplate: vi.fn(),
    deleteAndroidTemplate: vi.fn(),
    listRepos: vi.fn(),
  };
});
vi.mock("../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

const api = await import("../lib/api");
const { AppsPage } = await import("./Apps");

const settings = { ok: true, platform: "android", settings: {} } as unknown as Awaited<ReturnType<typeof api.getSettings>>;

function status(over: Partial<AndroidStatus> = {}): AndroidStatus {
  return {
    ok: true,
    root: true,
    storageAccess: true,
    storage: "/storage/emulated/0",
    shortcuts: [],
    run: { running: false, total: 0, done: 0, fresh: 0, errors: [] },
    ...over,
  };
}

const apps: AndroidApp[] = [
  { package: "org.example.notes", label: "Notes", versionName: "2.1", system: false, lastBackup: 0, bytes: 0, parts: [] },
  { package: "org.example.mail", label: "Mail", versionName: "1.0", system: false, lastBackup: 1700000000, bytes: 2048, parts: ["apk"] },
  { package: "com.android.settings", label: "Settings", versionName: "14", system: true, lastBackup: 0, bytes: 0, parts: [] },
];

const templates: AppTemplate[] = [
  { id: "apps-only", name: "Apps only", builtin: true, select: { user: true, system: false }, parts: ["apk"], matches: 2, new: 1 },
  { id: "mine", name: "Mine", select: { user: true, system: false }, parts: ["apk", "data"], matches: 2, new: 0 },
];

function mount() {
  return render(
    <I18nProvider>
      <MemoryRouter initialEntries={["/apps"]}>
        <AppsPage />
      </MemoryRouter>
    </I18nProvider>,
  );
}

beforeEach(() => {
  localStorage.setItem("bv-platform", "android");
  vi.mocked(api.getSettings).mockResolvedValue(settings);
  vi.mocked(api.getAndroidStatus).mockResolvedValue(status());
  vi.mocked(api.getAndroidApps).mockResolvedValue({ ok: true, apps });
  vi.mocked(api.getAndroidWifi).mockResolvedValue({ ok: true, root: true, saved: 0, lastBackup: 0 });
  vi.mocked(api.runAndroidApps).mockResolvedValue({ ok: true });
  vi.mocked(api.getAndroidTemplates).mockResolvedValue({ ok: true, templates });
  vi.mocked(api.runAndroidTemplate).mockResolvedValue({ ok: true });
  vi.mocked(api.saveAndroidTemplate).mockResolvedValue({ ok: true });
  vi.mocked(api.listRepos).mockResolvedValue({ ok: true, repos: [] });
});

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.clearAllMocks();
});

describe("the apps list", () => {
  it("shows your apps first, without the system apps", async () => {
    mount();
    expect(await screen.findByText("Notes")).toBeTruthy();
    expect(screen.getByText("Mail")).toBeTruthy();
    expect(screen.queryByText("Settings")).toBeNull();
  });

  it("shows the system apps under that filter", async () => {
    mount();
    await screen.findByText("Notes");
    fireEvent.click(screen.getByRole("tab", { name: en["android.filter.system"] }));
    expect(await screen.findByText("Settings")).toBeTruthy();
    expect(screen.queryByText("Notes")).toBeNull();
  });

  it("narrows the list by the search", async () => {
    mount();
    await screen.findByText("Notes");
    fireEvent.change(screen.getByLabelText(en["android.apps.search"]), { target: { value: "mai" } });
    expect(screen.queryByText("Notes")).toBeNull();
    expect(screen.getByText("Mail")).toBeTruthy();
  });

  it("says when an app was never backed up", async () => {
    mount();
    await screen.findByText("Notes");
    expect(screen.getAllByText(new RegExp(en["android.apps.never"])).length).toBeGreaterThan(0);
  });
});

describe("backing up a selection", () => {
  it("sends the chosen apps with the chosen parts", async () => {
    mount();
    fireEvent.click(await screen.findByRole("checkbox", { name: "Notes" }));
    fireEvent.click(screen.getByRole("button", { name: en["android.apps.backUp"] }));
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("backup", ["org.example.notes"], ["apk", "data", "devdata"], false));
  });

  it("keeps the buttons off until an app is picked", async () => {
    mount();
    await screen.findByText("Notes");
    expect((screen.getByRole("button", { name: en["android.apps.backUp"] }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("takes a part out of the run", async () => {
    mount();
    fireEvent.click(await screen.findByRole("checkbox", { name: "Notes" }));
    fireEvent.click(screen.getByRole("button", { name: en["android.part.devdata"] }));
    fireEvent.click(screen.getByRole("button", { name: en["android.apps.backUp"] }));
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("backup", ["org.example.notes"], ["apk", "data"], false));
  });

  it("asks twice before it restores", async () => {
    mount();
    fireEvent.click(await screen.findByRole("checkbox", { name: "Mail" }));
    const restore = screen.getByRole("button", { name: en["android.apps.restore"] });
    fireEvent.click(restore);
    expect(api.runAndroidApps).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: en["android.apps.restoreAsk"] }));
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("restore", ["org.example.mail"], ["apk", "data", "devdata"], false));
  });
});

describe("what the phone still has to allow", () => {
  it("says what needs root and backs up only the app itself without it", async () => {
    vi.mocked(api.getAndroidStatus).mockResolvedValue(status({ root: false }));
    vi.mocked(api.runAndroidApps).mockResolvedValue({ ok: true });
    mount();
    expect(await screen.findByText(en["android.needRoot"])).toBeTruthy();
    fireEvent.click(await screen.findByRole("checkbox", { name: "Notes" }));
    for (const part of ["data", "devdata", "extdata", "media"] as const) {
      expect((screen.getByRole("button", { name: en[`android.part.${part}`] }) as HTMLButtonElement).disabled).toBe(true);
    }
    fireEvent.click(screen.getByRole("button", { name: en["android.apps.backUp"] }));
    await waitFor(() => expect(api.runAndroidApps).toHaveBeenCalledWith("backup", ["org.example.notes"], ["apk"], false));
  });

  it("keeps the buttons off when nothing but root-only parts is left", async () => {
    vi.mocked(api.getAndroidStatus).mockResolvedValue(status({ root: false }));
    mount();
    fireEvent.click(await screen.findByRole("checkbox", { name: "Notes" }));
    fireEvent.click(screen.getByRole("button", { name: en["android.part.apk"] }));
    expect((screen.getByRole("button", { name: en["android.apps.backUp"] }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("says the files are not visible yet", async () => {
    vi.mocked(api.getAndroidStatus).mockResolvedValue(status({ storageAccess: false }));
    mount();
    expect(await screen.findByText(en["android.needStorage"])).toBeTruthy();
  });

  it("shows nothing when both are in place", async () => {
    mount();
    await screen.findByText("Notes");
    expect(screen.queryByText(en["android.needRoot"])).toBeNull();
    expect(screen.queryByText(en["android.needStorage"])).toBeNull();
  });
});

describe("the templates", () => {
  async function openTemplates() {
    mount();
    await screen.findByText("Notes");
    fireEvent.click(screen.getByRole("tab", { name: en["android.templates.title"] }));
  }

  it("lists the ready template by its own name with what it fits", async () => {
    await openTemplates();
    expect(await screen.findByText(en["android.tpl.appsOnly"])).toBeTruthy();
    expect(screen.getByText(en["android.tpl.appsOnlyHint"])).toBeTruthy();
    expect(screen.getByText(/2 apps fit right now, 1 new/)).toBeTruthy();
  });

  it("runs a template", async () => {
    await openTemplates();
    const card = (await screen.findByText(en["android.tpl.appsOnly"])).closest("section, div[data-card], .glim-card") ?? document.body;
    fireEvent.click(within(card as HTMLElement).getAllByRole("button", { name: en["android.templates.run"] })[0]);
    await waitFor(() => expect(api.runAndroidTemplate).toHaveBeenCalledWith("apps-only"));
  });

  it("copies a ready template into the editor as a new one", async () => {
    await openTemplates();
    await screen.findByText(en["android.tpl.appsOnly"]);
    fireEvent.click(screen.getAllByRole("button", { name: en["android.templates.copy"] })[0]);
    const name = (await screen.findByLabelText(en["android.templates.name"])) as HTMLInputElement;
    expect(name.value).toBe("Apps only 2");
    fireEvent.click(screen.getByRole("button", { name: en["android.templates.save"] }));
    await waitFor(() => expect(api.saveAndroidTemplate).toHaveBeenCalled());
    const saved = vi.mocked(api.saveAndroidTemplate).mock.calls[0][0];
    expect(saved.id).toBe("");
    expect(saved.builtin).toBeFalsy();
    expect(saved.parts).toEqual(["apk"]);
  });

  it("offers no edit or delete for a ready template", async () => {
    await openTemplates();
    await screen.findByText(en["android.tpl.appsOnly"]);
    expect(screen.getAllByRole("button", { name: en["android.templates.edit"] })).toHaveLength(1);
  });
});
