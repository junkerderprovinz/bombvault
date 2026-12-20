// @vitest-environment jsdom
// The desktop app's card on the Pairing page: after the computer joined a
// server's group, the server may still wait for the computer's approval, and
// the card offers it.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider, en } from "../../../lib/i18n";
import { ToastProvider } from "../../../lib/toast";
import type { GroupState } from "../../../lib/api";
import { DesktopServer } from "./DesktopServer";

const SERVER = "s".repeat(40);
let group: GroupState;
const approved: string[] = [];
const refused: string[] = [];

function joinedAlone(over: Partial<GroupState> = {}): GroupState {
  return {
    ok: true,
    active: true,
    instanceId: "self",
    name: "archlinux",
    passwordSet: true,
    members: [],
    away: [],
    settling: false,
    relay: { mode: "project", url: "", projectUrl: "", connected: true, serve: false, serveUrl: "", canServe: true, fortress: false, serveClients: 0 },
    joinedAgo: 900,
    memberSeen: false,
    createdHere: false,
    waiting: [{ id: SERVER, name: "BombVault", online: true, fingerprint: "8e97 a126 97ee e6d0" }],
    selfAddress: "",
    ...over,
  };
}

vi.mock("../../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../../lib/api")>();
  return {
    ...actual,
    getGroup: () => Promise.resolve(group),
    approveMember: (id: string) => {
      approved.push(id);
      group = joinedAlone({ waiting: [], members: [{ id: SERVER, name: "BombVault", version: "v10.9.1", direct: false, relay: true, address: "" }] });
      return Promise.resolve(group);
    },
    refuseMember: (id: string) => {
      refused.push(id);
      group = joinedAlone({ waiting: [] });
      return Promise.resolve(group);
    },
  };
});

function renderCard() {
  render(
    <I18nProvider>
      <ToastProvider>
        <DesktopServer hueIndex={0} />
      </ToastProvider>
    </I18nProvider>
  );
}

afterEach(() => {
  cleanup();
  approved.length = 0;
  refused.length = 0;
});

describe("DesktopServer", () => {
  it("lets the computer approve the server that waits for it", async () => {
    group = joinedAlone();
    renderCard();
    const row = within(await screen.findByTestId("waiting"));
    expect(row.getByText("BombVault")).toBeTruthy();
    fireEvent.click(row.getByRole("button", { name: en["pairing.approve"] }));
    await screen.findByText(en["desk.plannedBy"]);
    expect(approved).toEqual([SERVER]);
  });

  it("turns the waiting server away on the second press", async () => {
    group = joinedAlone();
    renderCard();
    const row = within(await screen.findByTestId("waiting"));
    fireEvent.click(row.getByRole("button", { name: en["pairing.refuse"] }));
    expect(refused).toEqual([]);
    fireEvent.click(row.getByRole("button", { name: en["pairing.refuseAsk"] }));
    await waitFor(() => expect(screen.queryByTestId("waiting")).toBeNull());
    expect(refused).toEqual([SERVER]);
  });
});
