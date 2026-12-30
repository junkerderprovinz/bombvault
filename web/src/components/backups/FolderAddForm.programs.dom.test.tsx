// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { FileSetPresetResponse, ProgramFolder } from "../../lib/api";
import { en } from "../../lib/i18n";

const created = vi.hoisted(() => vi.fn(async () => ({ ok: true, id: "s1" })));

vi.mock("../files/createPlacedFileSet", () => ({ createPlacedFileSet: created }));
vi.mock("../../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/usePlatform")>()),
  useDesktopApp: () => true,
}));
vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  listRepos: vi.fn(async () => ({ ok: true, repos: [] })),
  browse: vi.fn(async () => ({ ok: true, dirs: [], status: "ok", truncated: false })),
}));

const { FolderAddForm } = await import("./FolderAddForm");

const firefox: ProgramFolder = {
  name: "Firefox",
  path: "home/ada/.mozilla/firefox",
  excludes: ["firefox/*/lock", "firefox/*/cache2"],
  elsewhere: [],
};
const thunderbird: ProgramFolder = {
  name: "Thunderbird",
  path: "home/ada/.thunderbird",
  excludes: [".thunderbird/*/lock"],
  elsewhere: ["/data/mail"],
};
const preset: FileSetPresetResponse = {
  ok: true,
  offered: false,
  name: "",
  path: "",
  excludes: [],
  programs: [firefox, thunderbird],
};

function renderForm(taken: string[] = []) {
  render(
    <FolderAddForm
      found={[{ name: "Pictures", path: "home/ada/Pictures" }]}
      foundUnder="home/ada"
      taken={new Set(taken)}
      preset={preset}
      hostMountRoot="/"
      hostRoot="/"
      onClose={() => undefined}
      onAdded={() => undefined}
    >
      {({ body, forward }) => (
        <>
          {body}
          {forward}
        </>
      )}
    </FolderAddForm>
  );
}

const row = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name: new RegExp(`^${name}`) });

async function create() {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: en["dest.folder.create"] }));
  });
  return created.mock.calls.at(-1)?.[0 as never] as unknown;
}

beforeEach(() => created.mockClear());
afterEach(cleanup);

describe("the programs found on this computer", () => {
  it("fill in the name, the folder and what to leave out", async () => {
    renderForm();
    expect(screen.getByText(en["backups.add.foundDesktop"])).toBeTruthy();
    fireEvent.click(row("Firefox"));
    expect(await create()).toMatchObject({ name: "Firefox", path: firefox.path, excludes: firefox.excludes });
  });

  it("take their exclusions along when another folder is chosen", async () => {
    renderForm();
    fireEvent.click(row("Firefox"));
    fireEvent.click(row("Thunderbird"));
    expect(await create()).toMatchObject({ excludes: thunderbird.excludes });
    fireEvent.click(row("Pictures"));
    expect(await create()).toMatchObject({ name: "Pictures", excludes: [] });
  });

  it("leave typed exclusions alone when a plain folder is chosen", async () => {
    renderForm();
    fireEvent.change(screen.getByRole("textbox", { name: new RegExp(en["files.excludes"]) }), { target: { value: "*.iso" } });
    fireEvent.click(row("Pictures"));
    expect(await create()).toMatchObject({ excludes: ["*.iso"] });
  });

  it("cannot be chosen again once they are backed up", () => {
    renderForm([firefox.path]);
    expect(row("Firefox").disabled).toBe(true);
    expect(row("Firefox").textContent).toContain(en["backups.add.taken"]);
    expect(row("Thunderbird").disabled).toBe(false);
  });

  it("say which of their profiles lie in other folders", () => {
    renderForm();
    const [before] = en["backups.add.programElsewhere"].split("{folders}");
    const notes = screen.getAllByText((text) => text.startsWith(before));
    expect(notes).toHaveLength(1);
    expect(notes[0].textContent).toContain("/data/mail");
  });
});
