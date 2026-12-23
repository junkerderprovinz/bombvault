// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../components/selectField.testsupport";
import type { FileSetView } from "../lib/api";
import type { TranslationKey } from "../lib/i18n";

const api = vi.hoisted(() => ({
  patchFileSet: vi.fn(async () => ({ ok: true })),
}));

vi.mock("../lib/api", async () => ({
  ...(await vi.importActual<typeof import("../lib/api")>("../lib/api")),
  ...api,
  getFileSetPreset: vi.fn(async () => ({ ok: true, offered: false, name: "", path: "", excludes: [] })),
  listRepos: vi.fn(async () => ({ ok: true, repos: [] })),
  browse: vi.fn(async () => ({ ok: true, dirs: [], status: "ok", truncated: false })),
}));

const { FileSetDialog } = await import("../components/files/FileSetDialog");
const { countText, en } = await import("../lib/i18n");

const t = ((key: TranslationKey, n?: number) => countText(en[key], "en", n)) as unknown as Parameters<typeof FileSetDialog>[0]["t"];

const MB = 1024 ** 2;
const GB = 1024 ** 3;

const videos: FileSetView = {
  id: "set1",
  name: "Videos",
  path: "videos",
  excludes: [],
  enabled: true,
  lastBackup: 0,
  pathExists: true,
} as FileSetView;

async function renderDialog(initial: FileSetView | null) {
  render(<FileSetDialog initial={initial} presetSeed={null} hostMountRoot="/host/user" t={t} onClose={() => {}} onSaved={() => {}} />);
  await act(async () => {});
}

const sizeField = () => screen.getByRole("spinbutton", { name: en["files.maxFileSize"] }) as HTMLInputElement;
const unit = () => screen.getByRole("combobox", { name: en["files.maxFileSize"] });
// The button stacks every option and hides all but the picked one.
const pickedUnit = () => unit().querySelector("[aria-hidden='false']")?.textContent;

async function save() {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: en["settings.save"] }));
  });
}

afterEach(() => {
  cleanup();
  api.patchFileSet.mockClear();
});

describe("the folder set's size limit", () => {
  it("shows a stored limit in whole gigabytes as GB", async () => {
    await renderDialog({ ...videos, maxFileSize: 2 * GB });
    expect(sizeField().value).toBe("2");
    expect(pickedUnit()).toBe("GB");
  });

  it("shows a limit that is no whole number of gigabytes in MB", async () => {
    await renderDialog({ ...videos, maxFileSize: 1536 * MB });
    expect(sizeField().value).toBe("1536");
    expect(pickedUnit()).toBe("MB");
  });

  it("saves the number and the unit as bytes", async () => {
    await renderDialog(videos);
    expect(sizeField().value).toBe("");
    fireEvent.change(sizeField(), { target: { value: "300" } });
    await save();
    expect(api.patchFileSet).toHaveBeenCalledWith("set1", expect.objectContaining({ maxFileSize: 300 * MB }));

    await pickOption(unit(), "GB");
    await save();
    expect(api.patchFileSet).toHaveBeenLastCalledWith("set1", expect.objectContaining({ maxFileSize: 300 * GB }));
  });

  it("leaves a limit it did not change out of the edit, which an older node would refuse", async () => {
    await renderDialog({ ...videos, maxFileSize: 2 * GB });
    await save();
    expect(api.patchFileSet).toHaveBeenCalledTimes(1);
    expect(api.patchFileSet.mock.calls[0][1]).not.toHaveProperty("maxFileSize");
  });

  it("drops the limit when the field is emptied", async () => {
    await renderDialog({ ...videos, maxFileSize: 300 * MB });
    fireEvent.change(sizeField(), { target: { value: "" } });
    await save();
    expect(api.patchFileSet).toHaveBeenCalledWith("set1", expect.objectContaining({ maxFileSize: 0 }));
  });
});
