// Fire-and-watch for single backups and restores. The POST returns at once
// ({ok:true, started:true}) and the work runs detached on the server, so it
// survives the request dying: backing up the reverse-proxy container the UI
// runs through cuts the fetch, and a multi-hour restore to a folder outlives
// any browser or proxy timeout. The button therefore fires, then watches for
// completion and reads the recorded run for the outcome, and never reports
// "Failed to fetch" for work the server is doing.
//
// It watches two signals:
//   1. the SSE progress store (useProgress): when this key's entry was seen
//      and then clears, the run has finished;
//   2. polling listRuns(), for the outcome (status, snapshot id, error) and as
//      a fallback when SSE reports nothing (a run that finished before we
//      subscribed, or a dropped stream). The target's run ids are recorded
//      before firing and the newest run not among them is ours; comparing the
//      client clock with the server's startedAt picks the wrong run under
//      clock skew.
//
// The poll chain is visibility-gated for every caller (desktop included): it
// never timer-polls while the page is hidden; a background tab must not hit
// the runs API on a timer; pauses when the page hides, and on return
// refetches immediately (the correlation moment lands there for a run fired
// before the hide), then resumes the normal cadence from that refetch. Rapid
// hide/show flips keep exactly one chain alive: the return-trip restart
// cancels any pending tick before it can fire, because a surviving tick
// beside the restarted chain would schedule its own successor and double the
// cadence forever (the busy flag cannot prevent it; the two hops are
// staggered, not concurrent).

import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { listRuns, type Run } from "./api";
import { progressNow, useProgress } from "./progress";
import { useT } from "./i18n";
import { isPageVisible } from "./useVisibilityGate";

/** The translate function, same alias every page in this app uses. */
type T = ReturnType<typeof useT>["t"];

export type BackupWatchState =
  | { phase: "idle" }
  | { phase: "pending" }
  // note is what the run recorded beside its success, such as where an import
  // kept the previous data folder.
  | { phase: "success"; snapshotId?: string; note?: string }
  // A cancelled restore: neutral and sticky, no error banner.
  | { phase: "cancelled" }
  // The container was removed from the host but is still a target, so the run
  // was skipped. Neutral, and the watch ends instead of running into its timeout.
  | { phase: "skipped" }
  // The app was busy, so the backup waits and is tried again on its own.
  | { phase: "deferred"; reason: string }
  // code is the kind of failure the server named, when it knew it.
  | { phase: "error"; message: string; code?: string };

/** The run kind being watched (matches the recorded run's `kind` field). */
export type WatchKind = "backup" | "restore" | "dbdumpsave" | "dbimport";

/** How long a backup success stays shown. Every other result is sticky; see
 *  finish(). */
const SUCCESS_CLEAR_MS = 4000;
/** Poll the runs list at this cadence while watching for completion. */
const POLL_INTERVAL_MS = 2000;
/** Give up watching after this long, just beyond the server's hard cap on a
 *  detached run (12h backups, 48h restores). */
const WATCH_TIMEOUT_BACKUP_MS = 13 * 60 * 60 * 1000;
const WATCH_TIMEOUT_RESTORE_MS = 49 * 60 * 60 * 1000;
/** Once the live progress entry has vanished, allow this many successful run
 * polls to still surface the recorded run before falling back to a generic
 * success (some flows record no run; see the fallback in fire()'s poll). */
const RUNLESS_GRACE_POLLS = 3;

/** The watch deadline for a run kind (matches the server's detached-run cap). */
function watchTimeoutMs(kind: WatchKind): number {
  return kind === "backup" ? WATCH_TIMEOUT_BACKUP_MS : WATCH_TIMEOUT_RESTORE_MS;
}

/** A function that POSTs the start request (backup or restore). */
export type StartBackupFn = () => Promise<{ ok: boolean; error?: string; errorCode?: string; started?: boolean }>;

/** Picks the newest run for this target out of the runs list. */
export type RunMatcher = (run: Run) => boolean;

