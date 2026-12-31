// @vitest-environment jsdom
// The Instances page is a picture of the group above a grid of cards: this
// server first, then every paired instance and every ZFS server reached over
// SSH. Both stand on the page itself, with no card around them. The tiles on
// a card switch what the instance does for this server, read from the roles
// the server keeps. The key keeper is the fourth of them:
// its tile gives the instance this server's key deposit and shows the
// recovery code the one time there is one. Each module adds what it knows and
// nothing is asked of a module that is off. The page asks again by itself who
// is connected, and fetches a connected member's scorecard once it has gone
// stale.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { componentText } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { I18nProvider, countText, en } from "../lib/i18n";
import { ToastProvider } from "../lib/toast";
import type {
  AwayMember,
  DepositRefusal,
  Deposits,
  Destination,
  FleetPeer,
  FortressState,
  GroupMember,
  GroupReceiver,
  MemberRoles,
  MeshOffer,
  NodeView,
  PullSourceView,
  ReceivedRepoStatus,
  RoleRequest,
  SelfRoles,
  SharedMembership,
  SharedServer,
  ZFSReceiveRequest,
  ZFSReplica,
  ZFSReplicaPatch,
  ZFSReplicaServer,
} from "../lib/api";
import {
  deposits,
  fleetPeer,
  groupMember,
  memberRoles,
  meshOffer,
  NOW_S,
  pullSource,
  receivedRepo,
  roleRequest,
  roleSide,
  sentDeposit,
  zfsRole,
} from "./instances/instances.testsupport";
import { receiveRequest, replica, server } from "../components/zfs/replica/replica.testsupport";
import { destination } from "../lib/placement.testsupport";
import { splitLead } from "../lib/splitLead";

const peer = (over: Partial<FleetPeer>) => fleetPeer({ name: "DXP480T", lastPollVersion: "v8.0.0+main.e3db401", ...over });
const M1 = groupMember({ name: "DXP480T" });

type Flags = { receiverEnabled: boolean; fleetEnabled: boolean; pullEnabled: boolean; zfsEnabled: boolean };

let flags: Flags;
let peers: FleetPeer[];
let members: GroupMember[];
let away: AwayMember[];
let settling: boolean;
let peersOk: boolean;
let roles: MemberRoles[];
let rolesOk: boolean;
let selfRoles: SelfRoles;
let serverRuns: boolean;
let requests: ZFSReceiveRequest[];
let servers: ZFSReplicaServer[];
let received: ReceivedRepoStatus[];
let receivedHangs: boolean;
let pulls: PullSourceView[];
let offers: MeshOffer[];
let itemReplica: ZFSReplica;
let askAnswer: Partial<RoleRequest>;
let depositList: Deposits;
let keeperRefusal: DepositRefusal | "" | null;
let fortress: Partial<FortressState>;
let keeperTold: boolean;
let roleTold: boolean;
let locationsOff: { id: string; name: string }[];
let destinations: Destination[];
let groupReceivers: GroupReceiver[];
let memberships: SharedMembership[];
let sharedServer: SharedServer | null = null;
let nodes: NodeView[];
let about: { kind: string; system: string; version: string } | null;
let ownKind: string;
const ways = relayCardText("en");
const switchedOff: string[] = [];
const words = componentText("en").encryptionCard;
const CODES = ["aaaaa-bbbbb-ccccc-ddddd", "eeeee-fffff-ggggg-hhhhh"];
const keeperAsked: string[] = [];
const keeperWithdrawn: string[] = [];
const calls: string[] = [];
const polled: string[] = [];
const removed: string[] = [];
const forgotten: string[] = [];
const asked: [string, string, unknown][] = [];
const withdrawn: [string, string][] = [];
const patched: [string, ZFSReplicaPatch][] = [];

function called(name: string): number {
  return calls.filter((c) => c === name).length;
}

vi.mock("../lib/signInKit", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/signInKit")>();
  return { ...actual, signIn: { ...actual.signIn, me: () => Promise.resolve({ ok: true, value: { password: true, via: "password" } }) } };
});
vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  const answer = <T,>(name: string, value: T) => {
    calls.push(name);
    return Promise.resolve(value);
  };
  return {
    ...actual,
    getSettings: () =>
      Promise.resolve({
        ok: true,
        settings: { ...flags, containersEnabled: true, vmsEnabled: false, filesEnabled: false, flashEnabled: true, configEnabled: false },
      }),
    getGroup: () =>
      answer("getGroup", { ok: true, active: members.length > 0, name: "cellar", selfAddress: "https://192.168.1.20:3443", members, away, settling }),
    openMemberWindow: (id: string) => answer(`openMemberWindow:${id}`, `/remote/${id}/${"A".repeat(26)}/`),
    getHealth: () => Promise.resolve({ ok: true, version: "v9.2.1" }),
    selfAbout: () => Promise.resolve({ kind: ownKind, system: "", version: "" }),
    memberAbout: (id: string) => answer(`memberAbout:${id}`, about ? { ok: true, ...about } : { ok: false, error: "no answer" }),
    getFortress: () =>
      Promise.resolve({ ok: true, joined: false, phrase: false, defaultDevice: "Tower", passwordSet: true, members: [], permissions: [], pairedWith: [], removed: [], removedHere: false, ...fortress }),
    removeFortressMember: (id: string) => {
      fortress = { ...fortress, members: [], removed: [{ app: "knightloader", name: "KnightLoader", device: "Bottich" }] };
      return answer(`removeFortressMember:${id}`, { ok: true });
    },
    getStatus: () => Promise.resolve({ ok: true, domains: [] }),
    listFleetPeers: () => answer("listFleetPeers", peersOk ? { ok: true, peers } : { ok: false, error: "the list is locked" }),
    pollFleetPeer: (id: string) => {
      polled.push(id);
      return Promise.resolve({ ok: true });
    },
    deleteFleetPeer: (id: string) => {
      removed.push(id);
      peers = peers.filter((p) => p.id !== id);
      return Promise.resolve({ ok: true });
    },
    getPhonePlan: () => Promise.resolve({ ok: true, plan: null }),
    forgetMemberKey: (memberId: string) => {
      forgotten.push(memberId);
      return Promise.resolve({ ok: true });
    },
    removeMember: (memberId: string) => {
      removed.push(memberId);
      away = away.filter((m) => m.id !== memberId);
      // The server ends the requests and the receive slots that let nothing
      // in, and leaves ZFS replication and deposits.
      roles = roles.filter(
        (r) =>
          r.memberId !== memberId ||
          r.byMember.zfs ||
          r.byMember.keeper ||
          r.forMember.zfs?.items.some((i) => i.state === "allowed") ||
          r.forMember.keeper,
      );
      return Promise.resolve({ ok: true });
    },
    listRoles: () => answer("listRoles", rolesOk ? { ok: true, members: roles, self: selfRoles } : { ok: false, error: "the roles are locked" }),
    askRole: (memberId: string, role: "receiver" | "fetcher", ask: unknown) => {
      asked.push([memberId, role, ask]);
      const request = roleRequest({ sections: (ask as { sections: RoleRequest["sections"] }).sections, ...askAnswer });
      roles = roles.map((r) => (r.memberId === memberId ? { ...r, byMember: { ...r.byMember, [role]: request } } : r));
      return Promise.resolve({ ok: true, request });
    },
    withdrawRole: (memberId: string, role: "receiver" | "fetcher") => {
      withdrawn.push([memberId, role]);
      roles = roles.map((r) => (r.memberId === memberId ? { ...r, byMember: { ...r.byMember, [role]: null } } : r));
      return Promise.resolve({ ok: true, told: roleTold, locationsOff });
    },
    updateDestination: (id: string, edit: { enabled?: boolean }) => {
      if (edit.enabled === false) switchedOff.push(id);
      destinations = destinations.map((d) => (d.id === id ? { ...d, enabled: edit.enabled ?? d.enabled } : d));
      return Promise.resolve({ ok: true });
    },
    listDeposits: () => answer("listDeposits", { ok: true, deposits: depositList }),
    askKeeper: (memberId: string) => {
      keeperAsked.push(memberId);
      if (keeperRefusal !== null) {
        return Promise.resolve({ ok: false, ...(keeperRefusal && { code: keeperRefusal }), error: "the server's own words" });
      }
      const keeper = { state: "held" as const, at: new Date().toISOString() };
      depositList = {
        ...depositList,
        sent: [...depositList.sent.filter((d) => d.memberId !== memberId), sentDeposit({ memberId, name: "DXP480T" })],
      };
      roles = roles.map((r) => (r.memberId === memberId ? { ...r, byMember: { ...r.byMember, keeper } } : r));
      return Promise.resolve({ ok: true, keeper });
    },
    getEncryption: () => Promise.resolve({ ok: true, offered: true, recoverable: true }),
    newEncryptionCodes: () => {
      depositList = { ...depositList, codes: 5 };
      return Promise.resolve(CODES);
    },
    withdrawKeeper: (memberId: string) => {
      keeperWithdrawn.push(memberId);
      depositList = { ...depositList, sent: depositList.sent.filter((d) => d.memberId !== memberId) };
      roles = roles.map((r) => (r.memberId === memberId ? { ...r, byMember: { ...r.byMember, keeper: null } } : r));
      return Promise.resolve({ ok: true, told: keeperTold });
    },
    listMeshOffers: () => answer("listMeshOffers", { ok: true, offers }),
    listReceivedRepos: () =>
      receivedHangs ? new Promise<never>(() => undefined) : answer("listReceivedRepos", { ok: true, repos: received }),
    listPullSources: () => answer("listPullSources", { ok: true, sources: pulls }),
    listNodes: () => Promise.resolve({ ok: true, nodes }),
    getReceiverServer: () =>
      answer("getReceiverServer", {
        ok: true,
        server: serverRuns ? { logins: [], check: "protected", present: true, checkedAt: 0, url: "", user: "", hostPath: "" } : null,
      }),
    getSharedRepo: () => answer("getSharedRepo", { ok: true, server: sharedServer, defaultPort: 8001, memberships }),
    listDestinations: () => Promise.resolve({ ok: true, destinations }),
    listGroupReceivers: () => Promise.resolve({ ok: true, receivers: groupReceivers }),
    listZFSDatasets: () => answer("listZFSDatasets", { ok: true, datasets: [{ id: "z1", dataset: "tank/appdata" }] }),
    getZFSReplica: () => Promise.resolve(itemReplica),
    patchZFSReplica: (id: string, patch: ZFSReplicaPatch) => {
      patched.push([id, patch]);
      itemReplica = { ...itemReplica, ...patch };
      return Promise.resolve({ ok: true });
    },
    listZFSReceiveRequests: () => Promise.resolve(requests),
    listZFSLocalPools: () => Promise.resolve([]),
    listZFSReplicaServers: () => Promise.resolve(servers),
  };
});

