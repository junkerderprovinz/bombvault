import type { Run } from "./api";

/** Whether a run's window offers the actions on its snapshot (restore, browse,
 *  check). A restore run and a run still going have none to offer, and a run
 *  that wrote no snapshot has nothing to act on. */
export function offersSnapshotActions(run: Pick<Run, "kind" | "snapshotId">, inFlight: boolean): boolean {
  return !inFlight && run.kind !== "restore" && run.snapshotId !== "";
}