interface UseBackupWatchArgs {
  /** The progress key BombVault publishes for this run (e.g. "container:plex"). */
  progressKey: string;
  /** Fires the start request (backupNow / restore / restoreVM / …). */
  start: StartBackupFn;
  /** True for the run that belongs to this target (domain + name). */
  matchRun: RunMatcher;
  /** Which run kind to watch. Defaults to "backup". */
  kind?: WatchKind;
  /** Called once on successful completion so the caller can refresh its list. */
  onDone?: () => void;
  /**
   * Called with the correlated run every time a poll finds it; the first
   * call is the "on correlation" moment the mobile surfaces deep-link the
   * RunDetailSheet into the live run at; later calls carry the freshest
   * record (status moves running, then terminal) so a mounted sheet can render
   * the true terminal state without its own polling. The open/close decision
   * stays the consumer's (a dismissed sheet must not re-open; guard there,
   * not here). Optional; desktop callers omit it and simply never receive
   * calls; adding it changes nothing else about the watch. Its call rhythm
   * is the visibility-gated poll rhythm described in the header: calls only
   * while the page is visible, one cadence no matter how often the tab flips.
   */
  onRun?: (run: Run) => void;
  /**
   * Set by a paired cancel button once its cancel POST succeeds. A cancelled
   * restore that records no run (a file or to-folder restore on a container
   * without a target) would otherwise end in the no-run success fallback and
   * show a green "Restored". Reset when a new run starts.
   */
  cancelledRef?: MutableRefObject<boolean>;
}

/**
 * useBackupWatch drives one "Back up now" or "Restore" button: call `fire()`
 * on click. Success or failure comes from the recorded run, never from the
 * POST response.
 */
