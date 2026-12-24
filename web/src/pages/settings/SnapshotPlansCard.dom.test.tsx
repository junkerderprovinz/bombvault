// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import type { HostSnapPlan, HostSnapPlanInput, runHostSnapshotPlan } from "../../lib/api";
import { I18nProvider, en } from "../../lib/i18n";
import { ToastProvider } from "../../lib/toast";

const PLAN: HostSnapPlan = {
  id: "p1",
  kind: "zfs",
  fs: "",
  source: "bvtest/docs",
  cadence: "daily 03:00",
  keep: 7,
  recursive: false,
  skipAsleep: true,
  enabled: true,
  lastRunAt: 0,
  lastCode: "",
  lastDetail: "",
};

let plans: HostSnapPlan[] = [PLAN];
const sent: HostSnapPlanInput[] = [];
const deleted: string[] = [];
let held: Promise<void> = Promise.resolve();
type RunAnswer = Awaited<ReturnType<typeof runHostSnapshotPlan>>;
let run: Promise<RunAnswer> = Promise.resolve({ ok: true, result: { code: "ok", removed: [] } });

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  listHostSnapshotPlans: () => Promise.resolve({ ok: true, plans }),
  listHostSnapshots: () =>
    Promise.resolve({
      ok: true,
      sources: [{ kind: "zfs", source: "tank/new", group: "tank", usedBytes: 0, newSinceLatestBytes: 0, canRecursive: true, canCreate: true }],
    }),
  addHostSnapshotPlan: (input: HostSnapPlanInput) => {
    sent.push(input);
    return Promise.resolve({ ok: true, plan: { ...PLAN, ...input, id: "p2" } });
  },
  updateHostSnapshotPlan: async (id: string, input: HostSnapPlanInput) => {
    sent.push(input);
    await held;
    return { ok: true, plan: { ...PLAN, ...input, id } };
  },
  runHostSnapshotPlan: () => run,
  deleteHostSnapshotPlan: (id: string) => {
    deleted.push(id);
    return Promise.resolve({ ok: true });
  },
  openedAsPairedPhone: () => false,
}));

const { SnapshotPlansCard } = await import("./SnapshotPlansCard");

async function show() {
  await act(async () => {
    render(
      <MemoryRouter>
        <I18nProvider>
          <ToastProvider>
            <SnapshotPlansCard hueIndex={0} />
          </ToastProvider>
        </I18nProvider>
      </MemoryRouter>
    );
  });
  return screen.getAllByRole("listitem")[0];
}

function edit(plan: HTMLElement) {
  fireEvent.click(within(plan).getByRole("button", { name: en["common.edit"] }));
  return screen.getByRole("dialog");
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  plans = [PLAN];
  sent.length = 0;
  deleted.length = 0;
  held = Promise.resolve();
  run = Promise.resolve({ ok: true, result: { code: "ok", removed: [] } });
});

