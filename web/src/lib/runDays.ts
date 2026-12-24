// The history list's shape: the runs under the day they started on, with the
// quiet ones of a busy day folded into a single row.

import type { Run } from "./api";
import { isWarningNote } from "./runReason";

/** A day folds its quiet runs once it has more of them than this. */
export const FOLD_FROM = 5;

// Only these kinds can be quiet. A restore, a prune or a check is always
// worth its own line.
const QUIET_KINDS = new Set(["backup", "import"]);

/** A backup that finished cleanly and wrote no new data. */
export function isQuiet(run: Run): boolean {
  return (
    QUIET_KINDS.has(run.kind) &&
    run.status === "success" &&
    run.bytes <= 0 &&
    !run.copyWaits &&
    !isWarningNote(run.error)
  );
}

export interface RunFigures {
  /** Bytes the run added to the repository. */
  fresh?: number;
  /** Bytes restic read from the source. */
  read?: number;
  /** How long the container stood still, in milliseconds. */
  stoppedMs?: number;
}

/** The figures of a run that are not zero, so a line never says "0 byte". */
export function runFigures(run: Run): RunFigures {
  const out: RunFigures = {};
  if (run.bytes > 0) out.fresh = run.bytes;
  if (run.sourceBytes != null && run.sourceBytes > 0) out.read = run.sourceBytes;
  if (run.snapshotWindowMs != null && run.snapshotWindowMs > 0) out.stoppedMs = run.snapshotWindowMs;
  return out;
}

export interface RunDay {
  /** Local calendar day as YYYY-MM-DD. */
  key: string;
  /** Midnight of the day, local time. */
  start: Date;
  /** Days before today: 0 is today, 1 is yesterday. */
  ago: number;
  runs: Run[];
  quiet: Run[];
  folds: boolean;
  /** What stands on its own row: every run, or all but the folded ones. */
  shown: Run[];
}

const keyOf = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

/** groupRunsByDay splits runs, newest first, into one group per local day. */
export function groupRunsByDay(runs: Run[], now: Date = new Date()): RunDay[] {
  const today = midnight(now).getTime();
  const days: RunDay[] = [];
  for (const run of runs) {
    const started = new Date(run.startedAt * 1000);
    const key = keyOf(started);
    const last = days[days.length - 1];
    if (last?.key === key) {
      last.runs.push(run);
      continue;
    }
    const start = midnight(started);
    // Rounded because a day in which the clocks change is not 24 hours long.
    const ago = Math.round((today - start.getTime()) / 86_400_000);
    days.push({ key, start, ago, runs: [run], quiet: [], folds: false, shown: [] });
  }
  for (const day of days) {
    day.quiet = day.runs.filter(isQuiet);
    day.folds = day.quiet.length > FOLD_FROM;
    day.shown = day.folds ? day.runs.filter((run) => !isQuiet(run)) : day.runs;
  }
  return days;
}