export function useBackupWatch({ progressKey, start, matchRun, kind = "backup", onDone, onRun, cancelledRef }: UseBackupWatchArgs) {
  const [state, setState] = useState<BackupWatchState>({ phase: "idle" });
  const { t } = useT();
  const progress = useProgress();
  const entry = progress[progressKey];

  // Watch bookkeeping lives in refs so the polling effect does not re-subscribe.
  const watching = useRef(false);
  const sawProgress = useRef(false);
  // True once the progress entry was seen active and then cleared: the work
  // is done and only the outcome lookup remains.
  const progressVanished = useRef(false);
  // Clean run polls since then that found no matching run (see fire()).
  const pollsSinceVanished = useRef(0);
  // Run ids the target already had when we fired; our run is the matching one
  // not in this set. null means the pre-fire lookup failed and the first poll
  // seeds it.
  const baselineIds = useRef<Set<string> | null>(null);
  const matchRef = useRef(matchRun);
  const kindRef = useRef(kind);
  const onDoneRef = useRef(onDone);
  const onRunRef = useRef(onRun);
  const cancelledRefRef = useRef(cancelledRef);
  // Re-entrancy gate for poll(): the visibilitychange restart below can fire
  // while a poll hop is still in flight (its fetch is awaiting), and two
  // concurrent hops would each schedule a successor; silently doubling the
  // chain. One busy flag keeps the chain linear.
  const pollBusy = useRef(false);
  // The pending chain timer's id. The visibilitychange restart cancels it
  // before refetching: a hide+show while a tick is pending would otherwise
  // leave that tick alive beside the restarted chain, and both would schedule
  // their own successors; two chains forever, doubling the runs traffic with
  // a staggered-race the busy flag cannot see. Cleared again before every
  // schedule so a spent id can never be double-cleared into a stranger's
  // timeout. One stored id = exactly one live chain, however often the tab
  // flips.
  const chainTimer = useRef<number | null>(null);
  const clearChainTimer = useCallback(() => {
    if (chainTimer.current !== null) {
      clearTimeout(chainTimer.current);
      chainTimer.current = null;
    }
  }, []);
  // The current poll fn, mirrored for the mount-once visibility listener below
  // (poll is created inside fire(); the effect must always call the latest).
  const pollRef = useRef<() => void>(() => {});
  matchRef.current = matchRun;
  kindRef.current = kind;
  onDoneRef.current = onDone;
  onRunRef.current = onRun;
  cancelledRefRef.current = cancelledRef;

  const finish = useCallback((next: BackupWatchState) => {
    watching.current = false;
    sawProgress.current = false;
    progressVanished.current = false;
    pollsSinceVanished.current = 0;
    setState(next);
    if (next.phase === "success") {
      onDoneRef.current?.();
      // A restore, a saved dump and an import are rare and each one's result
      // has to stay readable, so it stays until reset(), which the pages call
      // when the selection or destination changes.
      if (kindRef.current === "backup") {
        setTimeout(() => setState({ phase: "idle" }), SUCCESS_CLEAR_MS);
      }
    }
  }, []);

  // Looks up the outcome in the recorded runs. "resolved": a terminal run that
  // did not exist when we fired was found, and the state is set. "no-run": the
  // lookup worked but found no new matching run. "inconclusive": the lookup
  // failed, the baseline was being seeded, or the run is still going.
  const resolveFromRuns = useCallback(async (): Promise<"resolved" | "no-run" | "inconclusive"> => {
    try {
      const res = await listRuns();
      if (!res.ok || !res.runs) return "inconclusive";
      const mine = (r: Run) => r.kind === kindRef.current && matchRef.current(r);
      // The pre-fire lookup failed: seed the baseline now and resolve on a
      // later poll, never against a run that already existed.
      if (baselineIds.current === null) {
        baselineIds.current = new Set(res.runs.filter(mine).map((r) => r.id));
        return "inconclusive";
      }
      const base = baselineIds.current;
      // Runs come newest-first; the newest matching run absent at fire time is ours.
      const run = res.runs.find((r) => mine(r) && !base.has(r.id));
      if (!run) return "no-run";
      // The baseline-id match is the correlation contract; report the run to
      // the consumer at the moment it is identified (and on every later poll,
      // with the refreshed record). See onRun's doc comment.
      onRunRef.current?.(run);
      if (run.status === "success") {
        finish({ phase: "success", snapshotId: run.snapshotId || undefined, note: run.error || undefined });
        return "resolved";
      }
      if (run.status === "failed") {
        finish({
          phase: "error",
          message:
            run.error ||
            (kindRef.current === "backup" ? t("common.backupFailed") : t("common.restoreFailed")),
          code: run.errorCode,
        });
        return "resolved";
      }
      if (run.status === "cancelled") {
        finish({ phase: "cancelled" });
        return "resolved";
      }
      if (run.status === "skipped") {
        // The container is gone from the host. End the watch instead of
        // polling into the 13h timeout.
        finish({ phase: "skipped" });
        return "resolved";
      }
      if (run.status === "deferred") {
        finish({ phase: "deferred", reason: run.error });
        return "resolved";
      }
      return "inconclusive"; // still running
    } catch {
      return "inconclusive"; // transient network error, keep polling
    }
  }, [finish, t]);

  // The progress entry disappearing after it was seen active is the
  // completion edge.
  useEffect(() => {
    if (!watching.current) return;
    if (entry && entry.active) {
      sawProgress.current = true;
    } else if (sawProgress.current) {
      progressVanished.current = true;
    }
  }, [entry]);

  // Drive a single fire+watch cycle. Polls runs on an interval until a terminal
  // run is found, the watch times out, or the component unmounts.
  const fire = useCallback(async () => {
    if (watching.current) return;
    setState({ phase: "pending" });
    // Clear a cancel left over from the previous run.
    if (cancelledRefRef.current) cancelledRefRef.current.current = false;
    // Record the target's existing run ids before firing. If that fails the
    // baseline stays null and resolveFromRuns seeds it on the first poll.
    baselineIds.current = null;
    try {
      const before = await listRuns();
      if (before.ok && before.runs) {
        baselineIds.current = new Set(
          before.runs.filter((r) => r.kind === kindRef.current && matchRef.current(r)).map((r) => r.id)
        );
      }
    } catch {
      // the first poll seeds the baseline
    }
    let res: Awaited<ReturnType<StartBackupFn>>;
    try {
      res = await start();
    } catch (err) {
      setState({ phase: "error", message: err instanceof Error ? err.message : t("common.networkError") });
      return;
    }
    if (!res.ok) {
      setState({
        phase: "error",
        message:
          res.error ?? (kindRef.current === "backup" ? t("common.backupFailed") : t("common.restoreFailed")),
        code: res.errorCode,
      });
      return;
    }
    // Server accepted the job and is now running it detached.
    sawProgress.current = false;
    progressVanished.current = false;
    pollsSinceVanished.current = 0;
    watching.current = true;

    const startedAt = Date.now();
    const poll = async () => {
      if (!watching.current || pollBusy.current) return;
      pollBusy.current = true;
      try {
        // While the page is hidden the chain stops scheduling; a background
        // tab must not poll the runs API on a timer. The visibilitychange
        // effect below is the only thing that restarts the chain, and it
        // restarts with the refetch itself: the return trip runs
        // resolveFromRuns() first (whose baseline-id match is the correlation
        // contract), then normal cadence resumes. The baseline seeding order
        // in fire() is untouched, and fireAndWaitRun's bulk loop is not
        // gated at all: a plain promise loop with its own deadline.
        if (!isPageVisible()) return;
        const outcome = await resolveFromRuns();
        if (outcome === "resolved" || !watching.current) return;
        // Some flows record no run at all (a file restore or restore-to on a
        // container without a target row), so polling alone would never end.
        // Once the progress entry was seen and has cleared, a few clean polls
        // without a run end the watch as a success. A run that does turn up
        // resolves above first.
        if (progressVanished.current && outcome === "no-run") {
          pollsSinceVanished.current += 1;
          if (pollsSinceVanished.current >= RUNLESS_GRACE_POLLS) {
            // A cancel without a recorded run must not end as a success.
            finish(cancelledRefRef.current?.current ? { phase: "cancelled" } : { phase: "success" });
            return;
          }
        }
        if (Date.now() - startedAt > watchTimeoutMs(kindRef.current)) {
          finish({
            phase: "error",
            message: t("common.timedOut"),
          });
          return;
        }
        clearChainTimer();
        chainTimer.current = setTimeout(() => void poll(), POLL_INTERVAL_MS);
      } finally {
        pollBusy.current = false;
      }
    };
    pollRef.current = () => void poll();
    // Kick the first poll soon; a very fast run may already be recorded.
    clearChainTimer();
    chainTimer.current = setTimeout(() => void poll(), 600);
  }, [start, resolveFromRuns, finish, t, clearChainTimer]);

  // The visibility gate's reconcile edge: on return to a visible page, a
  // running watch refetches immediately (poll() opens with resolveFromRuns();
  // the listRuns call that reconciles against the baseline ids), then the
  // normal cadence resumes from there. Mount-once: it reads only refs, so it
  // never re-subscribes, exactly like the poll chain itself. The pending
  // chain timer is cancelled first; the refetch below replaces it as the
  // chain's next hop; letting it also fire would fork the chain (see
  // chainTimer above).
  useEffect(() => {
    if (typeof document === "undefined" || typeof document.addEventListener !== "function") return;
    const onVisibility = () => {
      if (!isPageVisible() || !watching.current) return;
      clearChainTimer();
      pollRef.current();
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, [clearChainTimer]);

  // Clears a finished result, e.g. when the selection changes and the result
  // would describe the wrong thing. Does nothing while a watch runs.
  const reset = useCallback(() => {
    if (!watching.current) setState({ phase: "idle" });
  }, []);

  // Stop watching if the button unmounts mid-run (the server keeps going).
  useEffect(() => {
    return () => {
      watching.current = false;
    };
  }, []);

  return { state, fire, reset, isPending: state.phase === "pending" };
}

/** How a run that fireAndWaitRun watched ended. `cancelled` tells a cancel
 *  apart from a failure; both have ok false. */
export interface RunOutcome {
  ok: boolean;
  error?: string;
  /** The kind of failure the server named, when it knew it. */
  errorCode?: string;
  cancelled?: boolean;
  /** The run that ended, when one was recorded. */
  runId?: string;
}

/** How many times fireAndWaitRun asks for the runs before it fires. */
const BASELINE_TRIES = 3;

async function sleep(ms: number): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, ms));
}