describe("a snapshot schedule", () => {
  it("leads with its target and a line on its plan", async () => {
    const plan = await show();
    const lines = [...plan.querySelectorAll("[data-plan-head] > *")].map((e) => e.textContent);
    expect(lines).toEqual([`${en["hostSnap.kind.zfs"]}: bvtest/docs`, `Daily at 03:00 · ${en["hostSnap.plans.keep"]}: 7`]);
  });

  it("says when it is switched off instead of when it runs", async () => {
    plans = [{ ...PLAN, enabled: false }];
    const plan = await show();
    expect(plan.querySelector("[data-plan-head]")?.textContent).toContain(en["jobs.notScheduled"]);
  });

  it("ends with its buttons, after every field", async () => {
    const plan = await show();
    const controls = within(plan).getAllByRole("button").concat(within(plan).getAllByRole("switch"));
    const order = [...plan.querySelectorAll("button, [role=switch]")].filter((e) => controls.includes(e as HTMLElement));
    const names = order.map((e) => e.getAttribute("aria-label") ?? e.textContent);
    expect(names.slice(-2)).toEqual([en["hostSnap.plans.runNow"], en["hostSnap.plans.remove"]]);
  });

  it("goes only on a second press and says its snapshots stay", async () => {
    const plan = await show();
    fireEvent.click(within(plan).getByRole("button", { name: en["hostSnap.plans.remove"] }));
    expect(deleted).toEqual([]);
    expect(within(plan).getByText(en["hostSnap.plans.removeWarn"].replace("{source}", "bvtest/docs"))).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(plan).getByRole("button", { name: en["confirmButton.remove"] }));
    });
    expect(deleted).toEqual(["p1"]);
    expect(screen.queryAllByRole("listitem")).toHaveLength(0);
  });

  it("shows its target, its plan and its switch, and asks for the rest in a window", async () => {
    const plan = await show();
    expect(within(plan).getByRole("switch", { name: en["hostSnap.plans.enabled"] })).toBeTruthy();
    expect(screen.queryByLabelText(en["hostSnap.plans.keep"])).toBeNull();
    const window = edit(plan);
    expect(within(window).getByLabelText(en["hostSnap.plans.keep"])).toBeTruthy();
    fireEvent.click(within(window).getByRole("button", { name: en["common.done"] }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("asks for a new one with every field at once and sends what was set", async () => {
    await show();
    fireEvent.click(screen.getByRole("button", { name: en["hostSnap.plans.add"] }));
    const window = await screen.findByRole("dialog");
    const add = await within(window).findByRole("button", { name: en["hostSnap.plans.add"] });
    fireEvent.change(await within(window).findByLabelText(en["hostSnap.plans.keep"]), { target: { value: "0" } });
    expect((add as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(within(window).getByLabelText(en["hostSnap.plans.keep"]), { target: { value: "21" } });
    fireEvent.click(within(window).getByRole("switch", { name: en["hostSnap.create.recursive"] }));
    await act(async () => {
      fireEvent.click(add);
    });
    expect(sent).toEqual([expect.objectContaining({ kind: "zfs", source: "tank/new", cadence: "daily 03:00", keep: 21, recursive: true, skipAsleep: true })]);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("saves a new Keep without switching back on a plan switched off meanwhile", async () => {
    const plan = await show();
    vi.useFakeTimers();
    fireEvent.change(within(edit(plan)).getByLabelText(en["hostSnap.plans.keep"]), { target: { value: "9" } });
    await act(async () => {
      fireEvent.click(within(plan).getByRole("switch", { name: en["hostSnap.plans.enabled"] }));
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(sent.at(-1)).toMatchObject({ keep: 9, enabled: false });
    expect(within(plan).getByRole("switch", { name: en["hostSnap.plans.enabled"] }).getAttribute("aria-checked")).toBe("false");
  });

  it("keeps a switch flipped while Run now is still running", async () => {
    let finish: (r: RunAnswer) => void = () => undefined;
    run = new Promise((resolve) => (finish = resolve));
    const plan = await show();
    fireEvent.click(within(plan).getByRole("button", { name: en["hostSnap.plans.runNow"] }));
    await act(async () => {
      fireEvent.click(within(plan).getByRole("switch", { name: en["hostSnap.plans.enabled"] }));
    });
    await act(async () => {
      finish({ ok: true, result: { code: "ok", removed: [] } });
    });
    expect(within(plan).getByRole("switch", { name: en["hostSnap.plans.enabled"] }).getAttribute("aria-checked")).toBe("false");
  });

  it("sends a second change on top of a first one still being saved", async () => {
    let release: () => void = () => undefined;
    held = new Promise((resolve) => (release = resolve));
    const plan = await show();
    const window = edit(plan);
    await act(async () => {
      fireEvent.click(within(plan).getByRole("switch", { name: en["hostSnap.plans.enabled"] }));
    });
    await act(async () => {
      fireEvent.click(within(window).getByRole("switch", { name: en["hostSnap.plans.skipAsleep"] }));
    });
    await act(async () => release());
    expect(sent.at(-1)).toMatchObject({ enabled: false, skipAsleep: false });
  });
});
