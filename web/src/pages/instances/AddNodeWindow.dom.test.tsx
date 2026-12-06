// @vitest-environment jsdom
// Adding a node: the name makes its APP_KEY, the placement step refuses plain
// http to a public address in place, the last step shows the compose file of a
// server or the pairing code of a computer and waits for the node, and once it
// answers the node is told where its backups go.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { NodePlacement, NodeView, ReceiverServer, ReceiverServerInput } from "../../lib/api";

const NODE: NodeView = { id: "n1", name: "vps-falkenstein", createdAt: 1, adoptedAt: 0, online: false, containersCadence: "daily 02:30", filesCadence: "daily 02:30", failures: 0, anomalies: 0 };
const COMPOSE = { MODE: "node", APP_KEY: "a".repeat(64), NODE_HOME: "bvhome1.xyz", NODE_NAME: "vps-falkenstein" };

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
const setUps: ReceiverServerInput[] = [];
const added: string[] = [];
const kinds: string[] = [];
const PAIRING = "bvnode1.eyJob21lIjoidG93ZXIifQ";
const addresses: string[] = [];
const placed: [string, NodePlacement][] = [];
const scheduled: [string, unknown][] = [];
let refusal: { ok: false; code: string } | null = null;
let placeRefusal: Record<string, unknown> | null = null;
let adoptedAt = 0;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getReceiverServer: () => Promise.resolve({ ok: true, server: receiver }),
    setUpReceiverServer: (input: ReceiverServerInput) => {
      setUps.push(input);
      receiver = SET_UP;
      return Promise.resolve({ ok: true, server: SET_UP, password: "one-time-pw", template: "none" });
    },
    listDestinations: () => Promise.resolve({ ok: true, destinations: [] }),
    getCloudCredSets: () => Promise.resolve({ ok: true, sets: [] }),
    addNode: (name: string, kind = "server") => {
      added.push(name);
      kinds.push(kind);
      const pairing = kind === "computer" ? { pairing: PAIRING } : {};
      return Promise.resolve(refusal ?? { ok: true, node: { ...NODE, name, kind }, compose: COMPOSE, ...pairing });
    },
    listNodes: () => Promise.resolve({ ok: true, nodes: [{ ...NODE, adoptedAt }] }),
    setReceiverNodeAddress: (url: string) => {
      addresses.push(url);
      return Promise.resolve({ ok: true, nodeUrl: url });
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

const next = () => screen.getByRole("button", { name: en["nodes.next"] }) as HTMLButtonElement;

/** Opens the window and takes its first step with the kind given. */
async function renderWindow(kind: "nodes.kindServer" | "nodes.kindComputer" = "nodes.kindServer") {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <AddNodeWindow onClose={() => undefined} onChanged={() => undefined} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
  fireEvent.click(screen.getByRole("radio", { name: new RegExp(en[kind]) }));
  await act(async () => {
    fireEvent.click(next());
  });
}

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  added.length = 0;
  kinds.length = 0;
  addresses.length = 0;
  placed.length = 0;
  scheduled.length = 0;
  refusal = null;
  placeRefusal = null;
  adoptedAt = 0;
  receiver = RECEIVER;
  setUps.length = 0;
});