/** The ids of the runs that already exist, or null when the list cannot be
 *  read. A run counts as the new one only against such a list. */
async function existingRunIds(mine: (run: Run) => boolean): Promise<Set<string> | null> {
  for (let attempt = 1; ; attempt++) {
    try {
      const res = await listRuns();
      if (res.ok && res.runs) return new Set(res.runs.filter(mine).map((r) => r.id));
    } catch {
      // asked again below
    }
    if (attempt === BASELINE_TRIES) return null;
    await sleep(1000);
  }
}

function outcomeOf(run: Run, kind: WatchKind, t: T): RunOutcome {
  switch (run.status) {
    case "success":
    case "skipped": // a removed target is skipped, not failed
    case "deferred": // tried again on its own once the app is free
      return { ok: true, runId: run.id };
    case "cancelled":
      return { ok: false, cancelled: true, error: t("run.statusCancelled"), runId: run.id };
    default:
      return {
        ok: false,
        error: run.error || t(kind === "backup" ? "common.backupFailed" : "common.restoreFailed"),
        errorCode: run.errorCode,
        runId: run.id,
      };
  }
}

/**
 * fireAndWaitRun is the non-hook variant for bulk loops, which back up or
 * restore their targets one after another. It fires one run, retrying while
 * the previous target still holds the server's single-flight guard, then
 * waits until the new run has ended in any state but running. The guard is
 * released only when the previous target's whole backup call returns,
 * including its inline off-site replication, so the retry shares the full
 * watch deadline. Like the hook, it matches the run by a new id, not by the
 * clock, and it does not fire before it knows the ids that are there.
 */
