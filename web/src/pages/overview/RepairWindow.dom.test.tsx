// @vitest-environment jsdom
// The repair window asks before it deletes, says what is lost, and puts a
// finished repair away when it closes.
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Repair } from "../../lib/api";
import type { Repairs } from "../../lib/useRepairs";

const startRepair = vi.fn();
const stopRepair = vi.fn();

vi.mock("../../lib/api", async (original) => ({
  ...(await original<typeof import("../../lib/api")>()),
  startRepair: (...a: unknown[]) => startRepair(...a),
  stopRepair: (...a: unknown[]) => stopRepair(...a),
}));

vi.stubGlobal(
  "EventSource",
  class {
    onmessage = null;
    close() {}
  }
);
vi.stubGlobal("matchMedia", (query: string) => ({ matches: query.includes("min-width"), media: query, addEventListener: () => {}, removeEventListener: () => {} }));

import { en, useT } from "../../lib/i18n";
import { placeToRepair } from "../../lib/useRepairs";
import { RepairWindow } from "./RepairWindow";

const place = { domain: "files", source: "local", name: "" };
const onClose = vi.fn();
const reload = vi.fn().mockResolvedValue(undefined);

function repair(over: Partial<Repair> = {}): Repair {
  return { domain: "files", source: "local", place: "", stage: "read", running: true, packs: 0, snapshots: 0, shortened: 0, gone: 0, lost: [], lostMore: 0, notBackedUp: [], ...over };
}

function Host({ found }: { found: Repairs }) {
  const { t } = useT();
  return <RepairWindow place={place} found={found} t={t} onClose={onClose} />;
}

function open(...repairs: Repair[]) {
  render(
    <MemoryRouter>
      <Host found={{ repairs, damaged: [place], reload }} />
    </MemoryRouter>
  );
}

const button = (key: keyof typeof en) => screen.getByRole("button", { name: en[key] });

async function press(name: string) {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });
}

beforeEach(() => {
  startRepair.mockResolvedValue({ ok: true });
  stopRepair.mockResolvedValue({ ok: true });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it("says what it will do and starts on the button", async () => {
  open();
  expect(screen.getByText(en["repair.disk"])).toBeTruthy();
  await press(en["repair.button"]);
  expect(startRepair).toHaveBeenCalledWith("files", "local", undefined);
});

it("marks the step it is at while it works", () => {
  open(repair({ stage: "backup" }));
  const current = screen.getAllByRole("listitem").filter((li) => li.getAttribute("aria-current") === "step");
  expect(current.map((li) => li.textContent)).toEqual([expect.stringContaining(en["repair.step.backup"])]);
  expect(screen.queryByRole("button", { name: en["repair.again"] })).toBeNull();
});

it("removes damaged files only on the second press", async () => {
  open(repair({ stage: "ask-remove", running: false, packs: 3, snapshots: 1 }));
  expect(screen.getByText(/and 3 of them are damaged/)).toBeTruthy();
  expect(screen.getByText(/^1 backup can no longer be opened/)).toBeTruthy();
  await press(en["repair.remove"]);
  expect(startRepair).not.toHaveBeenCalled();
  await press(en["confirmButton.remove"]);
  expect(startRepair).toHaveBeenCalledWith("files", "local", "remove");
});

it("names the lost files and offers another backup when one failed", async () => {
  open(repair({ stage: "ask-trim", running: false, shortened: 2, gone: 1, lost: ["/docs/old.txt"], lostMore: 4, notBackedUp: ["Photos"] }));
  expect(screen.getByText("/docs/old.txt")).toBeTruthy();
  expect(screen.getByText("and 4 more")).toBeTruthy();
  expect(screen.getByText(/failed for Photos/)).toBeTruthy();
  await press(en["repair.backup"]);
  expect(startRepair).toHaveBeenCalledWith("files", "local", "backup");
});

it("goes on where a restart broke it off", async () => {
  open(repair({ running: false }));
  expect(screen.getByText(en["repair.brokenOff"])).toBeTruthy();
  await press(en["repair.again"]);
  expect(startRepair).toHaveBeenCalledWith("files", "local", "again");
});

it("puts a finished repair away when it closes", async () => {
  open(repair({ stage: "done", running: false }));
  expect(screen.getByText(en["repair.done"])).toBeTruthy();
  await act(async () => {
    fireEvent.click(button("common.close"));
  });
  expect(onClose).toHaveBeenCalledOnce();
  expect(stopRepair).toHaveBeenCalledWith("files", "local");
});

it("opens the repair a section has before another damaged place", () => {
  const away = { domain: "files", source: "offsite", name: "B2" };
  expect(placeToRepair({ repairs: [], damaged: [away, place] }, "files")).toEqual(place);
  expect(placeToRepair({ repairs: [repair({ source: "offsite", place: "B2" })], damaged: [place] }, "files")).toEqual(away);
  expect(placeToRepair({ repairs: [], damaged: [away] }, "vms")).toBeUndefined();
});