const { Instances } = await import("./Instances");
const { FLEET_REFRESH_MS, SCORECARD_STALE_S } = await import("./instances/instancesModel");

function Where() {
  const loc = useLocation();
  return <div data-testid="where">{loc.pathname + loc.hash}</div>;
}

async function renderPage() {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter initialEntries={["/instances"]}>
            <Routes>
              <Route path="/instances" element={<Instances />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    );
  });
  // The cards follow the settings, the lists and the replicas of each ZFS item.
  await act(async () => undefined);
}

function cards(): HTMLElement[] {
  return Array.from(document.querySelectorAll<HTMLElement>("[data-instance]"));
}

function card(key: string): HTMLElement {
  const found = document.querySelector<HTMLElement>(`[data-instance="${key}"]`);
  if (!found) throw new Error(`no card for ${key}`);
  return found;
}

function tiles(of: HTMLElement): Record<string, string> {
  return Object.fromEntries([...of.querySelectorAll("[data-role]")].map((el) => [el.getAttribute("data-role"), el.textContent]));
}

function tile(key: string, role: string): HTMLButtonElement {
  return card(key).querySelector(`button[data-role="${role}"]`) as HTMLButtonElement;
}

async function click(el: Element) {
  await act(async () => {
    fireEvent.click(el);
  });
}

const allowed = (over: Partial<RoleRequest> = {}) => roleRequest({ state: "allowed", decidedBy: "person", ...over });

