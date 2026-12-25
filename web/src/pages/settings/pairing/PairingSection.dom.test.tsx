// @vitest-environment jsdom
// The Pairing page of Settings: three numbered step cards that play one
// scene, the one card of the phrase, the devices that wait, the members as
// one bar each with the switch for the other apps, the relay card with its
// three ways and the other apps with what they may do. Outside a group the
// phrase card offers two tiles, generate or enter a phrase, each opening a
// window; the entry window checks typed words against the word list as they
// arrive. In a group it holds Show phrase, Change, the name and the one way
// out, and after a minute alone it offers to enter the other instance's words
// instead.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { RouterProvider, createMemoryRouter } from "react-router-dom";
import { I18nProvider, countText, en, useT } from "../../../lib/i18n";
import type { FortressState, GroupState, MemberRoles, RelayMode, ZFSReplicaServer } from "../../../lib/api";
import { server } from "../../../components/zfs/replica/replica.testsupport";
import { memberRoles, roleRequest, roleSide } from "../../instances/instances.testsupport";
import { checkPhrase, splitPhrase } from "../../../lib/phraseWords";
import { fill, fortressText, storeShowOthers } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { ToastProvider } from "../../../lib/toast";
import { DESKTOP_QUERY } from "../../../lib/useMediaQuery";

let group: GroupState;
let fortress: FortressState;
let roles: MemberRoles[];
let servers: ZFSReplicaServer[];
const relayCalls: Array<Record<string, unknown>> = [];
// While set, a relay save waits here for the test to answer it.
let heldRelay: Array<() => void> | null = null;
const joined: string[] = [];
let joinAnswer: Record<string, unknown> = {};
let left = 0;
const decisions: string[] = [];
const removed: string[] = [];
// What each instance says it runs on, by its id, "self" for this one.
let kinds: Record<string, string> = {};
let decideFails = false;
let width = 1280;
window.matchMedia = ((query: string) => ({
  get matches() {
    return query === DESKTOP_QUERY && width >= 768;
  },
  media: query,
  addEventListener: () => {},
  removeEventListener: () => {},
})) as unknown as typeof window.matchMedia;

// The BIP39 test vector: twelve listed words that check out.
const PHRASE = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about";

function makeGroup(over: Partial<GroupState> = {}): GroupState {
  return {
    ok: true,
    active: true,
    instanceId: "self",
    name: "cellar",
    passwordSet: true,
    members: [{ id: "m1", name: "attic", version: "v9.2.0", direct: false, relay: true, address: "https://192.168.1.21:3443" }],
    away: [],
    settling: false,
    relay: {
      mode: "project",
      url: "",
      projectUrl: "wss://parleyport.halleluja.design/relay/connect",
      connected: true,
      serve: false,
      fortress: false,
      serveUrl: "",
      canServe: true,
      serveClients: 0,
    },
    joinedAgo: 300,
    memberSeen: true,
    createdHere: false,
    waiting: [],
    selfAddress: "https://192.168.1.20:3443",
    ...over,
  };
}

function fortressOf(over: Partial<FortressState> = {}): FortressState {
  return { ok: true, joined: true, steppedOut: false, phrase: true, defaultDevice: "Tower", passwordSet: true, members: [], permissions: [], pairedWith: [], removed: [], removedHere: false, ...over };
}
const noFortress = () => fortressOf({ joined: false, phrase: false });

const alone = (over: Partial<GroupState> = {}) => makeGroup({ members: [], memberSeen: false, joinedAgo: 90, ...over });
const outside = (over: Partial<GroupState> = {}) => makeGroup({ active: false, members: [], memberSeen: false, joinedAgo: 0, ...over });

vi.mock("../../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../../lib/api")>();
  return {
    ...actual,
    getGroup: () => Promise.resolve(group),
    getFortress: () => Promise.resolve(fortress),
    showFortressPhrase: () => Promise.resolve({ ok: true, phrase: PHRASE }),
    leaveFortress: () => {
      left++;
      group = outside();
      fortress = noFortress();
      return Promise.resolve(fortress);
    },
    selfAbout: () => (kinds.self ? Promise.resolve({ kind: kinds.self, system: "", version: "" }) : Promise.reject(new Error("no answer"))),
    memberAbout: (id: string) => Promise.resolve(kinds[id] ? { ok: true, kind: kinds[id] } : { ok: false, error: "no answer" }),
    listRoles: () => Promise.resolve({ ok: true, members: roles, self: { receiver: [], fetcher: [], zfs: [] } }),
    listZFSReplicaServers: () => Promise.resolve(servers),
    getZFSReplicaKey: () => Promise.resolve({ publicKey: "ssh-ed25519 AAAA bombvault" }),
    setRelay: (patch: { mode?: RelayMode; url?: string; serve?: boolean }) => {
      relayCalls.push(patch);
      const answer = { ...group, relay: { ...group.relay, ...patch } };
      group = answer;
      if (!heldRelay) return Promise.resolve(answer);
      const held = heldRelay;
      return new Promise((resolve) => held.push(() => resolve(answer)));
    },
    joinFortress: (phrase: string) => {
      joined.push(phrase);
      fortress = fortressOf();
      return Promise.resolve(fortress);
    },
    createPhrase: () => {
      group = makeGroup({ members: [], memberSeen: false, joinedAgo: 0, createdHere: true });
      fortress = fortressOf({ passwordSet: group.passwordSet });
      return Promise.resolve({ ok: true, phrase: PHRASE, group });
    },
    showPhrase: () => Promise.resolve({ ok: true, phrase: PHRASE }),
    joinGroup: (phrase: string) => {
      joined.push(phrase);
      if (joinAnswer.ok === false) return Promise.resolve(joinAnswer);
      fortress = fortressOf();
      return Promise.resolve((group = makeGroup({ members: [], memberSeen: false, joinedAgo: 0 })));
    },
    leaveGroup: () => {
      left++;
      group = outside();
      fortress = noFortress();
      return Promise.resolve(group);
    },
    approveMember: (id: string) => {
      if (decideFails) return Promise.resolve({ ok: false, error: "the relay is gone" });
      decisions.push("approve " + id);
      group = { ...group, waiting: group.waiting.filter((w) => w.id !== id) };
      return Promise.resolve(group);
    },
    removeMember: (id: string) => {
      removed.push(id);
      group = { ...group, behind: (group.behind ?? []).filter((m) => m.id !== id) };
      return Promise.resolve({ ok: true });
    },
    refuseMember: (id: string) => {
      decisions.push("refuse " + id);
      group = { ...group, waiting: group.waiting.filter((w) => w.id !== id) };
      return Promise.resolve(group);
    },
  };
});

