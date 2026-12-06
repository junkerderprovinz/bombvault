// @vitest-environment jsdom
// The tray window: an unpaired computer shows the pairing code field alone,
// a code goes through once whole and the window says which home it joined,
// and a paired one leads with what holds its backup back and offers the pause.
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { I18nProvider, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type { DeskState, PauseFor } from "./api";

const UNPAIRED: DeskState = { computer: { name: "Arbeitslaptop", os: "Windows 11" }, nextAt: 0, folders: [] };
const NOW = Math.floor(Date.now() / 1000);
const PAIRED: DeskState = {
  ...UNPAIRED,
  home: { name: "tower", online: true },
  lastBackup: { at: NOW - 26 * 3600, ok: true },
  nextAt: NOW - 600,
  waiting: "battery",
  folders: [{ id: "d0c5", name: "Documents", path: "C:\\Users\\anna\\Documents", lastBackup: NOW - 26 * 3600 }],
};
const CODE = "bvnode1.eyJob21lIjoidG93ZXIiLCJrZXkiOiJhYmMifQ";

let state = UNPAIRED;
let refusal: string | null = null;
const pairs: string[] = [];
const pauses: PauseFor[] = [];

vi.mock("./api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./api")>();
  return {
    ...actual,
    deskState: () => Promise.resolve(state),
    pairDesk: (code: string) => {
      pairs.push(code);
      return Promise.resolve(refusal ? { ok: false, code: refusal } : { ok: true, state: PAIRED });
    },
    pauseDesk: (pause: PauseFor) => {
      pauses.push(pause);
      return Promise.resolve({ ok: true, state: pause === "off" ? PAIRED : { ...PAIRED, waiting: "paused", pausedUntil: 0 } });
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

afterEach(() => {
  cleanup();
  state = UNPAIRED;
  refusal = null;
  pairs.length = 0;
  pauses.length = 0;
});

describe("Desk", () => {
  it("pairs with a pasted code and says which home it joined", async () => {
    await renderDesk();
    expect(screen.getByText(en["desk.pairTitle"])).toBeTruthy();
    const field = screen.getByLabelText(en["desk.pairCode"]);
    fireEvent.change(field, { target: { value: "hello" } });
    expect(screen.getByRole("alert").textContent).toBe(en["desk.pairForm"]);

    fireEvent.change(field, { target: { value: `  ${CODE.slice(0, 20)}\n${CODE.slice(20)}  ` } });
    expect(screen.queryByRole("alert")).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["desk.connect"] }));
    });
    expect(pairs).toEqual([CODE]);
    expect(screen.getByRole("heading", { name: en["desk.connectedTo"].replace("{home}", "tower") })).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["desk.showStatus"] }));
    });
    expect(screen.getByRole("heading", { name: en["desk.state.battery"] })).toBeTruthy();
    expect(screen.getByText("Documents")).toBeTruthy();
  });

  it("says a code was replaced by a newer one", async () => {
    refusal = "pair-code-used";
    await renderDesk();
    fireEvent.change(screen.getByLabelText(en["desk.pairCode"]), { target: { value: CODE } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["desk.connect"] }));
    });
    expect(screen.getByRole("alert").textContent).toBe(en["desk.pairUsed"]);
  });

  it("pauses until resumed and resumes again", async () => {
    state = PAIRED;
    await renderDesk();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["desk.pause"] }));
    });
    await act(async () => {
      fireEvent.click(screen.getByRole("menuitem", { name: en["desk.pauseOpen"] }));
    });
    expect(pauses).toEqual(["open"]);
    expect(screen.getByRole("heading", { name: en["desk.state.paused"] })).toBeTruthy();
    expect(screen.getByText(en["desk.state.pausedOpen"])).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["desk.resume"] }));
    });
    expect(pauses).toEqual(["open", "off"]);
  });
});