beforeEach(() => {
  localStorage.clear();
  window.location.hash = "";
  fortress = {};
  about = null;
  ownKind = "container";
  flags = { receiverEnabled: true, fleetEnabled: true, pullEnabled: true, zfsEnabled: false };
  peers = [peer({})];
  members = [M1];
  away = [];
  settling = false;
  peersOk = true;
  roles = [memberRoles({ name: "DXP480T" })];
  rolesOk = true;
  selfRoles = { receiver: [], fetcher: [], zfs: [], keeper: [] };
  serverRuns = false;
  requests = [];
  servers = [];
  received = [];
  receivedHangs = false;
  pulls = [];
  offers = [];
  itemReplica = replica({ target: { kind: "none", id: "" } });
  askAnswer = {};
  depositList = deposits();
  keeperRefusal = null;
  keeperTold = true;
  roleTold = true;
  locationsOff = [];
  destinations = [];
  groupReceivers = [];
  memberships = [];
  sharedServer = null;
  nodes = [];
  switchedOff.length = 0;
  keeperAsked.length = 0;
  keeperWithdrawn.length = 0;
  calls.length = 0;
  polled.length = 0;
  removed.length = 0;
  forgotten.length = 0;
  asked.length = 0;
  withdrawn.length = 0;
  patched.length = 0;
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("the instances grid", () => {
  it("shows this instance first, marked as such, then every member", async () => {
    peers = [peer({}), peer({ id: "p2", memberId: "m2", name: "attic" })];
    await renderPage();
    const all = cards();
    expect(all.map((c) => c.getAttribute("data-instance"))).toEqual(["self", "m1", "m2"]);
    expect(all[0].textContent).toContain("cellar");
    expect(all[0].textContent).toContain(en["instances.thisInstance"]);
    expect(all[0].textContent).toContain("v9.2.1");
    expect(all[1].textContent).not.toContain(en["instances.thisInstance"]);
  });

  it("stands on the page with the picture, with no card around the cards", async () => {
    await renderPage();
    const grid = card("self").parentElement as HTMLElement;
    expect(grid.classList.contains("glim-instance-grid")).toBe(true);
    expect(grid.closest(".glim-card")).toBeNull();
    expect(grid.contains(screen.getByTestId("net-picture"))).toBe(false);
    for (const key of ["self", "m1"]) expect(card(key).classList.contains("glim-card")).toBe(true);
  });

  it("stands the mark of every card on its tile at one size, whatever the card holds", async () => {
    flags.zfsEnabled = true;
    servers = [server()];
    members = [M1, groupMember({ id: "m3", name: "Pixel 8", kind: "android", address: "", direct: false, relay: true })];
    await renderPage();
    const marks = cards().map((c) => c.querySelector('.glim-instance-mark [data-new="instances-card-logo"]') as HTMLElement);
    expect(marks).toHaveLength(4);
    for (const mark of marks) expect(mark.innerHTML + mark.firstElementChild!.className).toContain("h-(--instance-logo)");
  });

  it("says on every card what it is, in one caption under its name and in one style", async () => {
    flags.zfsEnabled = true;
    servers = [server()];
    members = [M1, groupMember({ id: "m3", name: "Pixel 8", kind: "android", address: "", direct: false, relay: true })];
    fortress = { joined: true, members: [{ id: "k1", app: "knightloader", name: "KnightLoader", version: "2.1.0", device: "Bottich", deployment: "container", kind: "instance", online: true, relay: true, opens: true }] };
    await renderPage();
    await screen.findByRole("region", { name: en["instances.fortressApps"] });
    const said = [...document.querySelectorAll<HTMLElement>(".glim-instance")].map((c) => [
      c.querySelector(".glim-instance-title")?.textContent,
      [...c.querySelectorAll(".glim-eyebrow")].map((caption) => caption.textContent).join("|"),
    ]);
    expect(said).toEqual([
      ["cellar", en["entry.settings.container"]],
      ["DXP480T", en["nodes.kindServer"]],
      [server().name, en["instances.kindZfs"]],
      ["Pixel 8", en["fleet.kindAndroid"]],
      ["KnightLoader", "Container"],
    ]);
    expect(card(`zfs:${server().id}`).textContent?.split(en["instances.overSsh"]).length).toBe(2);
  });

  it("gives every card the next colour of the page, and the rows without an instance the one after the last card", async () => {
    flags.zfsEnabled = true;
    servers = [server()];
    members = [M1, groupMember({ id: "m3", name: "Pixel 8", kind: "android", address: "", direct: false, relay: true })];
    peers = [peer({}), peer({ id: "p3", memberId: "m3", name: "Pixel 8", kind: "android", direct: false, relay: true, lastPollDomains: [] })];
    received = [receivedRepo({ id: "old", name: "Office off-site", memberId: "", needsPairing: true })];
    await renderPage();
    const hue = (el: HTMLElement) => el.style.getPropertyValue("--item-hue");
    expect(cards().map(hue)).toEqual(["var(--rb-0)", "var(--rb-1)", "var(--rb-2)", "var(--rb-3)"]);
    const unplaced = screen.getByText(en["instances.unplaced.title"]).closest(".glim-notch-card") as HTMLElement;
    expect(hue(unplaced)).toBe("var(--rb-4)");
  });

  it("names no address on any instance", async () => {
    peers = [peer({}), peer({ id: "p2", memberId: "gone", name: "attic" })];
    await renderPage();
    for (const id of ["self", "m1", "gone"]) expect(card(id).textContent).not.toMatch(/192\.168\.1\.|https?:\/\//);
  });

  it("says for each member whether it is connected and by which way it is reached", async () => {
    members = [];
    peers = [
      peer({ id: "p1", memberId: "direct", direct: true, relay: false }),
      peer({ id: "p2", memberId: "relayed", name: "attic", direct: false, relay: true }),
      peer({ id: "p3", memberId: "gone", name: "office", direct: false, relay: false }),
    ];
    await renderPage();
    expect(card("direct").textContent).toContain(en["instances.connected"]);
    expect(card("relayed").textContent).toContain(en["instances.connected"]);
    expect(card("gone").textContent).toContain(en["instances.inactive"]);
    expect(card("gone").textContent).not.toContain(en["instances.notConnected"]);
    const route = (key: string) => card(key).querySelector("[data-new-way='instance-route']")?.textContent;
    expect(route("direct")).toBe(ways.viaLan);
    expect(route("relayed")).toBe(ways.viaRelay);
    expect(route("gone")).toBeUndefined();
  });

  it("names Yggdrasil as the way to a member whose link punched past the relay", async () => {
    members = [groupMember({ id: "m1", name: "DXP480T", direct: false, relay: true, linked: true })];
    peers = [peer({ id: "p1", memberId: "m1", direct: false, relay: true })];
    await renderPage();
    expect(card("m1").querySelector("[data-new-way='instance-route']")?.textContent).toBe(ways.viaYggdrasil);
  });

  it("says under a connected member's name what it is, what it runs on and its version", async () => {
    about = { kind: "container", system: "Unraid", version: "v10.9.4" };
    await renderPage();
    expect(calls).toContain("memberAbout:m1");
    expect(card("m1").querySelector(".glim-eyebrow")?.textContent).toBe("Container · Unraid");
    expect(card("m1").querySelector(".glim-instance-facts")?.textContent).toContain("v10.9.4");
  });

  it("says what an instance that is away last said it was", async () => {
    peers = [];
    away = [{ id: "m2", name: "desk", address: "", lastSeen: 1, deployment: "desktop" }];
    await renderPage();
    expect(card("m2").querySelector(".glim-eyebrow")?.textContent).toBe(en["mcp.kindDesktop"]);
  });

  it("asks nobody about a member that is away and leaves the card as it was when none answers", async () => {
    about = null;
    peers = [peer({ id: "p1", memberId: "gone", direct: false, relay: false })];
    await renderPage();
    expect(calls).not.toContain("memberAbout:gone");
    expect(card("gone").textContent).not.toContain("Unraid");
  });

  it("stands the buttons at the end of the row as Details, Remove and Open", async () => {
    await renderPage();
    const names = Array.from(card("m1").querySelectorAll("button")).map((b) => b.textContent);
    const at = (word: string) => names.findIndex((n) => n === word);
    expect(at(en["fleet.details"])).toBeGreaterThanOrEqual(0);
    expect(at(en["fleet.details"])).toBeLessThan(at(en["fleet.remove"]));
    expect(at(en["fleet.remove"])).toBeLessThan(at(en["instances.open"]));
  });

  it("says monitoring is off in place of the connection, and asks a row from before pairing to pair again", async () => {
    peers = [peer({ enabled: false }), peer({ id: "old", memberId: "", name: "office", needsPairing: true })];
    await renderPage();
    expect(card("m1").textContent).toContain(en["fleet.monitoringOff"]);
    expect(card("m1").textContent).not.toContain(en["instances.connected"]);
    expect(card("old").textContent).toContain(en["pairing.pairAgain"]);
    expect(within(card("old")).queryByRole("button", { name: en["fleet.details"] })).toBeNull();
    expect(within(card("old")).getByRole("button", { name: en["fleet.remove"] })).toBeTruthy();
    expect(card("old").querySelector("[data-role]")).toBeNull();
  });

  it("prints the peer version once, not with a doubled v", async () => {
    await renderPage();
    expect(card("m1").textContent).toContain("v8.0.0+main.e3db401");
    expect(card("m1").textContent).not.toMatch(/vv8\.0\.0/);
  });

  it("removes a member only on the second click", async () => {
    await renderPage();
    await click(within(card("m1")).getByRole("button", { name: en["fleet.remove"] }));
    expect(removed).toEqual([]);
    await click(within(card("m1")).getByRole("button", { name: en["confirmButton.remove"] }));
    expect(removed).toEqual(["p1"]);
  });

  it("asks with the shared confirm button before it removes a member", async () => {
    await renderPage();
    await click(within(card("m1")).getByRole("button", { name: en["fleet.remove"] }));
    const ask = within(card("m1")).getByRole("button", { name: en["confirmButton.remove"] });
    expect(ask.className).toContain("glim-confirm-button--armed");
  });

  it("opens pairing in Settings from the page's own action, the one filled button", async () => {
    await renderPage();
    const pair = within(screen.getByTestId("page-actions")).getByRole("button", { name: en["pairing.title"] });
    expect(pair.className).toContain("bg-accent");
    await click(pair);
    expect(screen.getByTestId("where").textContent).toBe("/settings/pairing");
  });

  it("opens a connected instance in a window of its own interface", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    await renderPage();
    await click(within(card("m1")).getByRole("button", { name: en["instances.open"] }));
    expect(calls).toContain("openMemberWindow:m1");
    expect(document.querySelector("iframe")?.getAttribute("src")).toBe(`/remote/m1/${"A".repeat(26)}/`);
    expect(open).not.toHaveBeenCalled();
    open.mockRestore();
  });

  it("opens this server's own dashboard from its card", async () => {
    await renderPage();
    await click(within(card("self")).getByRole("button", { name: en["instances.open"] }));
    expect(screen.getByTestId("where").textContent).toBe("/dashboard");
  });

  it("says so when the roles could not be read, and still shows the cards", async () => {
    rolesOk = false;
    await renderPage();
    expect(screen.getByText("the roles are locked")).toBeTruthy();
    expect(tiles(card("m1")).receiver).toBe(en["receiver.title"] + en["zfs.replica.servers.off"]);
  });
});

describe("the other apps of the fortress", () => {
  const knight = { id: "k1", app: "knightloader", name: "KnightLoader", version: "2.1.0", device: "Bottich", deployment: "container", kind: "instance", online: true, relay: true, opens: true };

  it("stand below the instances in a group of their own, with their state and Open", async () => {
    fortress = { joined: true, members: [knight] };
    await renderPage();
    const group = await screen.findByRole("region", { name: en["instances.fortressApps"] });
    const card = within(group).getByText("KnightLoader").closest<HTMLElement>(".glim-instance")!;
    expect(card.textContent).toContain("Connected");
    expect(within(card).getByRole("button", { name: "Open" })).toBeTruthy();
    expect(document.querySelector('[data-instance="self"]')!.compareDocumentPosition(group) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(group.querySelector("[data-instance]")).toBeNull();
  });

  it("leave the page as it was while BombVault is in no fortress", async () => {
    await renderPage();
    expect(screen.queryByRole("region", { name: en["instances.fortressApps"] })).toBeNull();
  });

  it("give the instances a heading too, which they go without while they stand alone", async () => {
    await renderPage();
    const own = () => screen.getByRole("heading", { level: 2, name: en["instances.title"] });
    expect(own().className).toContain("sr-only");
    cleanup();
    fortress = { joined: true, members: [knight] };
    await renderPage();
    expect(own().className).not.toContain("sr-only");
  });

  it("take the place of the empty picture while no other instance is paired", async () => {
    peers = [];
    members = [];
    roles = [];
    fortress = { joined: true, members: [knight] };
    await renderPage();
    expect(screen.getByText("KnightLoader")).toBeTruthy();
    expect(screen.queryByText(en["instances.emptyTitle"])).toBeNull();
  });

  it("are taken out from their card, which leaves the way to a new phrase", async () => {
    fortress = { joined: true, phrase: true, members: [knight] };
    await renderPage();
    const card = screen.getByText("KnightLoader").closest<HTMLElement>(".glim-instance")!;
    await click(within(card).getByRole("button", { name: "Remove" }));
    const ask = screen.getByRole("dialog");
    expect(calls).not.toContain("removeFortressMember:k1");
    await click(within(ask).getByRole("button", { name: "Remove" }));
    expect(calls).toContain("removeFortressMember:k1");
    expect(screen.getByRole("dialog", { name: "Change the phrase now?" })).toBeTruthy();
  });
});

describe("requests from another instance", () => {
  it("shows how many wait as a badge that is no control, and the details answer them", async () => {
    roles = [memberRoles({ name: "DXP480T", asks: 2, forMember: roleSide({ receiver: roleRequest(), fetcher: roleRequest({ id: "rr2" }) }) })];
    await renderPage();
    const badge = within(card("m1")).getByText(countText(en["instances.requests"], "en", 2));
    expect(badge.tagName).toBe("SPAN");
    expect(badge.className).toContain("statusWarn");
    expect(within(card("m1")).queryByRole("button", { name: /request/ })).toBeNull();
    await click(within(card("m1")).getByRole("button", { name: en["fleet.details"] }));
    const win = screen.getByRole("dialog", { name: "DXP480T" });
    expect(within(win).getAllByRole("button", { name: en["zfs.receive.allow"] })).toHaveLength(2);
  });

  it("shows no request count while nothing waits", async () => {
    roles = [memberRoles({ name: "DXP480T", forMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    expect(card("m1").textContent).not.toContain("request");
  });

  it("counts a storage offer with the requests", async () => {
    offers = [meshOffer({ from: "DXP480T" })];
    await renderPage();
    expect(card("m1").textContent).toContain(countText(en["instances.requests"], "en", 1));
  });
});

describe("this server's own card", () => {
  it("says for whom this server is Receiver, Fetcher, ZFS server and Key keeper, as the server reports it", async () => {
    selfRoles = {
      receiver: [
        { memberId: "m1", name: "DXP480T" },
        { memberId: "m2", name: "barn" },
      ],
      fetcher: [],
      zfs: [{ memberId: "m9", name: "" }],
      keeper: [{ memberId: "m2", name: "barn" }],
    };
    await renderPage();
    expect(tiles(card("self"))).toEqual({
      receiver: en["receiver.title"] + "for DXP480T, barn",
      fetcher: en["instances.role.fetcher"] + en["instances.forNoOne"],
      zfs: en["zfs.replica.servers.title"] + "for m9",
      keeper: en["instances.role.keeper"] + "for barn",
    });
    expect(card("self").querySelector("button[data-role]")).toBeNull();
  });

  it("does not take a received repository or a pull source for a role", async () => {
    received = [receivedRepo()];
    pulls = [pullSource()];
    await renderPage();
    expect(tiles(card("self")).receiver).toBe(en["receiver.title"] + en["instances.forNoOne"]);
    expect(tiles(card("self")).fetcher).toBe(en["instances.role.fetcher"] + en["instances.forNoOne"]);
  });

  it("opens the key deposits only while there is one on either side", async () => {
    await renderPage();
    expect(within(card("self")).queryByRole("button", { name: en["keeper.window.title"] })).toBeNull();
    cleanup();
    depositList = deposits({ codes: 4, sent: [sentDeposit({ name: "DXP480T" })] });
    await renderPage();
    await click(within(card("self")).getByRole("button", { name: en["keeper.window.title"] }));
    const opened = screen.getByRole("dialog", { name: en["keeper.window.title"] });
    expect(within(opened).getByTestId("recovery-codes").textContent).toContain("Unused: 4");
    await click(within(opened).getByRole("button", { name: en["common.done"] }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("opens the receiving server from this instance's card, and offers to set one up while none runs", async () => {
    await renderPage();
    await click(within(card("self")).getByRole("button", { name: en["receiver.server.title"] }));
    const empty = screen.getByRole("dialog", { name: en["receiver.server.title"] });
    expect(within(empty).getByRole("button", { name: en["receiver.server.setUp"] })).toBeTruthy();
    await click(within(empty).getByRole("button", { name: en["common.done"] }));
    cleanup();
    serverRuns = true;
    await renderPage();
    const before = called("getReceiverServer");
    await click(within(card("self")).getByRole("button", { name: en["receiver.server.title"] }));
    const opened = screen.getByRole("dialog", { name: en["receiver.server.title"] });
    await click(within(opened).getByRole("button", { name: en["common.done"] }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(called("getReceiverServer")).toBe(before + 2);
  });

  it("offers a shared repository under the grid only while this server runs a receiving server", async () => {
    await renderPage();
    expect(screen.queryByRole("region", { name: en["shared.member.title"] })).toBeNull();
    cleanup();
    serverRuns = true;
    await renderPage();
    const group = screen.getByRole("region", { name: en["shared.member.title"] });
    expect(within(group).getByRole("button", { name: en["shared.setUp"] })).toBeTruthy();
  });

  it("keeps the shared repository this server holds when it runs no receiving server", async () => {
    sharedServer = {
      containerName: "rest-server-shared",
      folder: "user/restic-shared",
      hostPath: "/mnt/user/restic-shared",
      port: 8001,
      user: "vault-box",
      repo: "user/restic-shared/shared",
      url: "",
      needsHost: true,
      createdAt: 1,
      present: true,
      check: "protected",
      checkDetail: "",
      checkedAt: 0,
      members: [],
      joins: [],
      copiesIn: false,
      id: "sr-1",
      former: [],
    };
    await renderPage();
    const group = screen.getByRole("region", { name: en["shared.member.title"] });
    expect(within(group).getByRole("button", { name: en["fleet.details"] })).toBeTruthy();
  });

  it("lists the shared repositories this server copies into", async () => {
    await renderPage();
    expect(screen.queryByRole("region", { name: en["shared.member.title"] })).toBeNull();
    cleanup();
    memberships = [{ ownerId: "m1", ownerName: "DXP480T", state: "asked", askedAt: 1, together: [] }];
    await renderPage();
    const group = screen.getByRole("region", { name: en["shared.member.title"] });
    expect(within(group).getByRole("heading", { level: 3, name: "DXP480T" })).toBeTruthy();
    expect(within(group).getByText(en["shared.member.asked"])).toBeTruthy();
  });
});

describe("the role tiles of a paired instance", () => {
  it("show Receiver, Fetcher and ZFS server as buttons with what each stands at", async () => {
    flags.zfsEnabled = true;
    roles = [
      memberRoles({
        name: "DXP480T",
        byMember: roleSide({ receiver: allowed(), fetcher: roleRequest(), zfs: zfsRole("off") }),
        // What this server does for the member is no business of these tiles.
        forMember: roleSide({ zfs: zfsRole("allowed") }),
      }),
    ];
    destinations = [destination({ id: "d1", repo: "rest:http://192.168.1.21:8000/cellar-login", enabled: true })];
    await renderPage();
    expect(tiles(card("m1"))).toEqual({
      receiver: en["receiver.title"] + en["instances.role.on"],
      fetcher: en["instances.role.fetcher"] + en["instances.role.waiting"],
      zfs: en["zfs.replica.servers.title"] + en["zfs.replica.servers.off"],
      keeper: en["instances.role.keeper"] + en["zfs.replica.servers.off"],
    });
    expect([tile("m1", "receiver"), tile("m1", "fetcher"), tile("m1", "zfs")].map((b) => b.getAttribute("data-state"))).toEqual([
      "on",
      "waiting",
      "off",
    ]);
    expect(tile("m1", "fetcher").getAttribute("aria-pressed")).toBe("true");
    expect(tile("m1", "fetcher").className).toContain("outline-dashed");
    expect(tile("m1", "receiver").className).not.toContain("outline-dashed");
  });

  it("treat a declined or revoked request as off", async () => {
    roles = [
      memberRoles({
        name: "DXP480T",
        byMember: roleSide({ receiver: roleRequest({ state: "refused" }), fetcher: roleRequest({ state: "revoked" }) }),
      }),
    ];
    await renderPage();
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("off");
    expect(tile("m1", "fetcher").getAttribute("data-state")).toBe("off");
  });

  it("leave out the ZFS server while this server has no ZFS section and no replica there", async () => {
    await renderPage();
    expect(Object.keys(tiles(card("m1")))).toEqual(["receiver", "fetcher", "keeper"]);
  });

  it("ask for a role that is off: the sections this server backs up, without ZFS data at first", async () => {
    flags.zfsEnabled = true;
    await renderPage();
    await click(tile("m1", "receiver"));
    const dialog = screen.getByRole("dialog", { name: "DXP480T as Receiver" });
    expect(dialog.textContent).toContain("DXP480T gets a request.");
    const switches = within(dialog).getAllByRole("switch");
    expect(switches.map((s) => [s.getAttribute("aria-label"), s.getAttribute("aria-checked")])).toEqual([
      [en["jobs.containersSection"], "true"],
      [en["jobs.flashSection"], "true"],
      [en["jobs.zfsSection"], "false"],
    ]);
    await click(switches[1]);
    await click(within(dialog).getByRole("button", { name: en["instances.role.send"] }));
    expect(asked).toEqual([["m1", "receiver", { sections: ["containers"], store: "rest" }]]);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByText("DXP480T has to allow the request first.")).toBeTruthy();
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("waiting");
    expect(tile("m1", "receiver").textContent).toContain(en["instances.role.waiting"]);
  });

  it("ask a Receiver where it keeps the copies: its receiving server unless a share is picked", async () => {
    await renderPage();
    await click(tile("m1", "receiver"));
    const dialog = screen.getByRole("dialog", { name: "DXP480T as Receiver" });
    const where = within(dialog).getByRole("radiogroup", { name: "Where on DXP480T" });
    const choices = within(where).getAllByRole("radio");
    expect(choices.map((c) => [c.textContent, c.getAttribute("aria-checked")])).toEqual([
      ["DXP480T's receiving server", "true"],
      [en["rcloneRemote.share"], "false"],
    ]);
    expect(within(dialog).getByText(en["instances.role.storeRestNote"])).toBeTruthy();
    await click(choices[1]);
    expect(within(dialog).queryByText(en["instances.role.storeRestNote"])).toBeNull();
    await click(within(dialog).getByRole("button", { name: en["instances.role.send"] }));
    expect(asked[0][2]).toMatchObject({ store: "share" });
  });

  it("ask a Fetcher for its sections only, since it keeps nothing for this server", async () => {
    await renderPage();
    await click(tile("m1", "fetcher"));
    const dialog = screen.getByRole("dialog", { name: "DXP480T as Fetcher" });
    expect(within(dialog).queryByRole("radiogroup")).toBeNull();
    await click(within(dialog).getByRole("button", { name: en["instances.role.send"] }));
    expect(asked[0][2]).not.toHaveProperty("store");
  });

  it("send nothing without a section", async () => {
    await renderPage();
    await click(tile("m1", "fetcher"));
    const dialog = screen.getByRole("dialog", { name: "DXP480T as Fetcher" });
    expect(dialog.textContent).toContain(en["instances.role.sectionsFetch"]);
    for (const s of within(dialog).getAllByRole("switch")) {
      if (s.getAttribute("aria-checked") === "true") await click(s);
    }
    await click(within(dialog).getByRole("button", { name: en["instances.role.send"] }));
    expect(asked).toEqual([]);
    expect(within(dialog).getByText(en["instances.role.needSection"])).toBeTruthy();
  });

  it("change nothing when the dialog is cancelled", async () => {
    await renderPage();
    await click(tile("m1", "receiver"));
    await click(within(screen.getByRole("dialog")).getByRole("button", { name: en["common.cancel"] }));
    expect(asked).toEqual([]);
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("off");
  });

  it("withdraw a role that is on on the second press, after saying what stays", async () => {
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    await click(tile("m1", "receiver"));
    expect(tile("m1", "receiver").textContent).toContain(en["instances.role.offAsk"]);
    expect(screen.getByText(en["instances.role.offReceiver"].replaceAll("{peer}", "DXP480T"))).toBeTruthy();
    expect(withdrawn).toEqual([]);
    await click(tile("m1", "receiver"));
    expect(withdrawn).toEqual([["m1", "receiver"]]);
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("off");
  });

  it("say that an instance out of reach has not heard yet, and that its storage location stays on", async () => {
    roleTold = false;
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    await click(tile("m1", "receiver"));
    await click(tile("m1", "receiver"));
    const said = `${en["instances.role.notTold"]} ${en["instances.role.receiverStillOn"]}`.replaceAll("{peer}", "DXP480T");
    expect(screen.getByText(said)).toBeTruthy();
  });

  it("switch off the storage location on a Receiver's server along with the role", async () => {
    groupReceivers = [{ memberId: "m1", name: "DXP480T", url: "http://192.168.1.21:8000", needsAddress: false }];
    destinations = [destination({ id: "d1", repo: "rest:http://192.168.1.21:8000/cellar-login", enabled: true })];
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    await click(tile("m1", "receiver"));
    await click(tile("m1", "receiver"));
    expect(switchedOff).toEqual(["d1"]);
  });

  it("leave the storage location the server switched off alone and warn of nothing staying on", async () => {
    roleTold = false;
    locationsOff = [{ id: "d1", name: "attic" }];
    groupReceivers = [{ memberId: "m1", name: "DXP480T", url: "http://192.168.1.21:8000", needsAddress: false }];
    destinations = [destination({ id: "d1", repo: "rest:http://192.168.1.21:8000/cellar-login", enabled: true })];
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    await click(tile("m1", "receiver"));
    await click(tile("m1", "receiver"));
    expect(switchedOff).toEqual([]);
    expect(screen.getByText(en["instances.role.notTold"].replaceAll("{peer}", "DXP480T"))).toBeTruthy();
  });

  it("show that an allowed Receiver copies nothing until a storage location points at it", async () => {
    groupReceivers = [{ memberId: "m1", name: "DXP480T", url: "http://192.168.1.21:8000", needsAddress: false }];
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed({ store: "rest" }) }) })];
    await renderPage();
    expect(tile("m1", "receiver").textContent).toContain(en["instances.role.noDestination"]);
  });

  it("take back a request that still waits the same way", async () => {
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ fetcher: roleRequest() }) })];
    await renderPage();
    await click(tile("m1", "fetcher"));
    expect(screen.getByText(en["instances.role.offFetcher"].replaceAll("{peer}", "DXP480T"))).toBeTruthy();
    await click(tile("m1", "fetcher"));
    expect(withdrawn).toEqual([["m1", "fetcher"]]);
  });

  it("keep a role that is on when Escape takes the question back", async () => {
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    await click(tile("m1", "receiver"));
    fireEvent.keyDown(tile("m1", "receiver"), { key: "Escape" });
    await click(tile("m1", "receiver"));
    expect(tile("m1", "receiver").textContent).toContain(en["instances.role.offAsk"]);
    expect(withdrawn).toEqual([]);
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("on");
  });
});

describe("the key keeper tile", () => {
  const keeps = (state: "held" | "stale" | "changed" | "declined", over: Partial<MemberRoles> = {}) =>
    memberRoles({ name: "DXP480T", byMember: roleSide({ keeper: { state, at: new Date((NOW_S - 3600) * 1000).toISOString() } }), ...over });
  const dialog = () => screen.getByRole("dialog", { name: "DXP480T as Key keeper" });

  it("is filled while the instance holds the deposit, and says when the deposit is behind or was deleted there", async () => {
    roles = [keeps("held"), keeps("stale", { memberId: "m2", name: "barn" }), keeps("declined", { memberId: "m3", name: "shed" })];
    await renderPage();
    expect(["m1", "m2", "m3"].map((key) => [tile(key, "keeper").getAttribute("data-state"), tile(key, "keeper").textContent])).toEqual([
      ["on", en["instances.role.keeper"] + en["instances.role.on"]],
      ["waiting", en["instances.role.keeper"] + en["keeper.state.stale"]],
      ["off", en["instances.role.keeper"] + en["keeper.state.declined"]],
    ]);
    expect(tile("m2", "keeper").className).toContain("outline-dashed");
  });

  it("says when the instance holds something this server did not send", async () => {
    roles = [keeps("changed")];
    await renderPage();
    expect(tile("m1", "keeper").getAttribute("data-state")).toBe("waiting");
    expect(tile("m1", "keeper").textContent).toBe(en["instances.role.keeper"] + en["keeper.state.changed"]);
  });

  it("asks for a sign-in at this instance when the phone app's session may not make a deposit", async () => {
    keeperRefusal = "own-login-needed";
    await renderPage();
    await click(tile("m1", "keeper"));
    await click(within(dialog()).getByRole("button", { name: en["keeper.make"] }));
    const ask = screen.getByRole("dialog", { name: splitLead(en["secrets.ownLoginNeeded"]).question });
    expect(within(ask).getByRole("button", { name: en["secrets.signInHere"] })).toBeTruthy();
    expect(within(dialog()).queryByText("the server's own words")).toBeNull();
  });

  it("says in two sentences what a key keeper is when the pointer rests on it", async () => {
    await renderPage();
    fireEvent.mouseEnter(tile("m1", "keeper"));
    expect(screen.getByRole("tooltip").textContent).toBe(en["instances.role.keeperTip"]);
    expect(en["instances.role.keeperTip"].match(/\.( |$)/g)).toHaveLength(2);
  });

  it("says what the deposit is and what the day it is used takes, before anything is sent", async () => {
    await renderPage();
    await click(tile("m1", "keeper"));
    expect(dialog().textContent).toContain("DXP480T gets a sealed copy of this server's recovery kit and cannot open it.");
    expect([...within(dialog()).getByTestId("keeper-needs").children].map((li) => li.textContent)).toEqual([
      en["keeper.need.words"],
      en["keeper.need.code"],
      "Access to DXP480T's interface, where someone has to press Allow",
    ]);
    expect(dialog().textContent).toContain("Without a recovery code nobody can open the copy, DXP480T included.");
    await click(within(dialog()).getByRole("button", { name: en["common.cancel"] }));
    expect(keeperAsked).toEqual([]);
    expect(tile("m1", "keeper").getAttribute("data-state")).toBe("off");
  });

  it("makes a deposit the recovery codes open", async () => {
    await renderPage();
    await click(tile("m1", "keeper"));
    expect(within(dialog()).getByTestId("recovery-codes").textContent).toContain("Unused: 5");
    await click(within(dialog()).getByRole("button", { name: en["keeper.make"] }));
    expect(keeperAsked).toEqual(["m1"]);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByText("DXP480T keeps this server's key deposit now.")).toBeTruthy();
    expect(tile("m1", "keeper").getAttribute("data-state")).toBe("on");
  });

  it("lets the person make the recovery codes first where there are none", async () => {
    depositList = deposits({ codes: 0 });
    await renderPage();
    await click(tile("m1", "keeper"));
    const window = dialog();
    const make = within(window).getByRole("button", { name: en["keeper.make"] }) as HTMLButtonElement;
    expect(make.disabled).toBe(true);
    await click(within(window).getByRole("button", { name: words.codesNew }));
    const shown = screen.getByRole("dialog", { name: words.codes });
    expect(within(shown).getAllByRole("listitem").map((li) => li.textContent)).toEqual(CODES);
    await click(within(shown).getByRole("button", { name: words.saved }));
    expect(make.disabled).toBe(false);
    await click(make);
    expect(keeperAsked).toEqual(["m1"]);
  });

  it("says why a deposit was refused, and stays open", async () => {
    keeperRefusal = "member-silent";
    await renderPage();
    await click(tile("m1", "keeper"));
    await click(within(dialog()).getByRole("button", { name: en["keeper.make"] }));
    expect(within(dialog()).getByText(en["deposit.code.member-silent"])).toBeTruthy();
    expect(tile("m1", "keeper").getAttribute("data-state")).toBe("off");
  });

  it("says in the server's words why a deposit may not be made, when the refusal has no code", async () => {
    keeperRefusal = "";
    await renderPage();
    await click(tile("m1", "keeper"));
    await click(within(dialog()).getByRole("button", { name: en["keeper.make"] }));
    expect(within(dialog()).getByText("the server's own words")).toBeTruthy();
  });

  it("shows a deposit in a state it does not know as one that is there, in the server's word", async () => {
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ keeper: { state: "someday" as "held", at: "" } }) })];
    await renderPage();
    expect(tile("m1", "keeper").getAttribute("data-state")).toBe("waiting");
    expect(tile("m1", "keeper").textContent).toBe(en["instances.role.keeper"] + "someday");
  });

  it("takes the deposit back on the second press", async () => {
    roles = [keeps("held")];
    depositList = deposits({ sent: [sentDeposit({ name: "DXP480T" })] });
    await renderPage();
    await click(tile("m1", "keeper"));
    expect(tile("m1", "keeper").textContent).toContain(en["instances.role.offAsk"]);
    expect(screen.getByText(en["instances.role.offKeeper"].replaceAll("{peer}", "DXP480T"))).toBeTruthy();
    expect(keeperWithdrawn).toEqual([]);
    await click(tile("m1", "keeper"));
    expect(keeperWithdrawn).toEqual(["m1"]);
    expect(tile("m1", "keeper").getAttribute("data-state")).toBe("off");
  });

  it("says where to delete the deposit by hand when the keeper did not hear of it", async () => {
    roles = [keeps("held")];
    keeperTold = false;
    await renderPage();
    await click(tile("m1", "keeper"));
    await click(tile("m1", "keeper"));
    expect(screen.getByText("DXP480T could not be reached and still holds the deposit. Delete it there, under Instances, Key deposit.")).toBeTruthy();
  });

  it("is not part of the net picture, whose arrows are where the backups go", async () => {
    roles = [keeps("held")];
    await renderPage();
    expect(screen.getByTestId("net-picture").querySelectorAll(".glim-net-wide [data-lane]")).toHaveLength(0);
  });
});