const { PairingSection } = await import("./PairingSection");
const { pairStage } = await import("./pairStage");

function Tab() {
  const { t } = useT();
  let hue = 0;
  return (
    <PairingSection
      t={t}
      nextHue={() => hue++}
      nameRow={(name) => <div data-testid="name-row">{name}</div>}
      giveBack={{ on: false, onChange: () => {} }}
    />
  );
}

let router: ReturnType<typeof createMemoryRouter>;

const bar = (name: string) => screen.getByRole("group", { name });
const badgesOf = (name: string) => [...bar(name).querySelectorAll(".glim-badge")].map((b) => b.textContent);
const tileOf = (name: string) => bar(name).querySelector("[data-kind]")?.getAttribute("data-kind") ?? null;

async function renderTab() {
  router = createMemoryRouter(
    [
      {
        path: "/settings/:page",
        element: (
          <I18nProvider>
            <ToastProvider>
              <Tab />
            </ToastProvider>
          </I18nProvider>
        ),
      },
    ],
    { initialEntries: ["/settings/pairing"] },
  );
  await act(async () => {
    render(<RouterProvider router={router} />);
  });
}

function instanceCard(): HTMLElement {
  return document.querySelector("[data-stage]")!.closest(".glim-notch-card") as HTMLElement;
}

function stage(): string | null {
  return document.querySelector("[data-stage]")?.getAttribute("data-stage") ?? null;
}

function tile(key: "pairing.create" | "pairing.enter" | "pairing.twoTitle"): HTMLButtonElement {
  return screen.getByRole("button", { name: new RegExp(en[key].replace(/[?]/g, "\\?")) }) as HTMLButtonElement;
}

function stubClipboard(readText: () => Promise<string>) {
  Object.defineProperty(navigator, "clipboard", { value: { readText }, configurable: true });
}

function dialog(): HTMLElement {
  return screen.getByRole("dialog");
}

function pairButton(): HTMLButtonElement {
  return within(dialog()).getByRole("button", { name: en["pairing.join"] }) as HTMLButtonElement;
}

beforeEach(() => {
  group = makeGroup();
  fortress = fortressOf();
  roles = [];
  servers = [];
  relayCalls.length = 0;
  heldRelay = null;
  joined.length = 0;
  joinAnswer = {};
  left = 0;
  decisions.length = 0;
  removed.length = 0;
  kinds = {};
  decideFails = false;
  width = 1280;
  localStorage.clear();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  Reflect.deleteProperty(navigator, "clipboard");
});

describe("step cards", () => {
  it("number the three steps and name the button they refer to", async () => {
    await renderTab();
    const headings = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent ?? "");
    expect(headings.slice(0, 3)).toEqual([
      `1${en["pairing.step1Title"]}`,
      `2${en["pairing.stepOtherTitle"]}`,
      `3${en["pairing.step3Title"]}`,
    ]);
    expect(screen.getByText(en["pairing.enter"], { selector: "strong" })).not.toBeNull();
  });

  it("draw one scene over the three cards: the words and the key, the words taken in with the lock, paired", async () => {
    await renderTab();
    const pictures = [...document.querySelectorAll<SVGSVGElement>("svg[data-step]")];
    expect(pictures.map((svg) => svg.getAttribute("data-step"))).toEqual(["1", "2", "3"]);
    const texts = pictures.map((svg) => [...svg.querySelectorAll("text")].map((node) => node.textContent));
    expect(texts[0]).toEqual([]);
    expect(texts[1]).toEqual([]);
    expect(texts[2]).toEqual([en["pairing.paired"]]);
    expect(pictures[0].querySelectorAll(".glim-step-show-early")).toHaveLength(12);
    expect(pictures[0].querySelector('[data-kit="key-body"]')).not.toBeNull();
    expect(pictures[1].querySelectorAll(".glim-step-show-mid")).toHaveLength(12);
    expect(pictures[1].querySelector('[data-kit="padlock-body"]')).not.toBeNull();
    // Each instance in the third picture is a vault of the kit.
    expect(pictures[2].querySelectorAll('[data-kit="vault-door"]')).toHaveLength(2);
  });

  it("show every word of the phrase in the frame the pictures rest on", async () => {
    await renderTab();
    const words = document.querySelectorAll('svg[data-step="1"] .glim-step-show-early');
    expect(words).toHaveLength(12);
    const moments = [...words].map((word) => Number((word as SVGElement).style.getPropertyValue("--step-at")));
    expect(moments).toEqual([...moments].sort((a, b) => a - b));
    expect(moments[0]).toBeGreaterThan(0.09);
  });

  it("walk one pointer through all three, outside any card's own picture", async () => {
    await renderTab();
    const pointers = document.querySelectorAll(".glim-step-pointer");
    expect(pointers).toHaveLength(1);
    expect(pointers[0].closest("svg[data-step]")).toBeNull();
    expect(pointers[0].getAttribute("aria-hidden")).toBe("true");
  });
});

