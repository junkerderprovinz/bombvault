// @vitest-environment jsdom
// The fortress on the Pairing page, as GlimStone draws it in every app: the
// Fortress card holds the one phrase with its QR code, changes it, steps out
// for now and back in, and leaves the group, and the Fortress card below it
// joins a fortress, shows the other apps with their logos and what they may
// do, and puts giving backups back under the permission it goes with.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { fortressText, listOf, storeShowOthers } from "@glimstone/core";
import jsQR from "jsqr";
import { I18nProvider, en } from "../../../lib/i18n";
import type { FortressMember, FortressState, GroupState } from "../../../lib/api";
import { fortressApps } from "./fortressModel";
import { PhraseRow, FortressSection, type GiveBack } from "./FortressSection";

const PHRASE = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about";
const NEW_PHRASE = "zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong";
const LOGO = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciLz4=";

let view: FortressState;
const calls: string[] = [];
const toasts: string[] = [];
let opened: { ok: boolean; path?: string; code?: string } = { ok: true, path: "/fortress/open/0123abcd" };
let changed = 0;
let refuse = false;
let joinAnswer: FortressState & { code?: string } = state();

function state(over: Partial<FortressState> = {}): FortressState {
  return { ok: true, joined: true, steppedOut: false, phrase: true, defaultDevice: "Tower", passwordSet: true, members: [], permissions: [], pairedWith: [], removed: [], removedHere: false, ...over };
}

function group(over: Partial<GroupState> = {}): GroupState {
  return {
    ok: true,
    active: true,
    instanceId: "self",
    name: "cellar",
    passwordSet: true,
    members: [],
    away: [],
    settling: false,
    relay: { mode: "project", url: "", projectUrl: "wss://parleyport.halleluja.design/relay/connect", connected: true, fortress: false, serve: false, serveUrl: "", canServe: true, serveClients: 0 },
    joinedAgo: 300,
    memberSeen: true,
    createdHere: false,
    waiting: [],
    selfAddress: "",
    ownAddresses: [],
    ...over,
  };
}

const member = (over: Partial<FortressMember>): FortressMember => ({
  id: "k1",
  app: "knightloader",
  name: "KnightLoader",
  version: "2.1.0",
  device: "Bottich",
  deployment: "container",
  kind: "instance",
  online: true,
  opens: true,
  relay: false,
  ...over,
});

vi.mock("../../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../../lib/api")>();
  return {
    ...actual,
    showFortressPhrase: () => Promise.resolve(refuse ? { ok: false, error: "wrong" } : { ok: true, phrase: PHRASE }),
    showPhrase: () => {
      calls.push("group show");
      return Promise.resolve({ ok: true, phrase: PHRASE });
    },
    changeFortressPhrase: () => {
      calls.push("change");
      if (refuse) return Promise.resolve({ ok: false, error: "wrong" });
      return Promise.resolve({
        ok: true,
        phrase: NEW_PHRASE,
        left: [{ app: "firesquire", name: "FireSquire", device: "Tower" }, { app: "shiplog", name: "ShipLog", device: "Tower" }, { device: "Cellar" }],
      });
    },
    joinFortress: (phrase: string) => {
      calls.push(`join ${phrase}`);
      return Promise.resolve(joinAnswer);
    },
    leaveFortress: () => {
      calls.push("leave");
      return Promise.resolve(state({ joined: false, phrase: false }));
    },
    stepOutOfFortress: () => {
      calls.push("step out");
      return Promise.resolve(state({ steppedOut: true }));
    },
    rejoinFortress: () => {
      calls.push("rejoin");
      return Promise.resolve(state());
    },
    setFortressPermission: (p: { action: string; on: boolean }) => {
      calls.push(`permission ${p.action} ${p.on}`);
      return Promise.resolve({ ok: true });
    },
    openFortressMember: (id: string) => {
      calls.push(`open ${id}`);
      return Promise.resolve(opened);
    },
    fortressMemberStatus: (id: string, lang: string) => {
      calls.push(`status ${id} ${lang}`);
      return Promise.resolve({
        ok: true,
        report: { state: "warning", needsYou: [{ severity: "warn", text: "2 updates waiting" }], work: [], next: [] },
        log: [{ at: 1000, level: "info", text: "ShipLog updated plex" }],
      });
    },
    removeFortressMember: (id: string) => {
      calls.push(`remove ${id}`);
      view = { ...view, members: [], removed: [{ app: "firesquire", name: "FireSquire", device: "Tower" }] };
      return Promise.resolve(view);
    },
  };
});