describe("the ZFS server role", () => {
  beforeEach(() => {
    flags.zfsEnabled = true;
  });

  it("points the picked ZFS entries at the instance, each asking on its own", async () => {
    await renderPage();
    await click(tile("m1", "zfs"));
    const dialog = screen.getByRole("dialog", { name: "DXP480T as ZFS server" });
    expect(dialog.textContent).toContain("Each ZFS entry asks DXP480T on its own.");
    expect(within(dialog).getByRole("switch", { name: "tank/appdata" }).getAttribute("aria-checked")).toBe("true");
    await click(within(dialog).getByRole("button", { name: en["instances.role.send"] }));
    expect(patched).toEqual([["z1", { target: { kind: "peer", id: "m1" } }]]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("says where an entry replicates so far", async () => {
    servers = [server()];
    itemReplica = replica();
    await renderPage();
    await click(tile("m1", "zfs"));
    expect(screen.getByRole("dialog").textContent).toContain("Replicates to Backup-NAS so far");
  });

  it("points the entries away again when the role is switched off", async () => {
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ zfs: zfsRole("allowed") }) })];
    itemReplica = replica({ target: { kind: "peer", id: "m1" }, peerState: "allowed" });
    await renderPage();
    await click(tile("m1", "zfs"));
    expect(screen.getByText(en["instances.role.offZfs"].replaceAll("{peer}", "DXP480T"))).toBeTruthy();
    await click(tile("m1", "zfs"));
    expect(patched).toEqual([["z1", { target: { kind: "none", id: "" } }]]);
  });
});