describe("the tiles outside a group", () => {
  it("offers generate and enter as tiles and opens no window before either is pressed", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    expect(tile("pairing.create").disabled).toBe(false);
    expect(tile("pairing.enter").disabled).toBe(false);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("say which relay this instance will talk to, until it is in a group", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    expect(within(instanceCard()).getByText(en["pairing.relayNote"])).toBeTruthy();
    cleanup();
    group = makeGroup();
    fortress = fortressOf();
    await renderTab();
    expect(screen.queryByText(en["pairing.relayNote"])).toBeNull();
  });

  it("say another app removed this instance, until it joins again", async () => {
    group = outside();
    fortress = fortressOf({ joined: false, phrase: false, removedHere: true });
    await renderTab();
    const notice = () => document.querySelector('[data-fortress="removed-here"]');
    expect(notice()!.textContent).toContain(fill(en["fortress.removedHere"], { app: "BombVault" }));
    expect(notice()!.closest(".glim-notch-card")).toBe(instanceCard());
    fortress = noFortress();
    cleanup();
    await renderTab();
    expect(notice()).toBeNull();
  });

  it("opens a window on Enter phrase and keeps Pair off until twelve listed words are there", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    const field = within(dialog()).getByLabelText(en["pairing.enterLabel"]);
    expect(pairButton().disabled).toBe(true);
    fireEvent.change(field, { target: { value: PHRASE.split(" ").slice(0, 7).join(" ") + " " } });
    expect(screen.getByText(en["pairing.wordCount"].replace("{n}", "7"))).not.toBeNull();
    expect(pairButton().disabled).toBe(true);
    fireEvent.change(field, { target: { value: PHRASE } });
    expect(pairButton().disabled).toBe(false);
  });

  it("names an unknown word with its place before anything is sent", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    const words = PHRASE.split(" ");
    words[6] = "unveel";
    fireEvent.change(within(dialog()).getByLabelText(en["pairing.enterLabel"]), { target: { value: words.join(" ") } });
    expect(within(dialog()).getByRole("alert").textContent).toBe(
      en["pairing.errUnknownWord"].replace("{position}", "7").replace("{word}", "unveel"),
    );
    expect(pairButton().disabled).toBe(true);
    expect(joined).toEqual([]);
  });

  it("takes a numbered list pasted with line breaks, sends the bare words and closes the window", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    const numbered = PHRASE.split(" ")
      .map((w, i) => `${i + 1}. ${w},`)
      .join("\n");
    fireEvent.change(within(dialog()).getByLabelText(en["pairing.enterLabel"]), { target: { value: numbered } });
    expect(within(dialog()).getByRole("alert").textContent).toBe("");
    await act(async () => {
      fireEvent.click(pairButton());
    });
    expect(joined).toEqual([PHRASE]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("fills the field from the clipboard with Paste", async () => {
    stubClipboard(() => Promise.resolve(PHRASE));
    group = outside();
    fortress = noFortress();
    fortress = noFortress();
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    await act(async () => {
      fireEvent.click(within(dialog()).getByRole("button", { name: en["pairing.paste"] }));
    });
    expect((within(dialog()).getByLabelText(en["pairing.enterLabel"]) as HTMLTextAreaElement).value).toBe(PHRASE);
    expect(pairButton().disabled).toBe(false);
  });

  it("says how to paste by hand when the browser keeps the clipboard", async () => {
    stubClipboard(() => Promise.reject(new Error("denied")));
    group = outside();
    fortress = noFortress();
    fortress = noFortress();
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    await act(async () => {
      fireEvent.click(within(dialog()).getByRole("button", { name: en["pairing.paste"] }));
    });
    expect(within(dialog()).getByRole("alert").textContent).toBe(en["pairing.pasteRefused"]);
  });

  it("says the words do not fit together when the server finds the checksum wrong", async () => {
    group = outside();
    fortress = noFortress();
    joinAnswer = { ok: false, reason: "checksum" };
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    fireEvent.change(within(dialog()).getByLabelText(en["pairing.enterLabel"]), { target: { value: PHRASE } });
    await act(async () => {
      fireEvent.click(pairButton());
    });
    expect(within(dialog()).getByRole("alert").textContent).toBe(en["pairing.errChecksum"]);
  });

  it("says the group takes no new app when a member was removed there", async () => {
    group = outside();
    fortress = noFortress();
    joinAnswer = { ok: false, code: "closedUntilNewPhrase" };
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    fireEvent.change(within(dialog()).getByLabelText(en["pairing.enterLabel"]), { target: { value: PHRASE } });
    await act(async () => {
      fireEvent.click(pairButton());
    });
    expect(within(dialog()).getByRole("alert").textContent).toBe(en["fortress.joinLocked"]);
  });

  it("closes the window with Escape", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    fireEvent.click(tile("pairing.enter"));
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows the words in a window, then the next step and a new-group badge", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    await act(async () => {
      fireEvent.click(tile("pairing.create"));
    });
    expect(within(dialog()).getAllByRole("listitem").some((li) => li.textContent === "12about")).toBe(true);
    expect(within(dialog()).getByRole("button", { name: en["common.copy"] })).not.toBeNull();
    fireEvent.click(within(dialog()).getByRole("button", { name: en["common.close"] }));
    expect(stage()).toBe("new");
    expect(screen.getByText(en["pairing.stateNew"])).not.toBeNull();
    expect(screen.getByText(en["pairing.nextTitle"])).not.toBeNull();
    expect(screen.getByText(en["pairing.waitNext"])).not.toBeNull();
  });

  it("leaves the empty group and opens the entry window when the phrase already exists elsewhere", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    await act(async () => {
      fireEvent.click(tile("pairing.create"));
    });
    fireEvent.click(within(dialog()).getByRole("button", { name: en["common.close"] }));
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["pairing.notFirstButton"] }));
    });
    expect(left).toBe(1);
    expect(stage()).toBe("unpaired");
    expect(within(dialog()).getByLabelText(en["pairing.enterLabel"])).not.toBeNull();
  });
});

