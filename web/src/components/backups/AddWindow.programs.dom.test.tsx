// @vitest-environment jsdom
// The desktop app's way from "one program" to a folder set: the choice, the
// tiles of what was found, and the form filled in for the one picked.
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ProgramFolder } from "../../lib/api";
import { en } from "../../lib/i18n";

const calls = vi.hoisted(() => ({
  created: vi.fn(async () => ({ ok: true, id: "s1" })),
  listFileSets: vi.fn(),
  getFileSetPreset: vi.fn(),
  hostOs: "linux",
}));

vi.mock("../files/createPlacedFileSet", () => ({ createPlacedFileSet: calls.created }));
vi.mock("../../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/usePlatform")>()),
  useDesktopApp: () => true,
  useHostOs: () => calls.hostOs,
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
  tried: true,
  icon: false,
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
  tried: true,
  icon: false,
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
  tried: true,
  icon: false,
  bound: false,
  closeFirst: false,
};
const vlc: ProgramFolder = {
  id: "snap:vlc",
  name: "VLC Snap",
  group: "other",
  path: "home/ada/snap/vlc",
  excludes: ["vlc/Cache"],
  elsewhere: [],
  tried: false,
  icon: true,
  bound: false,
  closeFirst: false,
};
const git: ProgramFolder = { ...vlc, id: "app:git", name: "Git", path: "", excludes: [], icon: false };

async function open(programs: ProgramFolder[] = [firefox, chrome, thunderbird]) {
  calls.getFileSetPreset.mockResolvedValue({ ok: true, offered: false, name: "", path: "", excludes: [], programs });
  await act(async () => {
    render(
      <MemoryRouter>
        <AddWindow start="choose" enabled={{ files: true }} hostMountRoot="/" hostRoot="/" anchor={null} onClose={() => undefined} onAdded={() => undefined} />
      </MemoryRouter>,
    );
  });
}

const choice = () => screen.getByRole<HTMLButtonElement>("menuitem", { name: new RegExp(`^${en["backups.add.program"]}`) });
const tile = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name: new RegExp(`^${name}`) });
const press = (el: HTMLElement) => act(async () => void fireEvent.click(el));

const said = (key: keyof typeof en, name: string) => screen.queryByText(en[key].replaceAll("{name}", name));

/** Gives jsdom a canvas on which every icon is one colour. An icon whose ID
 *  says so cannot be read. */
function drawIcons(colour: number[]) {
  const read = vi.fn(async (url: string) =>
    url.includes("broken") ? new Response(null, { status: 404 }) : new Response(new Blob(["png"], { type: "image/png" })),
  );
  vi.stubGlobal("fetch", read);
  vi.stubGlobal("ImageData", class {});
  Object.defineProperty(HTMLImageElement.prototype, "decode", { configurable: true, value: async () => undefined });
  for (const side of ["naturalWidth", "naturalHeight"] as const) {
    vi.spyOn(HTMLImageElement.prototype, side, "get").mockReturnValue(2);
  }
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    drawImage: () => undefined,
    putImageData: () => undefined,
    getImageData: (_x: number, _y: number, w: number, h: number) => ({
      data: new Uint8ClampedArray(Array.from({ length: w * h }, () => colour).flat()),
    }),
  } as unknown as null);
  vi.spyOn(HTMLCanvasElement.prototype, "toDataURL").mockReturnValue("data:image/png;base64,lit");
  return read;
}

