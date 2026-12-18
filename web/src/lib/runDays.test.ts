import { describe, expect, it } from "vitest";
import type { Run } from "./api";
import { FOLD_FROM, groupRunsByDay, isQuiet, runFigures } from "./runDays";

let n = 0;
function run(over: Partial<Run> = {}): Run {
  n += 1;
  return {
    id: `r${n}`,
    targetId: "t",
    kind: "backup",
    status: "success",
    startedAt: at(2026, 12, 17, 3, n % 50).getTime() / 1000,
    finishedAt: null,
    snapshotId: "",
    bytes: 0,
    error: "",
    acknowledged: false,
    target: "plex",
    domain: "container",
    ...over,
  };
}

const at = (y: number, m: number, d: number, h = 12, min = 0) => new Date(y, m - 1, d, h, min);
const NOW = at(2026, 12, 17, 15);
const on = (d: number, h: number, over: Partial<Run> = {}) => run({ startedAt: at(2026, 12, d, h).getTime() / 1000, ...over });

describe("isQuiet", () => {
  it("is a clean backup that wrote no new data", () => {
    expect(isQuiet(run())).toBe(true);
    expect(isQuiet(run({ kind: "import" }))).toBe(true);
  });

  it("is not a run with new data, a failure or one still going", () => {
    expect(isQuiet(run({ bytes: 1024 }))).toBe(false);
    expect(isQuiet(run({ status: "failed", error: "boom" }))).toBe(false);
    expect(isQuiet(run({ status: "running" }))).toBe(false);
    expect(isQuiet(run({ status: "deferred" }))).toBe(false);
  });

  it("is not a restore or a run that carries a warning", () => {
    expect(isQuiet(run({ kind: "restore" }))).toBe(false);
    expect(isQuiet(run({ error: "data folders outside Host Data were not backed up: /mnt/x" }))).toBe(false);
    expect(isQuiet(run({ copyWaits: true }))).toBe(false);
  });
});

describe("runFigures", () => {
  it("names only the figures that are not zero", () => {
    expect(runFigures(run({ bytes: 0 }))).toEqual({});
    expect(runFigures(run({ bytes: 5, sourceBytes: 0, snapshotWindowMs: 0 }))).toEqual({ fresh: 5 });
    expect(runFigures(run({ bytes: 5, sourceBytes: 9, snapshotWindowMs: 4000 }))).toEqual({
      fresh: 5,
      read: 9,
      stoppedMs: 4000,
    });
  });

  it("leaves out what the run did not measure", () => {
    expect(runFigures(run({ bytes: 5, sourceBytes: null, snapshotWindowMs: null }))).toEqual({ fresh: 5 });
  });
});

describe("groupRunsByDay", () => {
  it("makes one group per local day, in the order the runs arrive", () => {
    const days = groupRunsByDay([on(17, 4), on(17, 3), on(16, 3), on(14, 3)], NOW);
    expect(days.map((d) => d.runs.length)).toEqual([2, 1, 1]);
    expect(days.map((d) => d.ago)).toEqual([0, 1, 3]);
  });

  it("keeps the first and the last minute of a day together", () => {
    const early = run({ startedAt: at(2026, 12, 17, 0, 0).getTime() / 1000 });
    const late = run({ startedAt: at(2026, 12, 16, 23, 59).getTime() / 1000 });
    expect(groupRunsByDay([early, late], NOW).map((d) => d.runs.length)).toEqual([1, 1]);
  });

  it("leaves a day's runs unfolded while it has few quiet ones", () => {
    const quiet = Array.from({ length: FOLD_FROM }, (_, i) => on(17, 3 + i));
    const [day] = groupRunsByDay([...quiet, on(17, 10, { bytes: 9 })], NOW);
    expect(day.folds).toBe(false);
    expect(day.shown).toHaveLength(FOLD_FROM + 1);
  });

  it("folds the quiet runs of a busy day and shows the rest", () => {
    const quiet = Array.from({ length: FOLD_FROM + 1 }, (_, i) => on(17, 3 + i));
    const loud = on(17, 10, { bytes: 9 });
    const failed = on(17, 11, { status: "failed", error: "boom" });
    const [day] = groupRunsByDay([failed, loud, ...quiet], NOW);
    expect(day.folds).toBe(true);
    expect(day.shown).toEqual([failed, loud]);
    expect(day.quiet).toHaveLength(FOLD_FROM + 1);
  });

  it("folds a day that has only quiet runs into one row", () => {
    const [day] = groupRunsByDay(Array.from({ length: 8 }, (_, i) => on(16, 3 + i)), NOW);
    expect(day.folds).toBe(true);
    expect(day.shown).toEqual([]);
  });

  it("counts a day the year changed in as the days between", () => {
    const [day] = groupRunsByDay([run({ startedAt: at(2025, 12, 31, 3).getTime() / 1000 })], at(2026, 1, 2, 9));
    expect(day.ago).toBe(2);
  });

  it("gives nothing for no runs", () => {
    expect(groupRunsByDay([], NOW)).toEqual([]);
  });
});