describe("the badge and the members", () => {
  it("says paired only once another member is found", () => {
    expect(pairStage(outside(), 0)).toBe("unpaired");
    expect(pairStage(makeGroup({ createdHere: true }), 5)).toBe("paired");
    expect(pairStage(alone({ joinedAgo: 5, createdHere: true }), 5)).toBe("new");
    expect(pairStage(alone({ joinedAgo: 5 }), 5)).toBe("searching");
    expect(pairStage(alone({ createdHere: true }), 60)).toBe("alone");
    expect(pairStage(alone({ memberSeen: true }), 600)).toBe("gone");
  });

  it("keeps a phrase made here as made here when the page loads again", async () => {
    group = alone({ joinedAgo: 12, createdHere: true });
    await renderTab();
    expect(stage()).toBe("new");
    expect(screen.queryByText(en["pairing.searchingHint"])).toBeNull();
  });

  it("reads Searching with a running timer in the first minute after joining", async () => {
    group = alone({ joinedAgo: 12 });
    await renderTab();
    expect(stage()).toBe("searching");
    expect(screen.getByText(en["pairing.stateSearching"])).not.toBeNull();
    expect(screen.getByTestId("wait-row").textContent).toBe(`${en["pairing.waitPhrase"]}0:12`);
    expect(within(screen.getByTestId("members")).queryByText(en["pairing.paired"])).toBeNull();
  });

  it("turns to Still alone once the minute passes on the page's own clock", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "setTimeout", "clearTimeout", "Date"] });
    group = alone({ joinedAgo: 55 });
    await renderTab();
    expect(stage()).toBe("searching");
    await act(async () => {
      vi.advanceTimersByTime(6_000);
    });
    expect(stage()).toBe("alone");
    expect(screen.getByText(en["pairing.stateAlone"])).not.toBeNull();
  });

  it("draws this instance first, then each member with the way it is reached at the end of its name's line", async () => {
    group = makeGroup({
      members: [
        { id: "m1", name: "attic", version: "v9.2.0", direct: false, relay: true, address: "" },
        { id: "m2", name: "garage", version: "v9.2.0", direct: true, relay: true, address: "https://192.168.1.22:3443" },
        { id: "m3", name: "barn", version: "v9.2.0", direct: false, linked: true, relay: true, address: "" },
      ],
    });
    await renderTab();
    const words = relayCardText("en");
    const rows = [...screen.getByTestId("members").querySelectorAll<HTMLElement>("[data-instance-row]")];
    expect(rows.map((row) => within(row).getByRole("group").getAttribute("aria-label"))).toEqual(["cellar", "attic", "garage", "barn"]);
    const heads = rows.map((row) => row.querySelector(".glim-connection-head .glim-connection-badges")?.textContent);
    expect(heads).toEqual([en["instances.thisInstance"], words.viaRelay, words.viaLan, words.viaYggdrasil]);
  });

  it("says nowhere on the bars that an instance is paired or connected", async () => {
    await renderTab();
    const members = within(screen.getByTestId("members"));
    expect(members.queryByText(en["pairing.paired"])).toBeNull();
    expect(members.queryByText(en["instances.connected"])).toBeNull();
    expect(badgesOf("cellar")).toEqual([en["instances.thisInstance"]]);
  });

  it("shows where each instance runs, in its tile and first in the line under its name", async () => {
    kinds = { self: "container", m1: "server", m2: "desktop" };
    group = makeGroup({
      members: [
        { id: "m1", name: "attic", version: "v9.2.0", direct: true, relay: true, address: "" },
        { id: "m2", name: "desk", version: "v9.2.0", direct: true, relay: true, address: "" },
        { id: "m3", name: "Pixel 8", version: "", direct: false, relay: true, address: "", kind: "android" },
      ],
    });
    await renderTab();
    const about = (name: string) => bar(name).querySelector(".glim-connection-about .glim-badge")?.textContent;
    expect(["cellar", "attic", "desk", "Pixel 8"].map(tileOf)).toEqual(["container", "server", "desktop", "phone"]);
    expect(["cellar", "attic", "desk", "Pixel 8"].map(about)).toEqual([
      en["entry.settings.container"],
      en["nodes.kindServer"],
      en["mcp.kindDesktop"],
      en["fleet.kindAndroid"],
    ]);
  });

  it("keeps the kind an instance last announced while it is away, waits or was left behind", async () => {
    group = makeGroup({
      members: [{ id: "m1", name: "attic", version: "v9.2.0", direct: true, relay: true, address: "", deployment: "server" }],
      away: [{ id: "m2", name: "desk", address: "", lastSeen: 1, deployment: "desktop" }],
      waiting: [{ id: "c".repeat(40), name: "barn", online: true, deployment: "container" }],
      behind: [{ id: "m4", name: "office", deployment: "desktop" }],
    });
    await renderTab();
    expect(["attic", "desk", "barn", "office"].map(tileOf)).toEqual(["server", "desktop", "container", "desktop"]);
    expect(bar("desk").textContent).toContain(en["mcp.kindDesktop"]);
  });

  it("believes what a connected instance answers over what it announced", async () => {
    kinds = { m1: "desktop" };
    group = makeGroup({ members: [{ id: "m1", name: "attic", version: "v9.2.0", direct: true, relay: true, address: "", deployment: "container" }] });
    await renderTab();
    expect(tileOf("attic")).toBe("desktop");
  });

  it("draws the app's logo in one colour on an instance that does not say where it runs", async () => {
    await renderTab();
    expect(tileOf("attic")).toBeNull();
    expect(bar("attic").querySelector<HTMLElement>(".glim-connection-tile .bg-current")?.style.maskImage).toContain("/logo-mono.png");
    expect(bar("attic").querySelector(".glim-connection-about .glim-badge")).toBeNull();
  });

  it("offers no second way to words once paired, since the card holds the one phrase", async () => {
    await renderTab();
    expect(within(instanceCard()).queryByRole("button", { name: en["pairing.notFirstButton"] })).toBeNull();
    expect(screen.getAllByRole("button", { name: "Show phrase" })).toHaveLength(1);
  });

  it("keeps the words, the name and the way out on the card of this instance", async () => {
    await renderTab();
    expect(within(instanceCard()).queryByText("attic")).toBeNull();
    expect(instanceCard().querySelector('[data-fortress="open-change"]')).toBeTruthy();
    const name = screen.getByTestId("name-row");
    expect(name.textContent).toBe("Tower");
    expect(name.closest(".glim-notch-card")).toBe(instanceCard());
    expect(instanceCard().getAttribute("data-search-card")).toBe(en["instances.thisInstance"]);
    expect(within(instanceCard()).getByRole("button", { name: en["pairing.leave"] })).toBeTruthy();
  });

  it("holds Show phrase and Change on the card of this instance once the instance is in a group", async () => {
    await renderTab();
    expect(within(instanceCard()).getByRole("button", { name: "Show phrase" })).toBeTruthy();
    expect(within(instanceCard()).getByRole("button", { name: "Change" })).toBeTruthy();
  });

  it("lists the cards from this instance over the members to the relay", async () => {
    await renderTab();
    const order = [instanceCard(), screen.getByTestId("members"), relayCard()];
    for (let i = 1; i < order.length; i++) {
      expect(order[i - 1].compareDocumentPosition(order[i]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    }
  });

  it("keeps a server that is shut down and a phone with the app closed as not reachable, with when each was last seen", async () => {
    const now = Math.floor(Date.now() / 1000);
    group = makeGroup({
      away: [
        { id: "m2", name: "garage", address: "https://192.168.1.22:3443", lastSeen: now - 2 * 3600 },
        { id: "m3", name: "Pixel 8", kind: "android", address: "", lastSeen: now - 86400 },
      ],
    });
    await renderTab();
    const rows = [...screen.getByTestId("members").querySelectorAll<HTMLElement>("[data-instance-row]")];
    expect(rows).toHaveLength(4);
    const ago = (key: "time.hoursAgo" | "time.daysAgo", n: number) => en["instances.lastSeen"].replace("{time}", countText(en[key], "en", n));
    expect(rows[2].textContent).toContain("garage");
    expect(rows[2].textContent).toContain(ago("time.hoursAgo", 2));
    expect(rows[3].textContent).toContain(en["fleet.kindAndroid"]);
    expect(rows[3].textContent).toContain(ago("time.daysAgo", 1));
    for (const row of rows.slice(2)) {
      const badge = within(row).getByText(en["instances.notReachable"]);
      expect(badge.closest('[data-new="pairing-inactive"]')).toBeTruthy();
      expect(row.querySelector(".glim-connection-head .glim-badge")).toBeNull();
    }
  });

  it("says a member that is away is being checked while the group is still coming back", async () => {
    group = makeGroup({ settling: true, away: [{ id: "m2", name: "garage", address: "", lastSeen: 1 }] });
    await renderTab();
    const row = screen.getByText("garage").closest("[data-instance-row]")!;
    expect(row.textContent).toContain(en["instances.checking"]);
    expect(row.textContent).not.toContain(en["instances.notReachable"]);
  });

  it("takes a member out on the second click", async () => {
    group = makeGroup({ members: [{ id: "m1", name: "attic", version: "v9.2.0", direct: false, relay: true, address: "" }] });
    await renderTab();
    const row = screen.getByText("attic").closest("[data-instance-row]") as HTMLElement;
    await act(async () => {
      fireEvent.click(within(row).getByRole("button", { name: en["fleet.remove"] }));
    });
    expect(removed).toEqual([]);
    await act(async () => {
      fireEvent.click(within(row).getByRole("button", { name: en["confirmButton.remove"] }));
    });
    expect(removed).toEqual(["m1"]);
  });

  it("keeps every button of the bars quiet, and its glyph alone on a phone", async () => {
    const waiting = [{ id: "c".repeat(40), name: "barn", fingerprint: "0000 1111 2222 3333", online: true }];
    group = makeGroup({ waiting });
    await renderTab();
    const buttons = () => [...screen.getByTestId("members").querySelectorAll<HTMLButtonElement>(".glim-connection button")];
    const names = [en["pairing.refuse"], en["pairing.approve"], en["fleet.remove"]];
    expect(buttons().map((b) => b.textContent)).toEqual(names);
    expect(buttons().filter((b) => b.classList.contains("bg-accent"))).toEqual([]);
    cleanup();
    width = 390;
    group = makeGroup({ waiting });
    await renderTab();
    expect(buttons().map((b) => b.querySelector(".sr-only")?.textContent)).toEqual(names);
  });

  it("shows the words again in a window", async () => {
    await renderTab();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Show phrase" }));
    });
    expect(document.querySelectorAll('[data-fortress="words"] li')).toHaveLength(12);
  });
});