describe("a paired phone", () => {
  beforeEach(() => {
    members = [M1, groupMember({ id: "m3", name: "Pixel 8", kind: "android", address: "", direct: false, relay: true })];
    peers = [peer({}), peer({ id: "p3", memberId: "m3", name: "Pixel 8", kind: "android", direct: false, relay: true, lastPollDomains: [] })];
  });

  it("is a card of its own with the logo, and no roles, figures or details", async () => {
    await renderPage();
    const phone = card("m3");
    expect(phone.textContent).toContain("Pixel 8");
    expect(phone.textContent).toContain(en["fleet.kindAndroid"]);
    expect(phone.textContent).toContain(en["instances.connected"]);
    expect(phone.textContent).toContain(ways.viaRelay);
    expect(phone.querySelector("[data-role]")).toBeNull();
    expect(phone.querySelector<HTMLElement>('[data-new="instances-phones"] > span')?.style.maskImage).toContain("/logo-mono.png");
    expect(within(phone).queryByRole("button", { name: en["fleet.details"] })).toBeNull();
    expect(within(phone).getByRole("button", { name: en["fleet.remove"] })).toBeTruthy();
  });

  it("opens a window for its schedule and selection", async () => {
    await renderPage();
    await click(within(card("m3")).getByRole("button", { name: en["phonePlan.open"] }));
    expect(screen.getByRole("dialog", { name: "Pixel 8" }).textContent).toContain(en["phonePlan.offTitle"]);
    expect(within(card("m1")).queryByRole("button", { name: en["phonePlan.open"] })).toBeNull();
  });

  it("marks the button for its schedule and selection, and a page without a phone marks nothing for it", async () => {
    await renderPage();
    const marked = () => document.querySelectorAll('[data-new="phone-plan-from-server"]');
    expect(marked()).toHaveLength(1);
    expect(marked()[0].contains(within(card("m3")).getByRole("button", { name: en["phonePlan.open"] }))).toBe(true);

    cleanup();
    members = [M1];
    peers = [peer({})];
    await renderPage();
    expect(marked()).toHaveLength(0);
  });

  it("forgets the key pinned for it on the second click, so the phone pins its own on its next call", async () => {
    await renderPage();
    const phone = card("m3");
    await click(within(phone).getByRole("button", { name: en["instances.forgetKey"] }));
    expect(forgotten).toEqual([]);
    await click(within(phone).getByRole("button", { name: en["instances.forgetKeyConfirm"] }));
    expect(forgotten).toEqual(["m3"]);
    expect(within(card("m1")).queryByRole("button", { name: en["instances.forgetKey"] })).toBeNull();
  });

  it("stands in the net picture with the logo and a phone badge, with no arrows", async () => {
    await renderPage();
    const node = screen.getByTestId("net-picture").querySelector('.glim-net-wide [data-net="m3"]')!;
    expect(node.textContent).toContain(en["fleet.kindAndroid"]);
    expect(node.querySelector('image[href="/logo.svg"]')).toBeTruthy();
    expect(node.querySelector(".glim-net-kind")).toBeTruthy();
    expect(node.querySelector(".glim-net-tile")).toBeNull();
    expect(node.querySelectorAll("[data-lane]")).toHaveLength(0);
  });

  it("is inactive in grey while the app is closed, with when it was last there", async () => {
    members = [M1];
    const seen = NOW_S - 3 * 3600;
    away = [{ id: "m3", name: "Pixel 8", kind: "android", address: "", lastSeen: seen }];
    peers = [peer({}), peer({ id: "p3", memberId: "m3", name: "Pixel 8", kind: "android", direct: false, relay: false, lastPollDomains: [] })];
    await renderPage();
    const phone = card("m3");
    const badge = within(phone).getByText(en["instances.inactive"]);
    expect(badge.closest('[data-new="instances-inactive"]')).toBeTruthy();
    expect(badge.className).not.toMatch(/statusFail|fail/);
    expect(phone.textContent).toContain(en["instances.lastSeen"].replace("{time}", countText(en["time.hoursAgo"], "en", 3)));
    expect(cards().filter((c) => c.getAttribute("data-instance") === "m3")).toHaveLength(1);
    const node = screen.getByTestId("net-picture").querySelector('.glim-net-wide [data-net="m3"]')!;
    expect(node.classList.contains("glim-net-dim")).toBe(true);
  });
});

