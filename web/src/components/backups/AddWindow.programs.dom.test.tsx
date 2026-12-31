// @vitest-environment jsdom
// The desktop app's way from "one program" to a folder set: the choice, the
// tiles of what was found, and the form filled in for the one picked.
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ProgramFolder } from "../../lib/api";
import { en } from "../../lib/i18n";

const calls = vi.hoisted(() => ({
  created: vi.fn(async () => ({ ok: true, id: "s1" })),
  listFileSets: vi.fn(),
  getFileSetPreset: vi.fn(),
}));

vi.mock("../files/createPlacedFileSet", () => ({ createPlacedFileSet: calls.created }));
vi.mock("../../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/usePlatform")>()),
  useDesktopApp: () => true,
}));
vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  listRepos: vi.fn(async () => ({ ok: true, repos: [] })),
  browse: vi.fn(async () => ({ ok: true, dirs: [], status: "ok", truncated: false })),
  listFileSets: calls.listFileSets,
  getFileSetPreset: calls.getFileSetPreset,
}));

const { AddWindow } = await import("./AddWindow");

const firefox: ProgramFolder = {
  id: "firefox",
  name: "Firefox",
  group: "browser",
  path: "home/ada/.mozilla/firefox",
  excludes: ["firefox/*/lock", "firefox/*/cache2"],
  elsewhere: [],
  bound: false,
  closeFirst: false,
};
const chrome: ProgramFolder = {
  id: "chrome",
  name: "Google Chrome",
  group: "browser",
  path: "home/ada/.config/google-chrome",
  excludes: ["google-chrome/*/Cache"],
  elsewhere: [],
  bound: true,
  closeFirst: true,
};
const thunderbird: ProgramFolder = {
  id: "thunderbird",
  name: "Thunderbird",
  group: "mail",
  path: "home/ada/.thunderbird",
  excludes: [".thunderbird/*/lock"],
  elsewhere: ["/data/mail"],
  bound: false,
  closeFirst: false,
};

async function open(programs: ProgramFolder[] = [firefox, chrome, thunderbird]) {
  calls.getFileSetPreset.mockResolvedValue({ ok: true, offered: false, name: "", path: "", excludes: [], programs });
  await act(async () => {
    render(
      <MemoryRouter>
        <AddWindow start="choose" enabled={{ files: true }} hostMountRoot="/" hostRoot="/" onClose={() => undefined} onAdded={() => undefined} />
      </MemoryRouter>,
    );
  });
}

const choice = () => screen.getByRole<HTMLButtonElement>("button", { name: new RegExp(`^${en["backups.add.program"]}`) });
const tile = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name: new RegExp(`^${name}`) });
const press = (el: HTMLElement) => act(async () => void fireEvent.click(el));

async function create() {
  await press(screen.getByRole("button", { name: en["dest.folder.create"] }));
  return calls.created.mock.calls.at(-1)?.[0 as never] as unknown;
}

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.setItem("bv-lang", "en");
  calls.listFileSets.mockResolvedValue({ ok: true, fileSets: [] });
});
afterEach(cleanup);

describe("one program", () => {
  it("is a choice of its own that names what was found", async () => {
    await open();
    expect(choice().textContent).toContain("Firefox, Google Chrome, Thunderbird");
    expect(choice().disabled).toBe(false);
  });

  it("cannot be chosen where none was found", async () => {
    await open([]);
    expect(choice().disabled).toBe(true);
    expect(choice().textContent).toContain(en["backups.add.programNone"]);
  });

  it("shows the found programs as tiles, browsers apart from mail programs", async () => {
    await open();
    await press(choice());
    const section = (title: string) => within(screen.getByRole("heading", { name: title }).closest("section")!);
    const names = (title: string) => section(title).getAllByRole("listitem").map((li) => li.textContent);
    expect(names(en["backups.add.programs.browser"])).toEqual(["Firefox", "Google Chrome"]);
    expect(names(en["backups.add.programs.mail"])).toEqual(["Thunderbird"]);
  });

  it("holds back a program that is backed up already", async () => {
    calls.listFileSets.mockResolvedValue({ ok: true, fileSets: [{ id: "f1", name: "Firefox", path: firefox.path }] });
    await open();
    await press(choice());
    expect(screen.queryByRole("button", { name: /^Firefox/ })).toBeNull();
    expect(screen.getByText("Firefox").closest("li")!.textContent).toContain(en["backups.add.taken"]);
    expect(tile("Thunderbird")).toBeTruthy();
  });

  it("fills in the name, the folder and what to leave out", async () => {
    await open();
    await press(choice());
    await press(tile("Firefox"));
    expect(await create()).toMatchObject({ name: "Firefox", path: firefox.path, excludes: firefox.excludes });
  });

  it("goes back from the form to the tiles and from the tiles to the choice", async () => {
    await open();
    await press(choice());
    await press(tile("Google Chrome"));
    await press(screen.getByRole("button", { name: en["common.back"] }));
    await press(tile("Thunderbird"));
    expect(await create()).toMatchObject({ path: thunderbird.path, excludes: thunderbird.excludes });

    cleanup();
    await open();
    await press(choice());
    await press(screen.getByRole("button", { name: en["backups.add.other"] }));
    expect(choice()).toBeTruthy();
  });

  it("says which profiles lie in other folders", async () => {
    await open();
    await press(choice());
    await press(tile("Thunderbird"));
    const [before] = en["backups.add.programElsewhere"].split("{folders}");
    expect(screen.getByText((text) => text.startsWith(before)).textContent).toContain("/data/mail");
  });

  it("says what a backup misses, for the programs it concerns", async () => {
    const warnings = [en["backups.add.programBound"], en["backups.add.programCloseFirst"]].map((text) => text.replaceAll("{name}", "Google Chrome"));
    await open();
    await press(choice());
    await press(tile("Firefox"));
    for (const text of warnings) expect(screen.queryByText(text)).toBeNull();
    await press(screen.getByRole("button", { name: en["common.back"] }));
    await press(tile("Google Chrome"));
    for (const text of warnings) expect(screen.getByText(text)).toBeTruthy();
  });
});