describe("after the group moved to a new phrase without this instance", () => {
  const text = fortressText("en");

  it("says so on the card and takes the new words through Enter phrase", async () => {
    fortress = fortressOf({ phraseChanged: true });
    await renderTab();
    const note = instanceCard().querySelector('[data-fortress="moved"]') as HTMLElement;
    expect(note.textContent).toContain(text.changedTitle);
    expect(note.textContent).toContain(fill(en["fortress.phraseMoved"], { app: "BombVault" }));
    fireEvent.click(within(note).getByRole("button", { name: en["pairing.enter"] }));
    fireEvent.change(dialog().querySelector<HTMLInputElement>('[data-word="0"]')!, { target: { value: PHRASE } });
    await act(async () => {
      fireEvent.click(dialog().querySelector<HTMLButtonElement>('[data-fortress="join"]')!);
    });
    expect(joined).toEqual([PHRASE]);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.querySelector('[data-fortress="moved"]')).toBeNull();
  });

  it("says nothing of a new phrase while the instance is on the current one", async () => {
    await renderTab();
    expect(document.querySelector('[data-fortress="moved"]')).toBeNull();
  });
});

describe("after a minute alone", () => {
  it("says only that nobody has shown up, and asks for nothing", async () => {
    group = alone();
    await renderTab();
    expect(instanceCard().textContent).toContain(en["pairing.aloneLead"]);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByText(en["pairing.otherNetTitle"])).toBeNull();
  });
});

describe("pairing by the phrase alone", () => {
  it("has nowhere to type the address of an instance, this one's own included", async () => {
    for (const g of [alone(), makeGroup(), outside()]) {
      group = g;
      await renderTab();
      expect(document.querySelector('input[type="url"]')).toBeNull();
      cleanup();
    }
  });
});