describe("an instance that is away", () => {
  const SEEN = NOW_S - 2 * 86400;

  beforeEach(() => {
    members = [];
    away = [{ id: "m1", name: "DXP480T", address: "https://192.168.1.21:3443", lastSeen: SEEN }];
    peers = [peer({ direct: false, relay: false })];
  });

  it("keeps its card as Inactive, with when it was last seen, and is not red", async () => {
    await renderPage();
    const shown = card("m1");
    expect(shown.textContent).toContain(en["instances.inactive"]);
    expect(shown.textContent).not.toContain(en["instances.notConnected"]);
    expect(shown.textContent).toContain(en["instances.lastSeen"].replace("{time}", countText(en["time.daysAgo"], "en", 2)));
    expect(shown.querySelector(".text-statusFail")).toBeNull();
  });

  it("stands dimmed in the picture, named as inactive", async () => {
    await renderPage();
    const node = screen.getByTestId("net-picture").querySelector('.glim-net-wide [data-net="m1"]')!;
    expect(node.classList.contains("glim-net-dim")).toBe(true);
    expect(node.textContent).toContain(en["instances.inactive"]);
  });

  it("keeps its card and its Remove while the Instances module keeps no rows", async () => {
    flags.fleetEnabled = false;
    roles = [];
    await renderPage();
    expect(card("m1").textContent).toContain(en["instances.inactive"]);
    await click(within(card("m1")).getByRole("button", { name: en["fleet.remove"] }));
    await click(within(card("m1")).getByRole("button", { name: en["confirmButton.remove"] }));
    expect(removed).toEqual(["m1"]);
    expect(called("getGroup")).toBeGreaterThan(1);
    expect(document.querySelector('[data-instance="m1"]')).toBeNull();
  });

  it("goes with Remove when only a role request named it", async () => {
    flags.fleetEnabled = false;
    roles = [memberRoles({ name: "DXP480T", reachable: false, byMember: roleSide({ fetcher: allowed() }) })];
    await renderPage();
    await click(within(card("m1")).getByRole("button", { name: en["fleet.remove"] }));
    await click(within(card("m1")).getByRole("button", { name: en["confirmButton.remove"] }));
    expect(document.querySelector('[data-instance="m1"]')).toBeNull();
  });

  it("goes with Remove when only a receive slot that lets nothing in named it", async () => {
    flags.fleetEnabled = false;
    roles = [memberRoles({ name: "DXP480T", reachable: false, forMember: roleSide({ zfs: zfsRole("refused") }) })];
    await renderPage();
    await click(within(card("m1")).getByRole("button", { name: en["fleet.remove"] }));
    await click(within(card("m1")).getByRole("button", { name: en["confirmButton.remove"] }));
    expect(document.querySelector('[data-instance="m1"]')).toBeNull();
    expect(screen.queryByText(en["instances.removeKeptByRoles"].replaceAll("{peer}", "DXP480T"))).toBeNull();
  });

  it("says why its card stays when ZFS replication still links it", async () => {
    flags.fleetEnabled = false;
    roles = [memberRoles({ name: "DXP480T", reachable: false, byMember: roleSide({ zfs: zfsRole("allowed") }) })];
    await renderPage();
    await click(within(card("m1")).getByRole("button", { name: en["fleet.remove"] }));
    await click(within(card("m1")).getByRole("button", { name: en["confirmButton.remove"] }));
    expect(screen.getByText(en["instances.removeKeptByRoles"].replaceAll("{peer}", "DXP480T"))).toBeTruthy();
  });

  it("is one card once it is back", async () => {
    members = [M1];
    away = [];
    peers = [peer({})];
    await renderPage();
    expect(cards().filter((c) => c.getAttribute("data-instance") === "m1")).toHaveLength(1);
    expect(card("m1").textContent).toContain(en["instances.connected"]);
  });

  it("says Checking in grey and is not dimmed while the group is still coming back", async () => {
    settling = true;
    await renderPage();
    expect(card("m1").textContent).toContain(en["instances.checking"]);
    expect(card("m1").textContent).not.toContain(en["instances.inactive"]);
    expect(card("m1").querySelector('[data-new="instances-checking"]')).toBeTruthy();
    const node = screen.getByTestId("net-picture").querySelector('.glim-net-wide [data-net="m1"]')!;
    expect(node.classList.contains("glim-net-dim")).toBe(false);
    expect(node.textContent).toContain(en["instances.checking"]);
  });
});

