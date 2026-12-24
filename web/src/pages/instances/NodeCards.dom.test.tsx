// @vitest-environment jsdom
// A node's card says whether it is there, what it runs and where its backups
// go, when each section backs up, and carries Edit placement, Rejoin and
// Release. A node that has not answered yet cannot be placed, and one being
// released has no actions. A computer's card carries its system, when it last
// backed up and what holds its backup back, plans its folders alone, and
// says whether this server plans it at all.
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";
import type { NodeCandidate, NodeView } from "../../lib/api";

const released: string[] = [];
const shown: unknown[] = [];
const planned: { id: string; on: boolean }[] = [];
const scheduled: { id: string; schedule: unknown }[] = [];
const onward: { id: string; on: boolean }[] = [];
const placed: string[] = [];
const replaced: { id: string; memberId: string }[] = [];
let candidates: NodeCandidate[] = [];
let replaceRefusal: string | null = null;
let told = true;
let scheduleRefused = false;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    releaseNode: (id: string) => {
      released.push(id);
      return Promise.resolve({ ok: true, told });
    },
    setNodeSchedule: (id: string, schedule: unknown) => {
      scheduled.push({ id, schedule });
      return Promise.resolve(scheduleRefused ? { ok: false, error: "the node is gone" } : { ok: true });
    },
    setNodeCopyOnward: (id: string, on: boolean) => {
      onward.push({ id, on });
      return Promise.resolve({ ok: true });
    },
    placeNode: (id: string) => {
      placed.push(id);
      return Promise.resolve({ ok: true, reach: [] });
    },
    getReceiverServer: () => Promise.resolve({ ok: true, server: { nodeUrl: "https://backup.example.org" } }),
    listDestinations: () => Promise.resolve({ ok: true, destinations: [] }),
    getCloudCredSets: () => Promise.resolve({ ok: true, sets: [] }),
    getGroup: () => Promise.resolve({ ok: true, active: true, passwordSet: true, fortress: false, members: [], away: [] }),
    showPhrase: (forKind?: string) => {
      shown.push(forKind);
      return Promise.resolve({ ok: true, phrase: PHRASE });
    },
    listNodeCandidates: () => Promise.resolve({ ok: true, candidates }),
    replaceNode: (id: string, memberId: string) => {
      replaced.push({ id, memberId });
      return Promise.resolve(replaceRefusal ? { ok: false, error: replaceRefusal } : { ok: true });
    },
    setNodePlanned: (id: string, on: boolean) => {
      planned.push({ id, on });
      return Promise.resolve({ ok: true });
    },
  };
});

const { NodeCards } = await import("./NodeCards");
const { REJOIN_POLL_MS } = await import("./NodePhrase");

const PHRASE = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about";

const online: NodeView = {
  id: "n1",
  name: "vps-falkenstein",
  createdAt: 1_700_000_000,
  adoptedAt: 1_700_000_100,
  placement: "receiver",
  placementTarget: "https://backup.example.org",
  online: true,
  version: "v10.5.0",
  containersCadence: "daily 02:00",
  filesCadence: "off",
  failures: 0,
  anomalies: 0,
};

let changed = 0;

async function renderCards(nodes: NodeView[]) {
  await act(async () => {
    render(
      <I18nProvider>
        <ToastProvider>
          <NodeCards nodes={nodes} firstIndex={1} onChanged={() => changed++} />
        </ToastProvider>
      </I18nProvider>,
    );
  });
}

const card = (id: string) => document.querySelector(`[data-instance="node:${id}"]`) as HTMLElement;

afterEach(() => {
  cleanup();
  released.length = 0;
  shown.length = 0;
  planned.length = 0;
  scheduled.length = 0;
  onward.length = 0;
  placed.length = 0;
  told = true;
  replaced.length = 0;
  candidates = [];
  replaceRefusal = null;
  vi.useRealTimers();
  scheduleRefused = false;
  changed = 0;
  localStorage.clear();
});

