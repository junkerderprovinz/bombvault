// @vitest-environment jsdom
// The tray window: the first start offers this computer alone or a server's
// twelve words, the short setup sends what it picked, a joined computer says
// which server it belongs to, and a running one offers the pause.
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { DeskSetup, DeskState, PauseFor } from "./api";

const FIRST: DeskState = { computer: { name: "Arbeitslaptop", os: "Windows 11" }, nextAt: 0, folders: [] };
const NOW = Math.floor(Date.now() / 1000);
const DOCUMENTS = { id: "d0c5", name: "Documents", path: "C:\\Users\\anna\\Documents", lastBackup: NOW - 26 * 3600 };
const MEMBER: DeskState = {
  ...FIRST,
  mode: "member",
  home: { name: "tower", online: true, plans: false },
  lastBackup: { at: NOW - 26 * 3600, ok: true },
  nextAt: NOW - 600,
  waiting: "battery",
  folders: [DOCUMENTS],
};
const ALONE: DeskState = { ...FIRST, mode: "alone", target: { name: "Backup disk (E:)", online: true }, nextAt: NOW + 3600, folders: [DOCUMENTS] };
const SETUP: DeskSetup = {
  folders: [
    { name: "Documents", path: "C:\\Users\\anna\\Documents", picked: true },
    { name: "Pictures", path: "C:\\Users\\anna\\Pictures", picked: false },
  ],
  targets: [
    { id: "disk-e", kind: "disk", name: "Backup disk (E:)", detail: "E:\\" },
    { id: "share-nas", kind: "share", name: "NAS", detail: "\\\\nas\\backup" },
  ],
  time: "12:30",
};
const PHRASE = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about";

let state = FIRST;
let refusal: string | null = null;
const joins: string[] = [];
const setups: unknown[] = [];
const pauses: PauseFor[] = [];

vi.mock("./api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api")>();
  return {
    ...actual,
    deskState: () => Promise.resolve(state),
    deskSetup: () => Promise.resolve(SETUP),
    setUpAlone: (setup: unknown) => {
      setups.push(setup);
      return Promise.resolve({ ok: true, state: ALONE });
    },
    joinServer: (phrase: string) => {
      joins.push(phrase);
      return Promise.resolve(refusal ? { ok: false, reason: refusal } : { ok: true, state: MEMBER });
    },
    pauseDesk: (pause: PauseFor) => {
      pauses.push(pause);
      return Promise.resolve({ ok: true, state: pause === "off" ? MEMBER : { ...MEMBER, waiting: "paused", pausedUntil: 0 } });
    },
  };
});

const { Desk } = await import("./Desk");

async function renderDesk() {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <Desk />
        </ToastProvider>
      </I18nProvider>,
    );
  });
}

async function click(name: string, role = "button") {
  await act(async () => {
    fireEvent.click(screen.getByRole(role, { name: new RegExp(name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")) }));
  });
}

afterEach(() => {
  cleanup();
  state = FIRST;
  refusal = null;
  joins.length = 0;
  setups.length = 0;
  pauses.length = 0;
});

describe("Desk", () => {
  it("joins a server with its twelve words and says which server it belongs to", async () => {
    await renderDesk();
    expect(screen.getByRole("heading", { name: en["desk.startTitle"] })).toBeTruthy();
    await click(en["desk.join"]);

    fireEvent.change(screen.getByLabelText(en["desk.joinLabel"]), { target: { value: PHRASE } });
    await click(en["pairing.join"]);
    expect(joins).toEqual([PHRASE]);
    expect(screen.getByRole("heading", { name: en["desk.connectedTo"].replace("{home}", "tower") })).toBeTruthy();
    expect(screen.getByRole("status").textContent).toBe(en["desk.joinedText"].replaceAll("{home}", "tower"));

    await click(en["desk.showStatus"]);
    expect(screen.getByRole("heading", { name: en["desk.state.battery"] })).toBeTruthy();
    expect(document.querySelector("[data-desk-planner]")?.getAttribute("data-desk-planner")).toBe("here");
    expect(screen.getByText("Documents")).toBeTruthy();
  });

  it("says why the server turned the words away", async () => {
    refusal = "checksum";
    await renderDesk();
    await click(en["desk.join"]);
    fireEvent.change(screen.getByLabelText(en["desk.joinLabel"]), { target: { value: PHRASE } });
    await click(en["pairing.join"]);
    expect(screen.getByRole("alert").textContent).toBe(en["pairing.errChecksum"]);
  });

  it("sets this computer up on its own with the folders, the place and the time it picked", async () => {
    await renderDesk();
    await click(en["desk.alone"]);
    expect(screen.getByText("C:\\Users\\anna\\Documents")).toBeTruthy();
    await click("Pictures", "switch");
    await click(en["nodes.next"]);
    await click("NAS", "radio");
    await click(en["nodes.next"]);
    await click(en["common.done"]);

    expect(setups).toEqual([{ folders: ["C:\\Users\\anna\\Documents", "C:\\Users\\anna\\Pictures"], target: "share-nas", time: "12:30" }]);
    expect(screen.getByRole("tablist", { name: en["desk.views"] })).toBeTruthy();
    expect(document.querySelector("[data-desk-planner]")?.getAttribute("data-desk-planner")).toBe("here");
  });

  it("pauses until resumed and resumes again", async () => {
    state = MEMBER;
    await renderDesk();
    await click(en["desk.pause"]);
    await click(en["desk.pauseOpen"], "menuitem");
    expect(pauses).toEqual(["open"]);
    expect(screen.getByRole("heading", { name: en["desk.state.paused"] })).toBeTruthy();
    expect(screen.getByText(en["desk.state.pausedOpen"])).toBeTruthy();

    await click(en["desk.resume"]);
    expect(pauses).toEqual(["open", "off"]);
  });
});