async function create() {
  await press(screen.getByRole("button", { name: en["dest.folder.create"] }));
  return calls.created.mock.calls.at(-1)?.[0 as never] as unknown;
}

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.setItem("bv-lang", "en");
  calls.listFileSets.mockResolvedValue({ ok: true, fileSets: [] });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("one program", () => {
  it("is a choice of its own", async () => {
    await open();
    expect(choice().disabled).toBe(false);
  });

  it("carries its two changes on the entry and on its icon", async () => {
    await open();
    const icon = choice().querySelector('[data-new="nearly-all-programs"]');
    expect(icon?.querySelector("svg")).not.toBeNull();
    expect(choice().closest('[data-new="browser-mail"]')).not.toBeNull();
  });

  it("cannot be chosen where none was found", async () => {
    await open([]);
    expect(choice().disabled).toBe(true);
    expect(choice().textContent).toContain(en["backups.add.programNone"]);
  });

  it("shows the found programs as tiles in the order of their names", async () => {
    await open([thunderbird, firefox, chrome]);
    await press(choice());
    expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["Firefox", "Google Chrome", "Thunderbird"]);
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

  it("says that nobody tried the program and has the server remember it", async () => {
    await open([firefox, { ...vlc, elsewhere: ["/home/ada/.vlcrc"] }]);
    await press(choice());
    await press(tile("VLC Snap"));
    expect(said("backups.add.programUntried", "VLC Snap")).toBeTruthy();
    expect(said("backups.add.programSet", "VLC Snap")).toBeNull();
    const [before, after] = en["backups.add.programAlso"].replaceAll("{name}", "VLC Snap").replace("{folder}", en["backups.add.folder"]).split("{folders}");
    const also = screen.getByText((text) => text.startsWith(before)).textContent;
    expect(also).toContain("/home/ada/.vlcrc");
    expect(also).toContain(after);
    expect(await create()).toMatchObject({ path: vlc.path, excludes: vlc.excludes, program: "snap:vlc" });

    await press(screen.getByRole("button", { name: en["common.back"] }));
    await press(tile("Firefox"));
    expect(said("backups.add.programUntried", "Firefox")).toBeNull();
    expect(await create()).not.toHaveProperty("program");
  });

  it("asks for the folder of a program without one", async () => {
    await open([git, { ...git, id: "app:zip", name: "7-Zip" }]);
    await press(choice());
    await press(tile("Git"));
    expect(screen.getByText(en["backups.add.programNoFolder"].replace("{name}", "Git").replace("{browse}", en["folder.browseTitle"]))).toBeTruthy();
    expect(said("backups.add.programUntried", "Git")).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>("button", { name: en["dest.folder.create"] }).disabled).toBe(true);
  });

  it.each([
    ["windows", "AppData\\Roaming", "AppData\\Local"],
    ["darwin", "Library/Application Support", "Library/Preferences"],
    ["linux", ".config", ".local/share"],
  ])("says where programs keep their folder on %s", async (os, first, second) => {
    calls.hostOs = os;
    await open([git]);
    await press(choice());
    await press(tile("Git"));
    const [before] = en["backups.add.programNoFolderHint"].split("{first}");
    const hint = screen.getByRole("img", { name: (label) => label.startsWith(before) }).getAttribute("aria-label");
    expect(hint).toContain(first);
    expect(hint).toContain(second);
  });

  it("holds back a program without a folder once a set is made for it", async () => {
    calls.listFileSets.mockResolvedValue({ ok: true, fileSets: [{ id: "f1", name: "Git", path: "home/ada/git", program: "app:git" }] });
    await open([git, vlc]);
    await press(choice());
    expect(screen.queryByRole("button", { name: /^Git/ })).toBeNull();
    expect(tile("VLC Snap")).toBeTruthy();
  });

  it("shows the program's own icon and a plain one where that cannot be read", async () => {
    await open([firefox, vlc, git]);
    await press(choice());
    const icon = tile("VLC Snap").querySelector("img")!;
    expect(icon.getAttribute("src")).toContain("/api/files/programs/icon?id=snap%3Avlc");
    expect(tile("Git").querySelector("img")).toBeNull();
    await act(async () => void fireEvent.error(icon));
    expect(tile("VLC Snap").querySelector("img")).toBeNull();
    expect(tile("VLC Snap").querySelector("svg")).toBeTruthy();
  });

  it("lights a program's tile in its icon's colour, with the logo in one ink", async () => {
    const joplin = { ...vlc, id: "app:joplin", name: "Joplin" };
    const read = drawIcons([29, 99, 237, 255]);
    await open([joplin, { ...vlc, id: "app:broken", name: "Broken" }]);
    await press(choice());
    await waitFor(() => expect(tile("Joplin").closest("li")!.style.getPropertyValue("--provider-tile")).toBe("#1D63ED"));
    expect(tile("Joplin").querySelector(".glim-mark-rest img")!.getAttribute("src")).toContain("icon?id=app%3Ajoplin");
    expect(tile("Joplin").querySelector(".glim-mark-hover img")!.getAttribute("src")).toBe("data:image/png;base64,lit");
    expect(tile("Broken").closest("li")!.style.getPropertyValue("--provider-tile")).toBe("");
    expect(tile("Broken").querySelector("img")!.getAttribute("src")).toContain("icon?id=app%3Abroken");

    cleanup();
    read.mockClear();
    await open([joplin]);
    await press(choice());
    expect(tile("Joplin").querySelector(".glim-mark-hover")).not.toBeNull();
    expect(read).not.toHaveBeenCalled();
  });

  it("finds a program by its name among many", async () => {
    await open([firefox, chrome]);
    await press(choice());
    expect(screen.queryByRole("searchbox")).toBeNull();
    cleanup();
    await open([firefox, ...Array.from({ length: 20 }, (_, i) => ({ ...vlc, id: `snap:p${i}`, path: `p${i}`, name: `Player ${i}` }))]);
    await press(choice());
    await act(async () => void fireEvent.change(screen.getByRole("searchbox"), { target: { value: "fire" } }));
    expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["Firefox"]);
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