export async function fireAndWaitRun(opts: {
  kind: WatchKind;
  matchRun: RunMatcher;
  start: StartBackupFn;
  /** Required: every caller toasts the failure text as is, so it has to be
   *  translated. */
  t: T;
  /** The key the run publishes its progress under. A run the server could
   *  not record then ends once its progress has come and gone. */
  progressKey?: string;
}): Promise<RunOutcome> {
  const mine = (r: Run) => r.kind === opts.kind && opts.matchRun(r);
  const baseline = await existingRunIds(mine);
  if (!baseline) return { ok: false, error: opts.t("common.networkError") };
  const deadline = Date.now() + watchTimeoutMs(opts.kind);
  for (;;) {
    let res: Awaited<ReturnType<StartBackupFn>>;
    try {
      res = await opts.start();
    } catch (err) {
      return { ok: false, error: err instanceof Error ? err.message : opts.t("common.networkError") };
    }
    if (res.ok) break;
    const busy = (res.error ?? "").toLowerCase().includes("already running");
    if (!busy || Date.now() > deadline) return { ok: false, error: res.error, errorCode: res.errorCode };
    await sleep(1000);
  }
  let sawProgress = false;
  let quietPolls = 0;
  for (;;) {
    await sleep(POLL_INTERVAL_MS);
    try {
      const runs = await listRuns();
      const run = runs.ok ? runs.runs?.find((r) => mine(r) && !baseline.has(r.id)) : undefined;
      if (run && run.status !== "running") return outcomeOf(run, opts.kind, opts.t);
      if (!run && runs.ok && opts.progressKey) {
        if (progressNow(opts.progressKey)?.active) sawProgress = true;
        else if (sawProgress && ++quietPolls >= RUNLESS_GRACE_POLLS) return { ok: true };
      }
    } catch {
      // transient, keep polling
    }
    if (Date.now() > deadline) return { ok: false, error: opts.t("common.timedOut") };
  }
}