describe("the net picture above the grid", () => {
  it("stands before the cards and shows this server with every instance and ZFS server", async () => {
    flags.zfsEnabled = true;
    servers = [server()];
    await renderPage();
    const picture = screen.getByTestId("net-picture");
    expect(picture.compareDocumentPosition(card("self")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const names = within(picture.querySelector(".glim-net-wide") as HTMLElement)
      .getAllByRole("button")
      .map((b) => b.getAttribute("aria-label"));
    expect(names).toEqual(["DXP480T", "Backup-NAS", "cellar"]);
  });

  it("draws the arrows of the roles the cards show, and a new one when a role is asked for", async () => {
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }), forMember: roleSide({ fetcher: roleRequest() }) })];
    await renderPage();
    const lanes = () =>
      [...screen.getByTestId("net-picture").querySelectorAll(".glim-net-wide [data-lane]")].map((l) => l.getAttribute("data-lane"));
    expect(lanes()).toEqual(["out:receiver:on", "in:fetcher:waiting"]);
    await click(tile("m1", "fetcher"));
    await click(within(screen.getByRole("dialog")).getByRole("button", { name: en["instances.role.send"] }));
    expect(lanes()).toEqual(["out:receiver:on", "out:fetcher:waiting", "in:fetcher:waiting"]);
  });

  it("lights up the card of the instance the pointer is on in the picture", async () => {
    await renderPage();
    const node = screen.getByTestId("net-picture").querySelector('.glim-net-wide [data-net="m1"] [role="button"]')!;
    fireEvent.pointerOver(node);
    expect(card("m1").hasAttribute("data-lit")).toBe(true);
    expect(card("self").hasAttribute("data-lit")).toBe(false);
  });

  it("leaves out a row from before pairing, which is in no group", async () => {
    peers = [peer({}), peer({ id: "old", memberId: "", name: "office", needsPairing: true })];
    await renderPage();
    expect(screen.getByTestId("net-picture").querySelector('[data-net="old"]')).toBeNull();
  });
});

describe("an empty group", () => {
  beforeEach(() => {
    peers = [];
    members = [];
    roles = [];
  });

  it("keeps this server's card beside GlimStone's empty state", async () => {
    await renderPage();
    expect(cards().map((c) => c.getAttribute("data-instance"))).toEqual(["self"]);
    const empty = screen.getByText(en["instances.emptyTitle"]).closest('[data-glim="EmptyState"]') as HTMLElement;
    expect(empty.textContent?.trim()).toBe(en["instances.emptyTitle"]);
    expect(screen.queryByTestId("net-picture")).toBeNull();
    expect(within(empty).queryByRole("button")).toBeNull();
  });

  it("draws the empty state without a card, centred in the room the page leaves", async () => {
    await renderPage();
    const empty = screen.getByText(en["instances.emptyTitle"]).closest('[data-glim="EmptyState"]') as HTMLElement;
    expect(empty.classList.contains("glim-card")).toBe(false);
    expect(empty.closest(".glim-card")).toBeNull();
    expect(empty.parentElement!.className).toContain("items-center");
    expect(empty.parentElement!.className).toContain("justify-center");
    expect(empty.parentElement!.className).toContain("flex-1");
  });

  it("offers pairing once, as the page's action and not on the card", async () => {
    await renderPage();
    expect(screen.getAllByRole("button", { name: en["pairing.title"] })).toHaveLength(1);
    await click(within(screen.getByTestId("page-actions")).getByRole("button", { name: en["pairing.title"] }));
    expect(screen.getByTestId("where").textContent).toBe("/settings/pairing");
  });

  it("adds a ZFS server through the one Add button while the ZFS section is on", async () => {
    flags.zfsEnabled = true;
    await renderPage();
    const actions = within(screen.getByTestId("page-actions"));
    expect(actions.queryByRole("button", { name: en["zfs.replica.addServer"] })).toBeNull();
    await click(actions.getByRole("button", { name: en["instances.add"] }));
    await click(screen.getByRole("radio", { name: new RegExp(en["nodes.kindZfs"]) }));
    await click(screen.getByRole("button", { name: en["nodes.next"] }));
    expect(screen.queryByRole("dialog", { name: en["instances.add"] })).toBeNull();
    expect(screen.getByRole("dialog", { name: en["zfs.replica.addServer"] })).not.toBeNull();
  });

  it("offers no ZFS server while the ZFS section is off", async () => {
    await renderPage();
    await click(within(screen.getByTestId("page-actions")).getByRole("button", { name: en["instances.add"] }));
    expect(screen.queryByRole("radio", { name: new RegExp(en["nodes.kindZfs"]) })).toBeNull();
  });
});

describe("rows that belong to no instance", () => {
  it("stay reachable in a card of their own", async () => {
    received = [receivedRepo({ id: "old", name: "Office off-site", memberId: "", needsPairing: true })];
    pulls = [pullSource({ id: "old", name: "Office containers", memberId: "", needsPairing: true })];
    offers = [meshOffer({ from: "" })];
    await renderPage();
    const card = screen.getByText(en["instances.unplaced.title"]).closest(".glim-notch-card") as HTMLElement;
    expect(within(card).getByLabelText(en["instances.unplaced.hint"])).toBeTruthy();
    expect(within(card).getByText("Office off-site")).toBeTruthy();
    expect(within(card).getByText("Office containers")).toBeTruthy();
    expect(within(card).getByText(en["fleet.mesh.unknownPeer"])).toBeTruthy();
    expect(within(card).getAllByText(en["pairing.pairAgain"])).toHaveLength(2);
  });

  it("lets a row from before pairing choose its instance", async () => {
    received = [receivedRepo({ id: "old", name: "Office off-site", memberId: "", needsPairing: true })];
    await renderPage();
    await click(screen.getByRole("button", { name: en["receiver.edit"] }));
    const dialog = screen.getByRole("dialog", { name: en["receiver.editTitle"] });
    expect(within(dialog).getByText(en["receiver.member"])).toBeTruthy();
  });

  it("is no card while every row has its instance", async () => {
    received = [receivedRepo()];
    await renderPage();
    expect(screen.queryByText(en["instances.unplaced.title"])).toBeNull();
  });

  it("do not keep the page waiting while their backends are probed", async () => {
    receivedHangs = true;
    await renderPage();
    expect(cards().map((c) => c.getAttribute("data-instance"))).toEqual(["self", "m1"]);
  });
});

