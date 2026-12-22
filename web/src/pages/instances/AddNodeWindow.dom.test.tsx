// @vitest-environment jsdom
// Adding a node: the window shows this server's twelve words after a sign-in,
// waits until an instance of the chosen kind has joined with them, and then
// lets this server plan it: its start time, where its backups go, and the
// placement sent once Done is pressed.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { GroupState, NodeCandidate, NodeKind, NodePlacement, NodeView, ReceiverServer, ReceiverServerInput } from "../../lib/api";

const PHRASE = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about";
const GROUP = { ok: true, active: true, passwordSet: true, fortress: false, members: [], away: [] } as unknown as GroupState;
const SERVER: NodeView = {
  id: "n1",
  name: "vps-falkenstein",
  createdAt: 1,
  adoptedAt: 2,
  online: true,
  planned: false,
  containersCadence: "daily 02:30",
  filesCadence: "daily 02:30",
  failures: 0,
  anomalies: 0,
};
const COMPUTER: NodeView = { ...SERVER, id: "c1", name: "Arbeitslaptop", kind: "computer", filesCadence: "daily 12:30" };

const RECEIVER = { url: "http://192.168.1.20:8000", nodeUrl: "", nodeCa: false } as ReceiverServer;
const SET_UP: ReceiverServer = {
  containerName: "rest-server",
  folder: "user/restic",
  hostPath: "/mnt/user/restic",
  port: 8000,
  user: "home",
  host: "",
  url: "http://192.168.1.20:8000",
  createdAt: 1,
  present: true,
  check: "protected",
  checkDetail: "",
  checkedAt: 0,
  logins: [],
  nodeUrl: "",
  nodeCa: false,
};
let receiver: ReceiverServer | null = RECEIVER;
let group: GroupState = GROUP;
let nodes: NodeView[] = [];
let candidates: NodeCandidate[] = [];
const adopted: string[] = [];
const setUps: ReceiverServerInput[] = [];
const shown: (NodeKind | undefined)[] = [];
let hidden = 0;
const addresses: string[] = [];
const planned: [string, boolean][] = [];
const placed: [string, NodePlacement][] = [];
const scheduled: [string, unknown][] = [];
let placeRefusal: Record<string, unknown> | null = null;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getGroup: () => Promise.resolve(group),
    showPhrase: (forKind?: NodeKind) => {
      shown.push(forKind);
      return Promise.resolve({ ok: true, phrase: PHRASE });
    },
    hidePhrase: () => {
      hidden++;
      return Promise.resolve({ ok: true });
    },
    getReceiverServer: () => Promise.resolve({ ok: true, server: receiver }),
    setUpReceiverServer: (input: ReceiverServerInput) => {
      setUps.push(input);
      receiver = SET_UP;
      return Promise.resolve({ ok: true, server: SET_UP, password: "one-time-pw", template: "none" });
    },
    listDestinations: () => Promise.resolve({ ok: true, destinations: [] }),
    getCloudCredSets: () => Promise.resolve({ ok: true, sets: [] }),
    listNodes: () => Promise.resolve({ ok: true, nodes }),
    listNodeCandidates: () => Promise.resolve({ ok: true, candidates }),
    adoptMember: (memberId: string) => {
      adopted.push(memberId);
      return Promise.resolve({ ok: true });
    },
    setReceiverNodeAddress: (url: string) => {
      addresses.push(url);
      return Promise.resolve({ ok: true, nodeUrl: url });
    },
    setNodePlanned: (id: string, on: boolean) => {
      planned.push([id, on]);
      return Promise.resolve({ ok: true });
    },
    setNodeSchedule: (id: string, schedule: unknown) => {
      scheduled.push([id, schedule]);
      return Promise.resolve({ ok: true });
    },
    placeNode: (id: string, placement: NodePlacement) => {
      placed.push([id, placement]);
      return Promise.resolve(placeRefusal ?? { ok: true, reach: [{ domain: "containers", reached: true }], warning: "" });
    },
  };
});

const { ADOPT_POLL_MS, AddNodeWindow } = await import("./AddNodeWindow");

const button = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement;
const next = () => button(en["nodes.next"]);
const done = () => button(en["common.done"]);
let closed = 0;