describe("AddNodeWindow", () => {
  it("adds a node with its start time, places it on the receiver once it answers, and ticks green", async () => {
    await renderWindow();
    expect(next().disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: " vps-falkenstein " } });
    await act(async () => {
      fireEvent.click(next());
    });
    expect(added).toEqual(["vps-falkenstein"]);

    const address = screen.getByLabelText(en["nodes.address"]);
    fireEvent.change(address, { target: { value: "http://backup.example.org:8000" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.addressPlain"]);
    expect(next().disabled).toBe(true);

    fireEvent.change(address, { target: { value: "https://backup.example.org" } });
    expect(screen.queryByRole("alert")).toBeNull();
    const startAt = screen.getByRole("button", { name: `${en["nodes.startAt"]}: 02:30` });
    fireEvent.click(startAt);
    fireEvent.click(within(screen.getByRole("listbox", { name: en["timePicker.hour"] })).getByRole("option", { name: "04" }));
    await act(async () => {
      fireEvent.click(next());
    });
    expect(addresses).toEqual(["https://backup.example.org"]);
    expect(scheduled).toEqual([["n1", { containers: "daily 04:30", files: "daily 04:30" }]]);

    expect(screen.getByTestId("node-compose").textContent).toContain(`APP_KEY: "${COMPOSE.APP_KEY}"`);
    expect(screen.getByTestId("node-adoption").textContent).toContain(en["nodes.waitingFor"].replace("{name}", "vps-falkenstein"));
    expect(placed).toEqual([]);

    adoptedAt = 2;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    const status = screen.getByTestId("node-adoption").textContent;
    expect(status).toContain(en["nodes.online"].replace("{name}", "vps-falkenstein"));
    expect(status).toContain(en["nodes.placed"].replace("{target}", "https://backup.example.org"));
    expect(placed).toEqual([["n1", { kind: "receiver" }]]);
  });

  it("adds a computer with a pairing code, its folders alone on the schedule and no way to keep backups on it", async () => {
    await renderWindow("nodes.kindComputer");
    expect(screen.getByText(en["nodes.computerNameIntro"])).toBeTruthy();
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "Arbeitslaptop" } });
    await act(async () => {
      fireEvent.click(next());
    });
    expect(kinds).toEqual(["computer"]);
    expect(screen.queryByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) })).toBeNull();

    const address = screen.getByLabelText(en["nodes.address"]);
    fireEvent.change(address, { target: { value: "http://192.168.1.20:8000" } });
    expect(screen.getByTestId("node-away-warning").textContent).toBe(en["nodes.awayWarning"].replace("{address}", "http://192.168.1.20:8000"));
    fireEvent.change(address, { target: { value: "https://backup.example.org" } });
    expect(screen.queryByTestId("node-away-warning")).toBeNull();

    await act(async () => {
      fireEvent.click(next());
    });
    expect(scheduled).toEqual([["n1", { files: "daily 02:30" }]]);
    expect(screen.getByTestId("node-pairing").textContent).toContain(PAIRING);
    expect(screen.queryByTestId("node-compose")).toBeNull();
    expect(screen.getByRole("button", { name: en["nodes.downloadWindows"] })).toBeTruthy();
    expect(screen.getByRole("button", { name: en["nodes.downloadLinux"] })).toBeTruthy();
    expect(screen.getByTestId("node-adoption").textContent).toContain(en["nodes.waitingForPair"].replace("{name}", "Arbeitslaptop"));
  });

  it("sets up the receiving server from the placement step and goes on placing the node there", async () => {
    receiver = null;
    await renderWindow();
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "vps" } });
    await act(async () => {
      fireEvent.click(next());
    });
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toReceiver"]}`) }));
    expect(screen.getByText(en["nodes.noReceiver"])).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["receiver.server.setUp"] }));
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
    expect(next().disabled).toBe(false);
  });

  it("pictures each placement and sets only the one that is taken in motion", async () => {
    await renderWindow();
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "vps" } });
    await act(async () => {
      fireEvent.click(next());
    });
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
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "vps" } });
    await act(async () => {
      fireEvent.click(next());
    });
    const row = (label: string) => screen.getByLabelText(label).closest(".glim-form-row")!;
    const address = row(en["nodes.address"]);
    expect(address.parentElement).toBe(row(en["nodes.certificate"]).parentElement);
    expect(address.parentElement!.className).not.toMatch(/divide-/);
  });

  it("lets a node keep its own backups at the address this instance fetches them from", async () => {
    await renderWindow();
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "vps" } });
    await act(async () => {
      fireEvent.click(next());
    });
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    expect(screen.getByText(en["nodes.portNote"])).toBeTruthy();
    expect(next().disabled).toBe(true);

    const address = screen.getByLabelText(en["nodes.nodeAddress"]);
    fireEvent.change(address, { target: { value: "http://203.0.113.7:8000" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.fetchPlain"]);
    expect(next().disabled).toBe(true);
    fireEvent.change(address, { target: { value: "https://203.0.113.7:8443/backups" } });
    expect(screen.getByRole("alert").textContent).toBe(en["nodes.addressForm"]);
    fireEvent.change(address, { target: { value: "https://203.0.113.7:8443" } });
    expect(screen.queryByRole("alert")).toBeNull();
    await act(async () => {
      fireEvent.click(next());
    });
    expect(addresses).toEqual([]);
    expect(screen.getByTestId("node-adoption").textContent).toContain(en["nodes.placementLaterOnNode"].replace("{target}", "https://203.0.113.7:8443"));

    adoptedAt = 2;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(screen.getByTestId("node-adoption").textContent).toContain(en["nodes.placedOnNode"].replace("{target}", "https://203.0.113.7:8443"));
    expect(placed).toEqual([["n1", { kind: "node", address: "https://203.0.113.7:8443" }]]);
  });

  it("says which port to open when this instance cannot reach the node's rest-server", async () => {
    placeRefusal = { ok: false, code: "node-rest-unreachable", error: "dial tcp: i/o timeout", address: "https://203.0.113.7:8000", port: "8000", seconds: 30 };
    await renderWindow();
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "vps" } });
    await act(async () => {
      fireEvent.click(next());
    });
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    fireEvent.change(screen.getByLabelText(en["nodes.nodeAddress"]), { target: { value: "https://203.0.113.7:8000" } });
    await act(async () => {
      fireEvent.click(next());
    });
    adoptedAt = 2;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(screen.getByTestId("node-adoption").textContent).toContain(
      en["nodes.restUnreachable"].replace("{address}", "https://203.0.113.7:8000").replace("{seconds}", "30").replace("{port}", "8000"),
    );
  });

  it("says the node is still downloading its rest-server when that holds the placement up", async () => {
    placeRefusal = { ok: false, code: "node-rest-pulling", error: "the node is still downloading the rest-server image" };
    await renderWindow();
    fireEvent.change(screen.getByLabelText(en["nodes.step.name"]), { target: { value: "vps" } });
    await act(async () => {
      fireEvent.click(next());
    });
    fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${en["nodes.toNode"]}`) }));
    fireEvent.change(screen.getByLabelText(en["nodes.nodeAddress"]), { target: { value: "https://203.0.113.7:8000" } });
    await act(async () => {
      fireEvent.click(next());
    });
    adoptedAt = 2;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ADOPT_POLL_MS);
    });
    expect(screen.getByTestId("node-adoption").textContent).toContain(en["nodes.restPulling"]);
  });
});