describe("NodeCards", () => {
  it("shows an online node with its version and where its backups go", async () => {
    await renderCards([online]);
    const c = within(card("n1"));
    expect(c.getByText("vps-falkenstein")).toBeTruthy();
    expect(c.getByText(en["instances.connected"])).toBeTruthy();
    expect(c.getByText("v10.5.0")).toBeTruthy();
    expect(c.getByText("backup.example.org")).toBeTruthy();
    expect(c.getByText(en["nodes.fig.receiver"])).toBeTruthy();
    expect((c.getByRole("button", { name: en["nodes.editPlacement"] }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("says what it is in the caption under its name, as every instance card does, and not beside its state", async () => {
    await renderCards([online]);
    const c = card("n1");
    const kind = c.querySelector(".glim-eyebrow") as HTMLElement;
    expect(kind.textContent).toBe(`${en["nodes.kindServer"]}${online.os ? ` · ${online.os}` : ""}`);
    expect(kind.previousElementSibling?.textContent).toContain("vps-falkenstein");
    expect(within(c).getByText(en["instances.connected"]).parentElement?.contains(kind)).toBe(false);
  });

  it("shows a node that keeps its own backups with the address they are fetched from", async () => {
    await renderCards([{ ...online, placement: "node", placementTarget: "https://203.0.113.7:8443" }]);
    const c = within(card("n1"));
    expect(c.getByText(en["nodes.fig.onNode"])).toBeTruthy();
    expect(c.getByText("203.0.113.7:8443")).toBeTruthy();
  });

  it("shows where the copies of a node go while it follows this instance's copies", async () => {
    await renderCards([{ ...online, copyOnward: true, copiesTo: ["B2", "Hetzner"] }, { ...online, id: "n2", copyOnward: true }, { ...online, id: "n3" }]);
    const c = within(card("n1"));
    expect(c.getByText(en["nodes.fig.copiesTo"])).toBeTruthy();
    expect(c.getByText("B2, Hetzner")).toBeTruthy();
    expect(within(card("n2")).getByText(en["nodes.copiesNowhere"])).toBeTruthy();
    expect(within(card("n3")).queryByText(en["nodes.fig.copiesTo"])).toBeNull();
  });

  it("counts the errors and the anomalies of a node in badges beside its state", async () => {
    await renderCards([{ ...online, failures: 1, anomalies: 3 }, { ...online, id: "n2" }]);
    const c = within(card("n1"));
    expect(c.getByText(`${en["dashboard.statErrors"]}: 1`).className).toContain("statusFail");
    expect(c.getByText(`${en["nav.anomalies"]}: 3`).className).toContain("statusWarn");
    expect(card("n2").textContent).not.toMatch(new RegExp(`${en["dashboard.statErrors"]}|${en["nav.anomalies"]}`));
  });

  async function openPlacementAndFlip() {
    await renderCards([online]);
    await act(async () => {
      fireEvent.click(within(card("n1")).getByRole("button", { name: en["nodes.editPlacement"] }));
    });
    const toggle = await screen.findByRole("switch", { name: en["nodes.copyOnward"] });
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    await act(async () => {
      fireEvent.click(toggle);
    });
    expect(onward).toEqual([]);
  }

  it("saves the copies off site with Save under Edit placement, without placing the node again", async () => {
    await openPlacementAndFlip();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["settings.save"] }));
    });
    expect(onward).toEqual([{ id: "n1", on: true }]);
    expect(placed).toEqual([]);
    expect(changed).toBe(1);
    expect(screen.queryByRole("switch", { name: en["nodes.copyOnward"] })).toBeNull();
  });

  it("places a node again with Save when nothing in Edit placement changed", async () => {
    await renderCards([online]);
    await act(async () => {
      fireEvent.click(within(card("n1")).getByRole("button", { name: en["nodes.editPlacement"] }));
    });
    await screen.findByRole("switch", { name: en["nodes.copyOnward"] });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["settings.save"] }));
    });
    expect(placed).toEqual(["n1"]);
    expect(onward).toEqual([]);
  });

  it("drops the copies off site when Edit placement is cancelled", async () => {
    await openPlacementAndFlip();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: en["common.cancel"] }));
    });
    expect(onward).toEqual([]);
    expect(placed).toEqual([]);
    expect(changed).toBe(0);
  });

  it("says when an away node was last seen", async () => {
    const lastSeen = Math.floor(Date.now() / 1000) - 7200;
    await renderCards([{ ...online, online: false, lastSeen, version: undefined }]);
    const c = within(card("n1"));
    expect(c.getByText(en["instances.inactive"])).toBeTruthy();
    expect(c.getByText(/^Last seen /)).toBeTruthy();
  });

  it("waits for a node that has not answered and cannot place it yet", async () => {
    await renderCards([{ ...online, adoptedAt: 0, placement: undefined, placementTarget: undefined, online: false }]);
    const c = within(card("n1"));
    expect(c.getByText(en["nodes.waiting"])).toBeTruthy();
    expect(c.getByText(en["nodes.notPlaced"])).toBeTruthy();
    expect((c.getByRole("button", { name: en["nodes.editPlacement"] }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows a node being released as such, without actions", async () => {
    await renderCards([{ ...online, state: "releasing", online: false }]);
    const c = within(card("n1"));
    expect(c.getByText(en["nodes.releasing"])).toBeTruthy();
    expect(c.queryByRole("button", { name: en["nodes.release"] })).toBeNull();
  });

  it("releases a node on the second press, after saying it backs up nothing then, and says when it is away", async () => {
    told = false;
    await renderCards([online]);
    fireEvent.click(within(card("n1")).getByRole("button", { name: en["nodes.release"] }));
    expect(released).toEqual([]);
    expect(within(card("n1")).getByText(en["nodes.releaseWarn"])).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(card("n1")).getByRole("button", { name: /Really release vps-falkenstein\?/ }));
    });
    expect(released).toEqual(["n1"]);
    expect(changed).toBe(1);
    expect(screen.getByText(en["nodes.releaseLater"].replace("{name}", "vps-falkenstein"))).toBeTruthy();
  });

  it("saves a section's schedule as soon as it changes", async () => {
    await renderCards([online]);
    const c = within(card("n1"));
    const containers = c.getByRole("button", { name: new RegExp(`^${en["nav.containers"]}:`) });
    expect(containers.textContent).toContain("2:00");
    fireEvent.click(containers);
    await act(async () => {
      fireEvent.click(screen.getByRole("tab", { name: en["cadence.off"] }));
    });
    expect(scheduled).toEqual([{ id: "n1", schedule: { containers: "off" } }]);
    expect(changed).toBe(1);
    expect(c.getByRole("button", { name: new RegExp(`^${en["nav.containers"]}:`) }).textContent).toContain(en["cadence.off"]);
  });

  it("goes back to the stored schedule when the save fails", async () => {
    scheduleRefused = true;
    await renderCards([online]);
    const c = within(card("n1"));
    fireEvent.click(c.getByRole("button", { name: new RegExp(`^${en["nav.containers"]}:`) }));
    await act(async () => {
      fireEvent.click(screen.getByRole("tab", { name: en["cadence.off"] }));
    });
    expect(screen.getByText("the node is gone")).toBeTruthy();
    expect(c.getByRole("button", { name: new RegExp(`^${en["nav.containers"]}:`) }).textContent).toContain("2:00");
  });

  it("shows the phrase again on Rejoin, with no compose values or key", async () => {
    await renderCards([online]);
    await act(async () => {
      fireEvent.click(within(card("n1")).getByRole("button", { name: en["nodes.rejoin"] }));
    });
    const dialog = screen.getByRole("dialog", { name: en["nodes.rejoin"] });
    expect(within(dialog).getByText(en["nodes.rejoinIntro"].replace("{name}", "vps-falkenstein"))).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole("button", { name: en["pairing.show"] }));
    });
    expect(shown).toEqual(["server"]);
    expect(within(dialog).getByTestId("node-phrase").textContent).toContain("about");
    expect(dialog.textContent).not.toMatch(/APP_KEY|NODE_HOME|bvnode1/);
  });

  it("takes the instance set up anew that joins while Connect again waits as the node it replaces", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    candidates = [{ memberId: "m0", name: "cellar", deployment: "container", state: "open" }];
    await renderCards([{ ...online, online: false }]);
    await act(async () => {
      fireEvent.click(within(card("n1")).getByRole("button", { name: en["nodes.rejoin"] }));
    });
    candidates = [
      ...candidates,
      { memberId: "m1", name: "Arbeitslaptop", deployment: "desktop", state: "open" },
      { memberId: "m5", name: "vps-falkenstein", deployment: "container", state: "open" },
    ];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(REJOIN_POLL_MS);
    });
    expect(replaced).toEqual([{ id: "n1", memberId: "m5" }]);
    expect(screen.queryByRole("dialog", { name: en["nodes.rejoin"] })).toBeNull();
    expect(changed).toBe(1);
  });

  it("says why Connect again could not take the instance and does not ask it again", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    replaceRefusal = "the node is still there";
    await renderCards([{ ...online, online: false }]);
    await act(async () => {
      fireEvent.click(within(card("n1")).getByRole("button", { name: en["nodes.rejoin"] }));
    });
    candidates = [{ memberId: "m5", name: "vps-falkenstein", deployment: "container", state: "open" }];
    await act(async () => {
      await vi.advanceTimersByTimeAsync(REJOIN_POLL_MS);
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(REJOIN_POLL_MS);
    });
    const dialog = screen.getByRole("dialog", { name: en["nodes.rejoin"] });
    expect(within(dialog).getByRole("alert").textContent).toBe("the node is still there");
    expect(replaced).toEqual([{ id: "n1", memberId: "m5" }]);
  });

  it("shows a computer with its system, its last backup, why it waits and its folders alone", async () => {
    const laptop: NodeView = {
      ...online,
      id: "c1",
      name: "Arbeitslaptop",
      kind: "computer",
      os: "Windows 11",
      waiting: "battery",
      lastBackup: Math.floor(Date.now() / 1000) - 2 * 3600,
      filesCadence: "daily 12:30",
    };
    await renderCards([laptop]);
    const card = document.querySelector('[data-instance="node:c1"]') as HTMLElement;
    expect(card.querySelector(".glim-eyebrow")?.textContent).toBe(`${en["mcp.kindDesktop"]} · Windows 11`);
    expect(within(card).getByText(en["nodes.fig.lastBackup"])).toBeTruthy();
    expect(card.querySelector('[data-node-waiting="battery"]')?.textContent).toContain(en["nodes.wait.battery"]);
    const schedule = within(card).getByTestId("node-schedule");
    expect(within(schedule).getByText(en["nav.files"])).toBeTruthy();
    expect(within(schedule).queryByText(en["nav.containers"])).toBeNull();

    expect(card.querySelector("[data-plan-switch]")?.getAttribute("data-plan-switch")).toBe("on");
  });

  const joined: NodeView = { ...online, id: "c2", name: "Arbeitslaptop", kind: "computer", os: "Windows 11", planned: false, placement: undefined, placementTarget: undefined };

  it("shows a computer that plans itself without a schedule or a placement, and lets this server take over", async () => {
    await renderCards([joined]);
    const c = card("c2");
    expect(within(c).getByText(en["nodes.ownPlan"])).toBeTruthy();
    expect(within(c).queryByTestId("node-schedule")).toBeNull();
    expect(within(c).queryByRole("button", { name: en["nodes.editPlacement"] })).toBeNull();
    expect(c.querySelector("[data-plan-switch]")?.getAttribute("data-plan-switch")).toBe("off");

    await act(async () => {
      fireEvent.click(within(c).getByRole("switch", { name: en["nodes.planHere"] }));
    });
    expect(planned).toEqual([{ id: "c2", on: true }]);
    expect(changed).toBe(1);
    expect(await screen.findByRole("switch", { name: en["nodes.copyOnward"] })).toBeTruthy();
  });

  it("lets this server plan a server that joined with the phrase and plans itself", async () => {
    await renderCards([{ ...online, id: "s2", name: "vps-helsinki", kind: "server", paired: "phrase", planned: false, placement: undefined, placementTarget: undefined }]);
    const c = card("s2");
    expect(within(c).getByText(en["nodes.ownPlan"])).toBeTruthy();
    expect(c.querySelector("[data-plan-switch]")?.getAttribute("data-plan-switch")).toBe("off");
    await act(async () => {
      fireEvent.click(within(c).getByRole("switch", { name: en["nodes.planHere"] }));
    });
    expect(planned).toEqual([{ id: "s2", on: true }]);
  });

  it("shows that a server which took a lost node's place waits to be planned", async () => {
    await renderCards([{ ...online, id: "s3", name: "vps-new", kind: "server", paired: "phrase", planned: false, waiting: "plan" }]);
    const c = card("s3");
    expect(c.querySelector('[data-node-waiting="plan"]')?.textContent).toContain(en["nodes.wait.plan"]);
    expect(c.querySelector("[data-plan-switch]")?.getAttribute("data-plan-switch")).toBe("off");
  });

  it("keeps the switch off the card of a node paired by its compose file", async () => {
    await renderCards([{ ...online, kind: "server", paired: "compose", planned: true }]);
    expect(card("n1").querySelector("[data-plan-switch]")).toBeNull();
  });

  it("asks before this server stops planning a computer", async () => {
    await renderCards([{ ...joined, planned: true, placement: "receiver", placementTarget: "https://backup.example.org" }]);
    const toggle = within(card("c2")).getByRole("switch", { name: en["nodes.planHere"] });
    fireEvent.click(toggle);
    expect(planned).toEqual([]);
    expect(within(card("c2")).getByText(en["nodes.planStopAsk"].replace("{name}", "Arbeitslaptop"))).toBeTruthy();
    await act(async () => {
      fireEvent.click(toggle);
    });
    expect(planned).toEqual([{ id: "c2", on: false }]);
  });
});