/** Opens the window and takes its first step with the kind given. */
async function renderWindow(kind: "nodes.kindServerBombVault" | "nodes.kindComputer" = "nodes.kindServerBombVault") {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <AddNodeWindow onClose={() => closed++} onChanged={() => undefined} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
  fireEvent.click(screen.getByRole("radio", { name: new RegExp(en[kind]) }));
  await act(async () => {
    fireEvent.click(next());
  });
}

/** Lets the instance join and moves on to the plan step. */
async function join(node: NodeView) {
  nodes = [node];
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
  });
  await act(async () => {
    fireEvent.click(next());
  });
}

async function finish() {
  await act(async () => {
    fireEvent.click(done());
  });
}

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  group = GROUP;
  nodes = [];
  candidates = [];
  adopted.length = 0;
  shown.length = 0;
  hidden = 0;
  addresses.length = 0;
  planned.length = 0;
  placed.length = 0;
  scheduled.length = 0;
  placeRefusal = null;
  receiver = RECEIVER;
  setUps.length = 0;
  closed = 0;
});

describe("AddNodeWindow", () => {
  it("offers a computer, a server with BombVault and a ZFS server, and hands the ZFS server on", async () => {
    let zfs = 0;
    await act(async () => {
      render(
        <I18nProvider>
          <ToastProvider>
            <AddNodeWindow onClose={() => closed++} onChanged={() => undefined} onZfs={() => zfs++} />
          </ToastProvider>
        </I18nProvider>,
      );
    });
    const kinds = screen.getByRole("radiogroup", { name: en["nodes.step.kind"] });
    const tiles = within(kinds).getAllByRole("radio").map((r) => r.textContent ?? "");
    expect(tiles).toHaveLength(3);
    ["nodes.kindComputer", "nodes.kindServerBombVault", "nodes.kindZfs"].forEach((key, i) => expect(tiles[i]).toContain(en[key as keyof typeof en]));
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(en["nodes.kindZfs"]) }));
    fireEvent.click(next());
    expect(zfs).toBe(1);
    expect(screen.queryByText(en["nodes.joinServer"])).toBeNull();
  });

  it("leaves the ZFS server out when the page has no way to add one", async () => {
    await act(async () => {
      render(
        <I18nProvider>
          <ToastProvider>
            <AddNodeWindow onClose={() => closed++} onChanged={() => undefined} />
          </ToastProvider>
        </I18nProvider>,
      );
    });
    expect(within(screen.getByRole("radiogroup", { name: en["nodes.step.kind"] })).getAllByRole("radio")).toHaveLength(2);
    expect(screen.queryByRole("radio", { name: new RegExp(en["nodes.kindZfs"]) })).toBeNull();
  });

  it("shows the phrase on request, waits for the server to join and plans it with its start time", async () => {
    await renderWindow();
    expect(screen.getByText(en["nodes.joinServer"])).toBeTruthy();
    expect(screen.queryByText(/APP_KEY|NODE_HOME/)).toBeNull();
    await act(async () => {
      fireEvent.click(button(en["pairing.show"]));
    });
    expect(shown).toEqual(["server"]);
    expect(screen.getByTestId("node-phrase").textContent).toContain("about");
    expect(screen.getByTestId("node-join").textContent).toBe(en["nodes.waitingForServer"]);
    expect(next().disabled).toBe(true);

    nodes = [{ ...COMPUTER }];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(next().disabled).toBe(true);
    await join(SERVER);

    const address = screen.getByLabelText(en["nodes.address"]);
    fireEvent.change(address, { target: { value: "http://backup.example.org:8000" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.addressPlain"]);
    expect(done().disabled).toBe(true);
    fireEvent.change(address, { target: { value: "https://backup.example.org" } });
    expect(screen.queryByRole("alert")).toBeNull();

    const hour = within(screen.getByRole("group", { name: en["nodes.startAt"] })).getByRole("spinbutton", { name: "Hours" });
    fireEvent.keyDown(hour, { key: "ArrowUp" });
    fireEvent.keyDown(hour, { key: "ArrowUp" });
    await finish();
    expect(planned).toEqual([["n1", true]]);
    expect(scheduled).toEqual([["n1", { containers: "daily 04:30", files: "daily 04:30" }]]);
    expect(addresses).toEqual(["https://backup.example.org"]);
    expect(placed).toEqual([["n1", { kind: "receiver" }]]);
    expect(closed).toBe(1);
  });

  it("tells the server it expects no instance once the window that showed the words closes", async () => {
    await renderWindow();
    cleanup();
    expect(hidden).toBe(0);

    await renderWindow();
    await act(async () => {
      fireEvent.click(button(en["pairing.show"]));
    });
    cleanup();
    expect(hidden).toBe(1);
  });

  it("adopts the server that joins while it waits, and no instance that was there before or of the other kind", async () => {
    candidates = [{ memberId: "m0", name: "cellar", deployment: "container", state: "open" }];
    await renderWindow();
    candidates = [
      ...candidates,
      { memberId: "m1", name: "Arbeitslaptop", deployment: "desktop", state: "open" },
      { memberId: "m2", name: "attic", deployment: "container", state: "taken" },
      { memberId: "m3", name: "vps-falkenstein", deployment: "container", state: "open" },
    ];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(adopted).toEqual(["m3"]);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(adopted).toEqual(["m3"]);
  });

  it("adopts a server this one let go that is still in the group", async () => {
    candidates = [
      { memberId: "m0", name: "cellar", deployment: "container", state: "open" },
      { memberId: "m4", name: "vps-helsinki", deployment: "container", state: "open", released: true },
    ];
    await renderWindow();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(adopted).toEqual(["m4"]);
  });

  it("adopts a computer of the group that waits to be planned", async () => {
    candidates = [
      { memberId: "m0", name: "cellar", deployment: "container", state: "open" },
      { memberId: "m1", name: "Arbeitslaptop", deployment: "desktop", state: "open" },
    ];
    await renderWindow("nodes.kindComputer");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(adopted).toEqual(["m1"]);
  });

  it("names the joined server and lets it keep planning itself", async () => {
    await renderWindow();
    nodes = [SERVER];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(screen.getByTestId("node-join").textContent).toBe(en["nodes.joined"].replace("{name}", "vps-falkenstein"));
    await act(async () => {
      fireEvent.click(next());
    });
    fireEvent.click(screen.getByRole("switch", { name: en["nodes.planHere"] }));
    expect(screen.getByText(en["nodes.planOffNote"].replace("{name}", "vps-falkenstein"))).toBeTruthy();
    expect(screen.queryByLabelText(en["nodes.address"])).toBeNull();
    await finish();
    expect(planned).toEqual([]);
    expect(placed).toEqual([]);
    expect(closed).toBe(1);
  });

  it("asks for a sign-in password before it shows any words", async () => {
    group = { ...GROUP, passwordSet: false };
    await renderWindow();
    expect(screen.getByText(en["nodes.phraseNeedsPassword"])).toBeTruthy();
    expect(screen.queryByRole("button", { name: en["pairing.show"] })).toBeNull();
  });

  it("makes the phrase here when this server is in no group yet", async () => {
    group = { ...GROUP, active: false };
    await renderWindow();
    expect(screen.getByText(en["nodes.phraseNone"])).toBeTruthy();
    expect(button(en["pairing.create"])).toBeTruthy();
  });

  it("adds a computer with the phrase alone, its folders alone on the schedule and no way to keep backups on it", async () => {
    await renderWindow("nodes.kindComputer");
    expect(screen.getByText(en["nodes.joinComputer"])).toBeTruthy();
    await act(async () => {
      fireEvent.click(button(en["pairing.show"]));
    });
    expect(shown).toEqual(["computer"]);
    expect(screen.getByTestId("node-join").textContent).toBe(en["nodes.waitingForComputer"]);

    nodes = [SERVER];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(next().disabled).toBe(true);
    await join(COMPUTER);
    expect(screen.queryByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) })).toBeNull();

    const address = screen.getByLabelText(en["nodes.address"]);
    fireEvent.change(address, { target: { value: "http://192.168.1.20:8000" } });
    expect(screen.getByTestId("node-away-warning").textContent).toBe(en["nodes.awayWarning"].replace("{address}", "http://192.168.1.20:8000"));
    fireEvent.change(address, { target: { value: "https://backup.example.org" } });
    expect(screen.queryByTestId("node-away-warning")).toBeNull();

    await finish();
    expect(planned).toEqual([["c1", true]]);
    expect(scheduled).toEqual([["c1", { files: "daily 12:30" }]]);
  });

  it("sets up the receiving server from the plan step and goes on placing the node there", async () => {
    receiver = null;
    await renderWindow();
    await join(SERVER);
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toReceiver"]}`) }));
    expect(screen.getByText(en["nodes.noReceiver"])).toBeTruthy();

    await act(async () => {
      fireEvent.click(button(en["receiver.server.setUp"]));
    });
    const form = screen.getByRole("dialog", { name: en["receiver.server.setUp"] });
    expect(within(form).getByText(en["nodes.receiverLead"])).toBeTruthy();
    fireEvent.change(within(form).getByPlaceholderText("user/restic"), { target: { value: "user/restic" } });
    await act(async () => {
      fireEvent.click(within(form).getByRole("button", { name: en["receiver.server.startContinue"] }));
    });
    expect(setUps).toEqual([{ folder: "user/restic", port: 8000, host: "" }]);

    const server = screen.getByRole("dialog", { name: en["receiver.server.title"] });
    await act(async () => {
      fireEvent.click(within(server).getByRole("button", { name: en["common.done"] }));
    });
    expect(screen.queryByRole("dialog", { name: en["receiver.server.title"] })).toBeNull();
    expect(screen.queryByText(en["nodes.noReceiver"])).toBeNull();
    fireEvent.change(screen.getByLabelText(en["nodes.address"]), { target: { value: "https://backup.example.org" } });
    expect(done().disabled).toBe(false);
  });

  it("pictures each placement and sets only the one that is taken in motion", async () => {
    await renderWindow();
    await join(SERVER);
    const moving = () => [...document.querySelectorAll(".glim-place-on")].map((p) => p.getAttribute("data-placement-picture"));
    for (const kind of ["receiver", "location", "node"]) {
      expect(document.querySelector(`[role="radio"] [data-placement-picture="${kind}"] svg[aria-hidden="true"]`)).toBeTruthy();
    }
    expect(moving()).toEqual(["receiver"]);
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    expect(moving()).toEqual(["node"]);
  });

  it("keeps the address and the certificate apart by room alone, with no line between", async () => {
    await renderWindow();
    await join(SERVER);
    const row = (label: string) => screen.getByLabelText(label).closest(".glim-form-row")!;
    const address = row(en["nodes.address"]);
    expect(address.parentElement).toBe(row(en["nodes.certificate"]).parentElement);
    expect(address.parentElement!.className).not.toMatch(/divide-/);
  });

  it("lets a node keep its own backups at the address this instance fetches them from", async () => {
    await renderWindow();
    await join(SERVER);
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    expect(screen.getByText(en["nodes.portNote"])).toBeTruthy();
    expect(done().disabled).toBe(true);

    const address = screen.getByLabelText(en["nodes.nodeAddress"]);
    fireEvent.change(address, { target: { value: "http://203.0.113.7:8000" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.fetchPlain"]);
    expect(done().disabled).toBe(true);
    fireEvent.change(address, { target: { value: "https://203.0.113.7:8443/backups" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.addressForm"]);
    fireEvent.change(address, { target: { value: "https://203.0.113.7:8443" } });
    expect(screen.queryByRole("alert")).toBeNull();
    await finish();
    expect(addresses).toEqual([]);
    expect(placed).toEqual([["n1", { kind: "node", address: "https://203.0.113.7:8443" }]]);
  });

  it("says which port to open when this instance cannot reach the node's rest-server", async () => {
    placeRefusal = { ok: false, code: "node-rest-unreachable", error: "dial tcp: i/o timeout", address: "https://203.0.113.7:8000", port: "8000", seconds: 30 };
    await renderWindow();
    await join(SERVER);
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    fireEvent.change(screen.getByLabelText(en["nodes.nodeAddress"]), { target: { value: "https://203.0.113.7:8000" } });
    await finish();
    expect(screen.getByRole("alert").textContent).toBe(
      en["nodes.restUnreachable"].replace("{address}", "https://203.0.113.7:8000").replace("{seconds}", "30").replace("{port}", "8000"),
    );
    expect(closed).toBe(0);
  });

  it("says the node is still downloading its rest-server when that holds the placement up", async () => {
    placeRefusal = { ok: false, code: "node-rest-pulling", error: "the node is still downloading the rest-server image" };
    await renderWindow();
    await join(SERVER);
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    fireEvent.change(screen.getByLabelText(en["nodes.nodeAddress"]), { target: { value: "https://203.0.113.7:8000" } });
    await finish();
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.restPulling"]);
  });
});