describe("ZFS servers without BombVault", () => {
  beforeEach(() => {
    flags.zfsEnabled = true;
    servers = [server({ usedBy: ["z1"] })];
  });

  it("stand in the grid after the instances and open their own page", async () => {
    await renderPage();
    expect(cards().map((c) => c.getAttribute("data-instance"))).toEqual(["self", "m1", "zfs:nas"]);
    const nas = card("zfs:nas");
    expect(nas.textContent).toContain("Backup-NAS");
    expect(nas.textContent).toContain(en["instances.overSsh"]);
    expect(nas.textContent).toContain("root@192.168.1.30");
    expect(nas.textContent).toContain("backup/bombvault-replica");
    await click(within(nas).getByRole("button", { name: en["instances.open"] }));
    expect(screen.getByTestId("where").textContent).toBe("/instances/zfs/nas");
  });

  it("stand before the phones, which come last", async () => {
    members = [groupMember({ id: "m3", name: "Pixel 8", kind: "android", address: "", direct: false, relay: true }), M1];
    peers = [peer({ id: "p3", memberId: "m3", name: "Pixel 8", kind: "android", direct: false, relay: true, lastPollDomains: [] }), peer({})];
    await renderPage();
    expect(cards().map((c) => c.getAttribute("data-instance"))).toEqual(["self", "m1", "zfs:nas", "m3"]);
  });

  it("say Connected when the server answered the last time it was asked", async () => {
    await renderPage();
    expect(within(card("zfs:nas")).getByText(en["instances.connected"])).toBeTruthy();
  });

  it("say Not connected when it did not answer", async () => {
    servers = [server({ reachable: false })];
    await renderPage();
    expect(within(card("zfs:nas")).getByText(en["instances.notConnected"])).toBeTruthy();
    expect(within(card("zfs:nas")).queryByText(en["instances.connected"])).toBeNull();
  });

  it("say Off for one that is switched off, whether it would answer or not", async () => {
    servers = [server({ enabled: false, reachable: false })];
    await renderPage();
    expect(within(card("zfs:nas")).getByText(en["zfs.replica.servers.off"])).toBeTruthy();
    expect(within(card("zfs:nas")).queryByText(en["instances.notConnected"])).toBeNull();
  });

  it("are not shown while the ZFS section is off", async () => {
    flags.zfsEnabled = false;
    await renderPage();
    expect(document.querySelector('[data-instance="zfs:nas"]')).toBeNull();
    expect(called("listZFSDatasets")).toBe(0);
  });
});

describe("the modules behind the page", () => {
  it("asks only the receiver's lists when only the receiver is on", async () => {
    flags = { receiverEnabled: true, fleetEnabled: false, pullEnabled: false, zfsEnabled: false };
    roles = [memberRoles({ name: "DXP480T" }), memberRoles({ memberId: "m2", name: "barn", reachable: false, forMember: roleSide({ receiver: allowed() }) })];
    await renderPage();
    expect(called("listFleetPeers")).toBe(0);
    expect(called("listMeshOffers")).toBe(0);
    expect(called("listPullSources")).toBe(0);
    expect(called("listReceivedRepos")).toBe(1);
    expect(called("listRoles")).toBe(1);
    expect(cards().map((c) => c.getAttribute("data-instance"))).toEqual(["self", "m1", "m2"]);
    expect(within(card("m1")).queryByRole("button", { name: en["fleet.remove"] })).toBeNull();
    expect(within(card("m1")).getByRole("button", { name: en["fleet.details"] })).toBeTruthy();
  });

  it("asks only for the pull sources when only pulling is on", async () => {
    flags = { receiverEnabled: false, fleetEnabled: false, pullEnabled: true, zfsEnabled: false };
    serverRuns = true;
    pulls = [pullSource()];
    await renderPage();
    expect(called("listFleetPeers")).toBe(0);
    expect(called("listReceivedRepos")).toBe(0);
    expect(called("getReceiverServer")).toBe(0);
    expect(called("listPullSources")).toBe(1);
  });

  it("is only the way into pairing while all three are off", async () => {
    flags = { receiverEnabled: false, fleetEnabled: false, pullEnabled: false, zfsEnabled: false };
    await renderPage();
    expect(cards()).toEqual([]);
    expect(screen.getByText(en["instances.emptyTitle"]).closest('[data-glim="EmptyState"]')).toBeTruthy();
    expect(screen.getByText(en["instances.title"])).toBeTruthy();
    expect(screen.queryByTestId("net-picture")).toBeNull();
  });

  it("shows this instance with its receiving server and no role tiles while it has nodes and no group", async () => {
    flags = { receiverEnabled: false, fleetEnabled: false, pullEnabled: false, zfsEnabled: false };
    nodes = [{ id: "n1", name: "vps", createdAt: 1, adoptedAt: 2, online: true, containersCadence: "daily 02:30", filesCadence: "daily 02:30", failures: 0, anomalies: 0 }];
    await renderPage();
    expect(cards().map((c) => c.getAttribute("data-instance"))[0]).toBe("self");
    expect(Object.keys(tiles(card("self")))).toEqual([]);
    await click(within(card("self")).getByRole("button", { name: en["receiver.server.title"] }));
    const win = screen.getByRole("dialog", { name: en["receiver.server.title"] });
    expect(within(win).getByRole("button", { name: en["receiver.server.setUp"] })).toBeTruthy();
  });

  it("says so when the members could not be read", async () => {
    peersOk = false;
    await renderPage();
    expect(screen.getByText("the list is locked")).toBeTruthy();
    expect(card("self")).toBeTruthy();
  });
});

describe("keeping the grid current", () => {
  it("asks again who is connected and where the roles stand while the page is open, with no button for it", async () => {
    vi.useFakeTimers();
    await renderPage();
    const before = [called("listFleetPeers"), called("listRoles")];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FLEET_REFRESH_MS);
    });
    expect(called("listFleetPeers")).toBeGreaterThan(before[0]);
    expect(called("listRoles")).toBeGreaterThan(before[1]);
    expect(called("listDeposits")).toBe(2);
    expect(screen.queryByRole("button", { name: /poll/i })).toBeNull();
  });

  it("shows an answer the other side gave in the meantime", async () => {
    vi.useFakeTimers();
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: roleRequest() }) })];
    await renderPage();
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("waiting");
    roles = [memberRoles({ name: "DXP480T", byMember: roleSide({ receiver: allowed() }) })];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(FLEET_REFRESH_MS);
    });
    expect(tile("m1", "receiver").getAttribute("data-state")).toBe("on");
  });

  it("reads the roles again when a ZFS request was answered", async () => {
    requests = [receiveRequest({ peer: "m1" })];
    await renderPage();
    const before = called("listRoles");
    await click(within(card("m1")).getByRole("button", { name: en["fleet.details"] }));
    requests = [receiveRequest({ peer: "m1", state: "refused" })];
    vi.spyOn(await import("../lib/api"), "decideZFSReceiveRequest").mockResolvedValue({ ok: true });
    await click(within(screen.getByRole("dialog", { name: "DXP480T" })).getByRole("button", { name: en["zfs.receive.decline"] }));
    await act(async () => undefined);
    expect(called("listRoles")).toBeGreaterThan(before);
  });

  it("fetches the scorecard of a connected member once it is stale", async () => {
    const stale = NOW_S - SCORECARD_STALE_S - 1;
    peers = [
      peer({ id: "stale", memberId: "a", lastPollAt: stale }),
      peer({ id: "fresh", memberId: "b" }),
      peer({ id: "away", memberId: "c", direct: false, relay: false, lastPollAt: stale }),
      peer({ id: "off", memberId: "d", enabled: false, lastPollAt: stale }),
    ];
    await renderPage();
    expect(polled).toEqual(["stale"]);
  });
});

describe("an address with a hash", () => {
  it("sends #pairing on to Settings", async () => {
    window.location.hash = "#pairing";
    await renderPage();
    expect(screen.getByTestId("where").textContent).toBe("/settings/pairing");
  });

  it("opens the receiving server for #receiver and drops the hash, whether one runs yet or not", async () => {
    window.location.hash = "#receiver";
    await renderPage();
    const win = screen.getByRole("dialog", { name: en["receiver.server.title"] });
    expect(within(win).getByRole("button", { name: en["receiver.server.setUp"] })).toBeTruthy();
    expect(window.location.hash).toBe("");
  });

  it("opens the receiving server for #receiver while the Receiver module is off", async () => {
    window.location.hash = "#receiver";
    flags.receiverEnabled = false;
    await renderPage();
    expect(screen.getByRole("dialog", { name: en["receiver.server.title"] })).toBeTruthy();
  });

  it("shows the grid for #pull and drops the hash", async () => {
    window.location.hash = "#pull";
    await renderPage();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(card("m1")).toBeTruthy();
    expect(window.location.hash).toBe("");
  });
});