describe("devices that wait", () => {
  const phone = "phone-" + "ab".repeat(32);

  it("lists a device that asks to join with its key, and lets it in or turns it away", async () => {
    group = makeGroup({
      waiting: [
        { id: phone, name: "Pixel", kind: "android", fingerprint: "1a2b 3c4d 5e6f 7a8b", online: true },
        { id: "c".repeat(40), name: "barn", fingerprint: "0000 1111 2222 3333", online: false },
      ],
      fingerprint: "9f8e 7d6c 5b4a 3928",
    });
    await renderTab();
    const list = within(screen.getByTestId("waiting"));
    expect(screen.getByText(en["pairing.pendingTitle"])).toBeTruthy();
    expect(list.getByText(en["pairing.fingerprint"].replace("{fingerprint}", "1a2b 3c4d 5e6f 7a8b"))).toBeTruthy();
    expect(screen.getByText(en["pairing.ownKey"].replace("{fingerprint}", "9f8e 7d6c 5b4a 3928"))).toBeTruthy();
    await act(async () => {
      fireEvent.click(list.getAllByRole("button", { name: en["pairing.approve"] })[0]);
    });
    await act(async () => {
      fireEvent.click(within(screen.getByTestId("waiting")).getByRole("button", { name: en["pairing.refuse"] }));
    });
    expect(decisions).toEqual(["approve " + phone]);
    await act(async () => {
      fireEvent.click(within(screen.getByTestId("waiting")).getByRole("button", { name: en["pairing.refuseAsk"] }));
    });
    expect(decisions).toEqual(["approve " + phone, "refuse " + "c".repeat(40)]);
    expect(screen.queryByTestId("waiting")).toBeNull();
  });

  it("says in a toast why a device could not be let in, and keeps it waiting", async () => {
    decideFails = true;
    group = makeGroup({ waiting: [{ id: phone, name: "Pixel", kind: "android", online: true }] });
    await renderTab();
    await act(async () => {
      fireEvent.click(within(bar("Pixel")).getByRole("button", { name: en["pairing.approve"] }));
    });
    expect(screen.getByText("the relay is gone")).toBeTruthy();
    expect(within(screen.getByTestId("members")).queryByText("the relay is gone")).toBeNull();
    expect(bar("Pixel")).toBeTruthy();
  });

  it("says when this instance waits on another one, with nothing to press", async () => {
    group = makeGroup({ waiting: [{ id: "d".repeat(40), name: "attic", online: true, there: true }], fingerprint: "9f8e 7d6c 5b4a 3928" });
    await renderTab();
    const list = within(screen.getByTestId("awaiting"));
    expect(list.getByText(en["pairing.awaiting"].replace("{names}", "attic"))).toBeTruthy();
    expect(screen.queryByRole("button", { name: en["pairing.approve"] })).toBeNull();
  });

  it("names every instance that still has to approve this one", async () => {
    group = makeGroup({
      waiting: [
        { id: "d".repeat(40), name: "attic", online: true, there: true },
        { id: "e".repeat(40), name: "barn", online: true, there: true },
      ],
    });
    await renderTab();
    const list = within(screen.getByTestId("awaiting"));
    expect(list.getByText(en["pairing.awaiting"].replace("{names}", "attic and barn"))).toBeTruthy();
  });

  it("says a device that waits here is not on this relay, so a one-sided join shows", async () => {
    group = makeGroup({
      waiting: [
        { id: "c".repeat(40), name: "barn", online: false },
        { id: "d".repeat(40), name: "shed", online: true },
      ],
    });
    await renderTab();
    const rows = within(screen.getByTestId("waiting")).getAllByRole("listitem");
    expect(rows.filter((row) => row.textContent?.includes(en["pairing.offRelay"]))).toHaveLength(1);
  });
});

describe("the word list", () => {
  it("drops list numbers and punctuation from a paste", () => {
    expect(splitPhrase("1. orbit,\n2) Velvet;  12: absorb.")).toEqual(["orbit", "velvet", "absorb"]);
  });

  it("does not flag the word still being typed", () => {
    expect(checkPhrase("abandon aba").unknown).toEqual([]);
    expect(checkPhrase("abandon aba ").unknown).toEqual([1]);
  });
});

describe("the instances card", () => {
  it("leaves ZFS servers to the Instances page, as it does nodes", async () => {
    servers = [server()];
    await renderTab();
    expect(screen.queryByTestId("zfs-row")).toBeNull();
    expect(document.body.textContent).not.toContain("Backup-NAS");
  });

  it("draws the members without the network picture, which the Instances page shows", async () => {
    servers = [server()];
    roles = [memberRoles({ byMember: roleSide({ receiver: roleRequest({ state: "allowed" }) }) })];
    await renderTab();
    expect(screen.getByTestId("members").querySelectorAll("[data-instance-row]").length).toBeGreaterThan(0);
    expect(screen.queryByTestId("net-picture")).toBeNull();
  });

  it("draws only this instance outside a group, and the tiles to make or enter a phrase", async () => {
    group = outside();
    fortress = noFortress();
    await renderTab();
    expect(screen.queryByTestId("net-picture")).toBeNull();
    expect(screen.queryByTestId("pair-state")).toBeNull();
    expect(screen.getByTestId("members").querySelectorAll("[data-instance-row]")).toHaveLength(1);
    expect(tile("pairing.create")).not.toBeNull();
    expect(instanceCard().contains(screen.getByTestId("name-row"))).toBe(true);
    expect(instanceCard().contains(tile("pairing.create"))).toBe(true);
  });
});

const relayCard = () => document.querySelector<HTMLElement>('[data-glim="RelayCard"]')!;