vi.mock("../../../lib/toast", () => ({ useToast: () => ({ push: (message: string) => toasts.push(message) }) }));

function renderSection(g: GroupState = group(), giveBack?: GiveBack) {
  return render(
    <I18nProvider>
      {view.joined && <PhraseRow view={view} group={g} onChanged={() => changed++} />}
      <FortressSection view={view} apps={fortressApps(view.members, String)} group={g} giveBack={giveBack} hueStart={3} onChanged={() => changed++} />
    </I18nProvider>,
  );
}

const button = (hook: string) => document.querySelector<HTMLButtonElement>(`[data-fortress="${hook}"]`)!;

// Showing and changing the phrase want a fresh sign-in, which the shell asks for in a window of its own when the
// server wants it, so the card asks for nothing itself.
async function show() {
  await act(async () => fireEvent.click(button("show")));
}

async function leaveGroup() {
  fireEvent.click(screen.getByRole("button", { name: en["pairing.leave"] }));
  await act(async () => fireEvent.click(screen.getByRole("button", { name: new RegExp(en["fortress.groupAsk"]) })));
}

beforeEach(() => {
  localStorage.setItem("bv-lang", "en");
  storeShowOthers(true);
  view = state();
  joinAnswer = state();
  calls.length = 0;
  refuse = false;
  changed = 0;
  toasts.length = 0;
  opened = { ok: true, path: "/fortress/open/0123abcd" };
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

describe("the card of the phrase", () => {
  it("holds Show phrase and Change in one row of the phrase card, and the fortress, the group and the switch in the Fortress card", () => {
    renderSection();
    const card = document.querySelector('[data-glim="FortressPairing"]')!;
    const rows = card.querySelectorAll(".glim-field-row");
    expect(card.querySelector('[data-fortress="show"]')).toBeNull();
    expect(rows[0].textContent).toContain(fortressText("en").yourFortress);
    expect(rows[0].textContent).toContain(fortressText("en").inFortress);
    expect(within(rows[0] as HTMLElement).getByRole("button", { name: fortressText("en").leave })).toBeTruthy();
    expect(rows[1].textContent).toContain(en["fortress.groupRow"]);
    expect(within(rows[1] as HTMLElement).getByRole("button", { name: en["pairing.leave"] })).toBeTruthy();
    expect(rows[2].querySelector('[data-fortress="others"]')).toBeTruthy();
    expect([...document.querySelectorAll(".glim-field-row")[0].querySelectorAll("button")].map((b) => b.textContent)).toEqual(["Show phrase", "Change"]);
    const fortress = document.querySelector('[data-glim="Fortress"]')!;
    expect(card.compareDocumentPosition(fortress) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("leaves this instance's name, the relay and the members to cards of their own", () => {
    renderSection();
    const card = document.querySelector('[data-glim="FortressPairing"]')!;
    expect(card.querySelector("#instance-name")).toBeNull();
    expect(card.querySelector("[data-testid=members]")).toBeNull();
    expect(card.textContent).not.toContain(en["relay.lead"]);
  });

  it("shows the phrase with its QR code", async () => {
    renderSection();
    await show();
    expect(button("words").querySelectorAll("li")).toHaveLength(12);
    expect(document.querySelector('[data-fortress="qr"]')).toBeTruthy();
    expect(screen.getByText(en["pairing.qrCaption"])).toBeTruthy();
  });


  it("puts an own relay's address into the code under the words", async () => {
    renderSection(group({ relay: { ...group().relay, mode: "own", url: "wss://relay.example/relay/connect" } }));
    await show();
    const svg = document.querySelector<SVGSVGElement>('[data-fortress="qr"]')!;
    const path = svg.querySelector("path")!.getAttribute("d")!;
    const side = Number(svg.getAttribute("viewBox")!.split(" ")[2]) - 8;
    const scale = 4;
    const size = (side + 8) * scale;
    const pixels = new Uint8ClampedArray(size * size * 4).fill(255);
    for (const [, x, y, w] of path.matchAll(/M(\d+) (\d+)h(\d+)/g)) {
      for (let px = Number(x); px < Number(x) + Number(w); px++) {
        for (let dy = 0; dy < scale; dy++) {
          for (let dx = 0; dx < scale; dx++) {
            const at = ((Number(y) + 4) * scale + dy) * size + (px + 4) * scale + dx;
            pixels.fill(0, at * 4, at * 4 + 3);
          }
        }
      }
    }
    expect(jsQR(pixels, size, size)?.data).toBe(`${PHRASE}\nwss://relay.example/relay/connect`);
  });

  it("shows the group's phrase where the fortress was never opened on it", async () => {
    view = state({ joined: false, phrase: false });
    renderSection();
    await show();
    expect(calls).toEqual(["group show"]);
    expect(button("open-change")).toBeNull();
  });

  it("keeps the phrase when the server refuses the change", async () => {
    refuse = true;
    renderSection();
    fireEvent.click(button("open-change"));
    await act(async () => fireEvent.click(button("change")));
    expect(calls).toEqual(["change"]);
    expect(document.querySelector('[data-fortress="words"]')).toBeNull();
  });




  it("changes the phrase without asking where BombVault has no password", async () => {
    view = state({ passwordSet: false });
    renderSection();
    fireEvent.click(button("open-change"));
    await act(async () => fireEvent.click(button("change")));
    expect(calls).toEqual(["change"]);
    expect(button("words").textContent).toContain("wrong");
    expect(changed).toBe(1);
  });


  it("changes the phrase, names each member that missed it, and leaves", async () => {
    renderSection();
    fireEvent.click(button("open-change"));
    expect(screen.getByText(en["fortress.changeAway"])).toBeTruthy();
    await act(async () => fireEvent.click(button("change")));
    expect(button("words").textContent).toContain("wrong");
    const missed = listOf("en", ["FireSquire on Tower", "ShipLog on Tower", "Cellar"]);
    expect(screen.getByText(en["fortress.changedLeft"].replace("{devices}", missed))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));

    await leaveGroup();
    expect(calls).toEqual(["change", "leave"]);
    expect(changed).toBe(2);
  });

  it("offers neither showing nor changing a phrase BombVault does not keep", () => {
    view = state({ phrase: false });
    renderSection(group({ active: false }));
    expect(screen.getByText(en["fortress.noPhraseKept"])).toBeTruthy();
    expect(button("show")).toBeNull();
    expect(button("open-change")).toBeNull();
    expect(screen.getByRole("button", { name: en["pairing.leave"] })).toBeTruthy();
  });
});

describe("stepping out of the fortress", () => {
  const card = () => document.querySelector('[data-glim="FortressPairing"]') as HTMLElement;
  const stepOut = () => within(card()).getByRole("button", { name: fortressText("en").leave });

  it("asks on the first press and steps out on the second, keeping the group", async () => {
    renderSection();
    fireEvent.click(stepOut());
    expect(calls).toEqual([]);
    const asking = within(card()).getByRole("button", { name: new RegExp(fortressText("en").stepOutAsk) });
    await act(async () => fireEvent.click(asking));
    expect(calls).toEqual(["step out"]);
    expect(changed).toBe(1);
  });

  it("offers to rejoin and hides the other apps and the phrase change meanwhile", async () => {
    view = state({ steppedOut: true, members: [member({})] });
    renderSection();
    expect(card().textContent).toContain(fortressText("en").steppedOut);
    const fortress = document.querySelector('[data-glim="Fortress"]')!;
    expect(fortress.textContent).toContain(fortressText("en").steppedOutTitle);
    expect(document.querySelector('[data-fortress-app="knightloader"]')).toBeNull();
    expect(button("others")).toBeNull();
    expect(button("open-change")).toBeNull();
    expect(within(card()).getByRole("button", { name: en["pairing.leave"] })).toBeTruthy();
    await act(async () => fireEvent.click(card().querySelector<HTMLButtonElement>('[data-fortress="rejoin"]')!));
    expect(calls).toEqual(["rejoin"]);
    expect(changed).toBe(1);
  });

  it("rejoins from the empty place of the fortress too", async () => {
    view = state({ steppedOut: true });
    renderSection();
    const place = document.querySelector('[data-glim="Fortress"]')!;
    await act(async () => fireEvent.click(place.querySelector<HTMLButtonElement>('[data-fortress="rejoin"]')!));
    expect(calls).toEqual(["rejoin"]);
  });

  it("says so on the card when the server refuses", async () => {
    view = state({ steppedOut: true });
    renderSection();
    calls.length = 0;
    const refused = { ...state(), ok: false, error: "no fortress" };
    const api = await import("../../../lib/api");
    vi.spyOn(api, "rejoinFortress").mockResolvedValueOnce(refused);
    await act(async () => fireEvent.click(card().querySelector<HTMLButtonElement>('[data-fortress="rejoin"]')!));
    expect(within(card()).getByRole("alert").textContent).toBe("no fortress");
    expect(changed).toBe(0);
  });
});

describe("leaving the group", () => {
  it("asks on the button and leaves the group and the fortress on the second press", async () => {
    renderSection();
    fireEvent.click(screen.getByRole("button", { name: en["pairing.leave"] }));
    expect(calls).toEqual([]);
    await act(async () => fireEvent.click(screen.getByRole("button", { name: new RegExp(en["fortress.groupAsk"]) })));
    expect(calls).toEqual(["leave"]);
    expect(changed).toBe(1);
  });
});

describe("the other apps", () => {
  it("offer no filter while every permission names BombVault, since it would leave nothing out", () => {
    view = state({
      members: [member({})],
      permissions: [{ from: "bombvault", to: "knightloader", action: "backup.export", on: true }],
    });
    renderSection();
    expect(screen.queryByRole("radio", { name: /With BombVault/ })).toBeNull();
  });

  it("filter the permissions to the ones BombVault gives or takes", async () => {
    view = state({
      members: [member({}), member({ id: "s1", app: "shiplog", name: "ShipLog" })],
      permissions: [
        { from: "bombvault", to: "knightloader", action: "backup.export", on: true },
        { from: "shiplog", to: "knightloader", action: "ui.open", on: true },
      ],
    });
    renderSection();
    expect(document.querySelectorAll("[data-permission]")).toHaveLength(2);
    await act(async () => fireEvent.click(screen.getByRole("radio", { name: /With BombVault/ })));
    expect([...document.querySelectorAll("[data-permission]")].map((row) => row.getAttribute("data-permission"))).toEqual([
      "bombvault knightloader backup.export",
    ]);
  });

  it("show both apps' logos beside each permission, BombVault's own among them", () => {
    view = state({
      members: [member({ logo: LOGO })],
      permissions: [{ from: "bombvault", to: "knightloader", action: "backup.export", on: true }],
    });
    renderSection();
    const row = document.querySelector('[data-permission="bombvault knightloader backup.export"]')!;
    expect([...row.querySelectorAll("img")].map((img) => img.getAttribute("src"))).toEqual(["/logo.svg", LOGO]);
  });

  it("stand in GlimStone's app cards with their logos, and the corner holds no second Show phrase", () => {
    view = state({
      members: [member({ logo: LOGO }), member({ id: "t1", app: "tollroll", name: "TollRoll", deployment: "plugin", online: false })],
    });
    renderSection();
    const knight = document.querySelector('[data-fortress-app="knightloader"]')!;
    expect(knight.querySelector("img")?.getAttribute("src")).toBe(LOGO);
    expect(knight.textContent).toContain("Connected");
    const toll = document.querySelector('[data-fortress-app="tollroll"]')!;
    expect(toll.querySelector("img")).toBeNull();
    expect(toll.textContent).toContain("Not reachable");
    expect(document.querySelector(".glim-fortress-actions")).toBeNull();
    expect(document.querySelectorAll('[data-fortress="show"]')).toHaveLength(1);
  });

  it("show a member whose app is unknown by its device, away, with nothing to open", () => {
    view = state({ members: [member({ id: "u1", app: "", name: "", version: "", device: "Attic", deployment: "plugin", online: false })] });
    renderSection();
    const card = document.querySelector('[data-fortress-app="member:u1"]')!;
    expect(card.textContent).toContain("Attic");
    expect(card.textContent).toContain("Not reachable");
    expect(within(card as HTMLElement).queryByRole("button", { name: en["instances.open"] })).toBeNull();
  });

  it("open an app's own pages in a tab of their own, from anywhere", async () => {
    view = state({ members: [member({ relay: true })] });
    const tabs: unknown[][] = [];
    const spy = vi.spyOn(window, "open").mockImplementation((...args: unknown[]) => {
      tabs.push(args);
      return null;
    });
    renderSection();
    const foot = document.querySelector('[data-fortress-app="knightloader"]')!;
    await act(async () => fireEvent.click(within(foot).getByRole("button", { name: en["instances.open"] })));
    expect(calls).toEqual(["open k1"]);
    expect(tabs).toEqual([["/fortress/open/0123abcd", "_blank", "noopener"]]);
    spy.mockRestore();
  });

  it("say why an app did not open", async () => {
    view = state({ members: [member({})] });
    opened = { ok: false, code: "ui_no_login" };
    renderSection();
    await act(async () => fireEvent.click(screen.getByRole("button", { name: en["instances.open"] })));
    expect(toasts).toEqual([fortressText("en").openRefused.ui_no_login]);
  });

  it("ask for an update of an app that still wants a login before it opens", async () => {
    view = state({ members: [member({})] });
    opened = { ok: false, code: "ui_no_login" };
    renderSection();
    await act(async () => fireEvent.click(screen.getByRole("button", { name: en["instances.open"] })));
    expect(toasts).toEqual(["This app needs an update before you can open it from here."]);
  });

  it("show the state of an app without pages of its own, such as a plugin", async () => {
    view = state({ members: [member({ id: "s1", app: "shiplog", name: "ShipLog", deployment: "plugin", opens: false })] });
    renderSection();
    await act(async () => fireEvent.click(screen.getByRole("button", { name: en["instances.open"] })));
    expect(calls).toEqual(["status s1 en"]);
    const status = document.querySelector('[data-glim="FortressStatusWindow"]')!;
    expect(status.textContent).toContain("2 updates waiting");
    expect(status.textContent).toContain("ShipLog updated plex");
  });

  it("ask before opening one of two members that claim the same app on the same server", async () => {
    view = state({ members: [member({ host: "Bottich" }), member({ id: "k2", device: "Bottich", host: "Bottich" })] });
    renderSection();
    const card = document.querySelector('[data-fortress-app="knightloader"]')!;
    const [first] = within(card).getAllByRole("button", { name: en["instances.open"] });
    await act(async () => fireEvent.click(first));
    expect(calls).toEqual([]);
    const ask = document.querySelector('[data-glim="FortressDoubtWindow"]')!;
    expect(ask).toBeTruthy();
    await act(async () => fireEvent.click(ask.querySelector('[data-fortress="open-anyway"]')!));
    expect(calls).toEqual(["open k1"]);
  });

  it("give an app its own backup back with one switch, which also lets backups go back at all", async () => {
    view = state({
      members: [member({}), member({ id: "s1", app: "shiplog", name: "ShipLog" })],
      permissions: [
        { from: "bombvault", to: "knightloader", action: "backup.import", on: true },
        { from: "bombvault", to: "shiplog", action: "backup.import", on: false },
      ],
    });
    const flipped: boolean[] = [];
    renderSection(group(), { on: false, onChange: (on) => flipped.push(on) });
    expect(screen.queryByRole("switch", { name: en["appImport.toggle"] })).toBeNull();
    expect(screen.getAllByText(en["appImport.toggleHint"])).toHaveLength(1);
    const toggles = screen.getAllByRole("switch").filter((s) => s.closest("[data-permission]"));
    expect(toggles.map((s) => s.getAttribute("aria-checked"))).toEqual(["false", "false"]);
    await act(async () => fireEvent.click(toggles[0]));
    expect(calls).toEqual([]);
    expect(flipped).toEqual([true]);
    await act(async () => fireEvent.click(toggles[1]));
    expect(calls).toEqual(["permission backup.import true"]);
    expect(flipped).toEqual([true, true]);
  });

  it("keep backups going back while another app still may take its own", async () => {
    view = state({
      members: [member({}), member({ id: "s1", app: "shiplog", name: "ShipLog" })],
      permissions: [
        { from: "bombvault", to: "knightloader", action: "backup.import", on: true },
        { from: "bombvault", to: "shiplog", action: "backup.import", on: true },
      ],
    });
    const flipped: boolean[] = [];
    renderSection(group(), { on: true, onChange: (on) => flipped.push(on) });
    const toggles = screen.getAllByRole("switch").filter((s) => s.closest("[data-permission]"));
    await act(async () => fireEvent.click(toggles[0]));
    expect(calls).toEqual(["permission backup.import false"]);
    expect(flipped).toEqual([]);
  });
});

describe("removing another app from the fortress", () => {
  it("asks first from the app's own card, then offers the new phrase", async () => {
    view = state({ members: [member({ id: "fs1", app: "firesquire", name: "FireSquire", device: "Tower", deployment: "plugin" })] });
    renderSection();
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(screen.getByRole("dialog", { name: "Remove FireSquire on Tower?" })).toBeTruthy();
    expect(calls).toEqual([]);
    await act(async () => fireEvent.click(button("remove")));
    expect(calls).toEqual(["remove fs1"]);
    expect(changed).toBe(1);
    expect(screen.getByRole("dialog", { name: "Change the phrase now?" })).toBeTruthy();
    await act(async () => fireEvent.click(button("change")));
    expect(calls).toEqual(["remove fs1", "change"]);
    expect(button("words").textContent).toContain("wrong");
  });

  it("names who was removed until the phrase changes", () => {
    view = state({ members: [member({})], removed: [{ app: "firesquire", name: "FireSquire", device: "Tower" }] });
    renderSection();
    expect(button("removed").textContent).toContain("Removed: FireSquire on Tower. No new app can join until you change the phrase.");
  });
});

describe("outside a fortress", () => {
  beforeEach(() => {
    view = state({ joined: false, phrase: false });
  });

  it("shows only the Fortress card, with its picture and a way to enter the phrase", () => {
    renderSection(group({ active: false }));
    expect(document.querySelector('[data-glim="FortressPairing"]')).toBeNull();
    const out = document.querySelector('[data-fortress="out"]')!;
    expect(out.querySelector("img, svg")).toBeTruthy();
    expect(out.textContent).toContain(fortressText("en").outTitle);
    expect(button("open-join")).toBeTruthy();
  });

  it("says another app took this instance out, until it joins again", () => {
    view = state({ joined: false, phrase: false, removedHere: true });
    renderSection(group({ active: false }));
    expect(document.querySelector('[data-fortress="out"]')!.textContent).toContain(fortressText("en").removedHereTitle);
  });

  it("joins with the twelve words and reads the group and the fortress again", async () => {
    renderSection(group({ active: false }));
    fireEvent.click(button("open-join"));
    fireEvent.change(document.querySelector<HTMLInputElement>('[data-word="0"]')!, { target: { value: PHRASE } });
    await act(async () => fireEvent.click(button("join")));
    expect(calls).toEqual([`join ${PHRASE}`]);
    expect(changed).toBe(1);
  });

  it("says the fortress takes no new app while a member was removed there", async () => {
    joinAnswer = { ...state(), ok: false, code: "closedUntilNewPhrase" };
    renderSection(group({ active: false }));
    fireEvent.click(button("open-join"));
    fireEvent.change(document.querySelector<HTMLInputElement>('[data-word="0"]')!, { target: { value: PHRASE } });
    await act(async () => fireEvent.click(button("join")));
    expect(screen.getByRole("alert").textContent).toBe(fortressText("en").joinLocked);
    expect(changed).toBe(0);
  });

  it("asks to leave the fortress it is in before joining another", async () => {
    joinAnswer = { ...state(), ok: false, code: "inFortress" };
    renderSection(group({ active: false }));
    fireEvent.click(button("open-join"));
    fireEvent.change(document.querySelector<HTMLInputElement>('[data-word="0"]')!, { target: { value: PHRASE } });
    await act(async () => fireEvent.click(button("join")));
    expect(screen.getByRole("alert").textContent).toBe(en["fortress.inFortress"]);
  });
});

describe("after the fortress moved to a new phrase without this instance", () => {
  it("says so on the Fortress card and takes the new words from its own window", async () => {
    view = state({ phraseChanged: true });
    renderSection();
    const card = document.querySelector('[data-glim="FortressPairing"]')!;
    expect(card.querySelector('[data-fortress="moved"]')).toBeTruthy();
    fireEvent.click(button("open-new-words"));
    fireEvent.change(document.querySelector<HTMLInputElement>('[data-word="0"]')!, { target: { value: PHRASE } });
    await act(async () => fireEvent.click(button("join")));
    expect(calls).toEqual([`join ${PHRASE}`]);
  });

  it("says nothing of a new phrase while the instance is on the current one", () => {
    renderSection();
    expect(document.querySelector('[data-fortress="moved"]')).toBeNull();
  });
});