describe("relay card", () => {
  it("draws GlimStone's card with the stored route and whether it is connected", async () => {
    await renderTab();
    expect(relayCard().querySelector("[data-relay-form]")!.getAttribute("data-relay-form")).toBe("project");
    expect(relayCard().querySelector("[data-relay-status]")!.getAttribute("data-relay-status")).toBe("ok");
    cleanup();
    group = makeGroup({ relay: { ...makeGroup().relay, connected: false } });
    await renderTab();
    expect(relayCard().querySelector("[data-relay-status]")!.getAttribute("data-relay-status")).not.toBe("ok");
  });

  it("offers the three routes of the other apps, and reads a stored off as the project one", async () => {
    group = makeGroup({ relay: { ...makeGroup().relay, mode: "off" as RelayMode, connected: false } });
    await renderTab();
    expect(within(relayCard()).getAllByRole("radio")).toHaveLength(3);
    expect(relayCard().querySelector("[data-relay-form]")!.getAttribute("data-relay-form")).toBe("project");
  });

  it("saves the route when another is picked, and serves only on the instance route", async () => {
    await renderTab();
    await act(async () => {
      fireEvent.click(within(relayCard()).getAllByRole("radio")[1]);
    });
    expect(relayCalls).toEqual([{ mode: "own" }]);
    await act(async () => {
      fireEvent.click(within(relayCard()).getAllByRole("radio")[2]);
    });
    expect(relayCalls[1]).toMatchObject({ serve: true });
  });

  it("names each way the members take once, beside the state", async () => {
    group = makeGroup({
      members: [
        { id: "m1", name: "attic", version: "", direct: false, relay: true, address: "" },
        { id: "m2", name: "barn", version: "", direct: false, relay: true, address: "" },
        { id: "m3", name: "garage", version: "", direct: true, relay: true, address: "" },
      ],
    });
    await renderTab();
    const ways = [...relayCard().querySelectorAll("[data-relay=via]")].map((b) => b.getAttribute("data-route"));
    expect(ways).toEqual(["lan", "relay"]);
  });

  it("counts today's traffic against the limit of the project's relay", async () => {
    group = makeGroup({ relay: { ...makeGroup().relay, usage: { used: 340e6, daily: 2e9 } } });
    await renderTab();
    const count = relayCard().querySelector<HTMLElement>("[data-relay=count]")!;
    expect(count.textContent).toContain("340 MB of 2 GB");
    expect(within(count).getByRole("meter").getAttribute("aria-valuenow")).toBeTruthy();
  });

  it("promises no unlimited relay while the project's has not said its limit", async () => {
    await renderTab();
    expect(relayCard().querySelector("[data-relay=count]")).toBeNull();
    cleanup();
    group = makeGroup({ relay: { ...makeGroup().relay, mode: "own", url: "wss://relay.example.org" } });
    await renderTab();
    expect(relayCard().querySelector("[data-relay=count]")!.textContent).toBe(relayCardText("en").noLimitOwn);
  });

  it("starts on the instance route while this instance serves the relay", async () => {
    group = makeGroup({ relay: { ...makeGroup().relay, serve: true } });
    await renderTab();
    expect(relayCard().querySelector("[data-relay-form]")!.getAttribute("data-relay-form")).toBe("instance");
  });

  it("shows the address field for an own relay and saves a typed address after a pause", async () => {
    group = makeGroup({ relay: { ...makeGroup().relay, mode: "own", url: "" } });
    await renderTab();
    const field = relayCard().querySelector<HTMLInputElement>("[data-relay=address] input")!;
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    fireEvent.change(field, { target: { value: "https://relay.example.org" } });
    expect(relayCalls).toEqual([]);
    await act(async () => {
      vi.advanceTimersByTime(900);
    });
    expect(relayCalls).toEqual([{ url: "https://relay.example.org" }]);
  });

  it("warns that an address without TLS carries the relay key in plain text", async () => {
    group = makeGroup({ relay: { ...makeGroup().relay, mode: "own", url: "ws://relay.lan:8760" } });
    await renderTab();
    expect(relayCard().querySelector("[data-glim=Notice].glim-notice--warn")).toBeTruthy();
  });
});

describe("the card of this instance without a login password", () => {
  it("warns plainly, leads to the password field on the Security page and still pairs", async () => {
    group = outside({ passwordSet: false });
    fortress = noFortress();
    await renderTab();
    const note = screen.getByTestId("no-password");
    expect(instanceCard().contains(note)).toBe(true);
    expect(note.textContent).toContain(en["pairing.noPasswordTitle"]);
    expect(note.textContent).toContain(en["pairing.noPasswordHint"]);
    await act(async () => {
      fireEvent.click(within(note).getByRole("button", { name: en["auth.setPassword"] }));
    });
    expect(router.state.location.pathname).toBe("/settings/security");
    expect(tile("pairing.enter").disabled).toBe(false);
    await act(async () => {
      fireEvent.click(tile("pairing.create"));
    });
    expect(within(dialog()).getAllByRole("listitem")).toHaveLength(12);
  });

  it("shows the words without asking for a password there is none of", async () => {
    group = makeGroup({ passwordSet: false });
    fortress = fortressOf({ passwordSet: false });
    await renderTab();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Show phrase" }));
    });
    expect(screen.queryByLabelText("Password of BombVault")).toBeNull();
    expect(document.querySelectorAll('[data-fortress="words"] li')).toHaveLength(12);
  });

  it("stands inside the card, and stays away on this device once closed", async () => {
    group = makeGroup({ passwordSet: false });
    await renderTab();
    const note = screen.getByTestId("no-password");
    expect(instanceCard().contains(note)).toBe(true);
    await act(async () => {
      fireEvent.click(within(note).getByRole("button", { name: "Dismiss notice" }));
    });
    expect(screen.queryByTestId("no-password")).toBeNull();
    cleanup();
    await renderTab();
    expect(screen.queryByTestId("no-password")).toBeNull();
  });

  it("keeps the warning out of the way once a password is set", async () => {
    await renderTab();
    expect(screen.queryByTestId("no-password")).toBeNull();
  });
});

describe("a group that moved to the one phrase", () => {
  it("shows the phrase once for a group that moved to the one phrase", async () => {
    group = makeGroup({ fortress: true, oldPhrase: ["attic", "pixel"] });
    await renderTab();
    expect(screen.getAllByRole("button", { name: "Show phrase" })).toHaveLength(1);
    expect(stage()).toBe("paired");
  });

  it("draws the devices that did not come along by name and kind, without an address, and takes one out on the second click", async () => {
    group = makeGroup({
      fortress: true,
      away: [{ id: "m2", name: "garage", address: "https://192.168.1.22:3443", lastSeen: 1 }],
      behind: [
        { id: "m3", name: "barn" },
        { id: "p1", name: "Pixel 8", kind: "android" },
      ],
    });
    await renderTab();
    const list = screen.getByTestId("behind");
    const cards = [...list.querySelectorAll<HTMLElement>("[data-instance-row]")];
    expect(cards.map((c) => c.textContent)).toEqual([expect.stringContaining("barn"), expect.stringContaining("Pixel 8")]);
    expect(list.textContent).toContain(en["pairing.behindTitle"]);
    expect(cards[1].textContent).toContain(en["fleet.kindAndroid"]);
    expect(within(list).getByLabelText(en["pairing.behindTip"])).toBeTruthy();
    expect(list.textContent).not.toMatch(/192\.168|:3443/);

    await act(async () => {
      fireEvent.click(within(cards[0]).getByRole("button", { name: en["fleet.remove"] }));
    });
    expect(removed).toEqual([]);
    await act(async () => {
      fireEvent.click(within(cards[0]).getByRole("button", { name: en["confirmButton.remove"] }));
    });
    expect(removed).toEqual(["m3"]);
    expect(screen.getByTestId("behind").querySelectorAll("[data-instance-row]")).toHaveLength(1);
  });

  it("shows no list of devices left behind while nobody is", async () => {
    group = makeGroup({ fortress: true, behind: [] });
    await renderTab();
    expect(screen.queryByTestId("behind")).toBeNull();
  });

  it("says nothing about the old phrase once everybody followed", async () => {
    group = makeGroup({ fortress: true, oldPhrase: [] });
    await renderTab();
    expect(screen.getByTestId("members")).toBeTruthy();
    expect(screen.queryByText(/old phrase/)).toBeNull();
  });
});

describe("one phrase for everything", () => {
  const knight = { id: "k1", app: "knightloader", name: "KnightLoader", version: "2.1.0", device: "Bottich", deployment: "container", kind: "instance", online: true, relay: false };

  it("shows the phrase in one place once other apps are in the group, and draws them under the members", async () => {
    storeShowOthers(true);
    fortress = fortressOf({ members: [knight] });
    await renderTab();
    expect(screen.getAllByRole("button", { name: "Show phrase" })).toHaveLength(1);
    expect(document.querySelector('[data-fortress-app="knightloader"]')).toBeTruthy();
    expect(screen.getByTestId("members").compareDocumentPosition(document.querySelector('[data-fortress-app="knightloader"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("keeps the switch for the other apps on the members' card, and only while there are any", async () => {
    storeShowOthers(false);
    await renderTab();
    expect(screen.queryByRole("switch", { name: en["instances.fortressApps"] })).toBeNull();
    cleanup();
    fortress = fortressOf({ members: [knight] });
    await renderTab();
    const others = screen.getByRole("switch", { name: en["instances.fortressApps"] });
    expect(others.closest(".glim-notch-card")).toBe(screen.getByTestId("members").closest(".glim-notch-card"));
    expect(document.querySelector('[data-fortress-app="knightloader"]')).toBeNull();
    await act(async () => fireEvent.click(others));
    expect(document.querySelector('[data-fortress-app="knightloader"]')).toBeTruthy();
  });

  it("offers the way back to the other apps only to an instance that stepped away", async () => {
    await renderTab();
    expect(document.querySelector('[data-fortress="rejoin"]')).toBeNull();
    cleanup();
    storeShowOthers(true);
    fortress = fortressOf({ steppedOut: true, members: [knight] });
    await renderTab();
    expect(instanceCard().querySelector('[data-fortress="rejoin"]')).toBeTruthy();
    expect(document.querySelector('[data-fortress-app="knightloader"]')).toBeNull();
    expect(screen.queryByRole("switch", { name: en["instances.fortressApps"] })).toBeNull();
  });

  it("knows only the group, whatever state the other apps are in", async () => {
    storeShowOthers(true);
    const removed = [{ app: "firesquire", name: "FireSquire", device: "Tower" }];
    const permissions = [{ from: "bombvault", to: "knightloader", action: "backup.export", on: true }];
    const states = [
      fortressOf({ members: [knight], permissions, removed }),
      fortressOf({ steppedOut: true, members: [knight] }),
      fortressOf({ phraseChanged: true }),
      fortressOf({ phrase: false }),
      fortressOf({ joined: false, phrase: false, removedHere: true }),
    ];
    for (const lang of ["en", "de"]) {
      localStorage.setItem("bv-lang", lang);
      for (const state of states) {
        fortress = state;
        group = state.joined ? makeGroup() : outside();
        await renderTab();
        expect(document.body.innerHTML.replace(/ (class|data-[a-z-]+|id|for|aria-(labelledby|describedby|controls))="[^"]*"/g, "")).not.toMatch(/fortress|festung/i);
        cleanup();
      }
    }
  });

  it("has no line that waits for an instance while other apps are in the group", async () => {
    group = alone({ joinedAgo: 12 });
    fortress = fortressOf({ members: [knight] });
    await renderTab();
    expect(screen.queryByTestId("wait-row")).toBeNull();
    expect(screen.queryByText(en["pairing.searchingHint"])).toBeNull();
    expect(stage()).toBe("paired");
  });

  it("says without other apps that it waits for an instance with this phrase", async () => {
    group = alone({ joinedAgo: 12 });
    await renderTab();
    expect(screen.getByTestId("wait-row").textContent).toContain(en["pairing.waitPhrase"]);
    expect(en["pairing.waitPhrase"]).toMatch(/this phrase/);
  });

  it("ends the group and the other apps with one row and one request", async () => {
    fortress = fortressOf({ members: [knight] });
    await renderTab();
    expect(screen.getAllByRole("button", { name: /leave/i })).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: en["pairing.leave"] }));
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: new RegExp(en["fortress.groupAsk"]) }));
    });
    expect(left).toBe(1);
    expect(await screen.findByRole("button", { name: new RegExp(en["pairing.create"]) })).toBeTruthy();
  });
});
