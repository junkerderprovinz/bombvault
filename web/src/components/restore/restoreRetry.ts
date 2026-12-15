// What a restore of several entries keeps so its failed entries can be
// restored again: the choice each one was started with, and the run it
// is found by.

import type { RestoreBatch, RestoreBatchItem, RestoreBatchItemInput, RestoreOutcomeName } from "../../lib/api";
import { checkRequest, type RestoreChoice } from "./restoreJob";

/** StoredRestore is the choice of one entry and what finds its run. */
export interface StoredRestore {
  choice: RestoreChoice;
  /** The target the recorded run of this entry carries. */
  runTarget: string;
  /** The key the restore publishes its progress under. */
  progressKey: string;
}

export function storedItem(args: { label: string; choice: RestoreChoice; runTarget: string; progressKey: string; outcome: RestoreOutcomeName }): RestoreBatchItemInput {
  const { label, choice, runTarget, progressKey, outcome } = args;
  const stored: StoredRestore = { choice, runTarget, progressKey };
  return { label, request: checkRequest(choice), choice: stored, outcome };
}

/** readStored reads back what storedItem kept, or null for a record that does
 *  not hold a restore. */
export function readStored(item: RestoreBatchItem): StoredRestore | null {
  try {
    const kept = JSON.parse(item.choice) as Partial<StoredRestore> | null;
    if (!kept?.choice || typeof kept.runTarget !== "string" || typeof kept.progressKey !== "string") return null;
    return { choice: kept.choice, runTarget: kept.runTarget, progressKey: kept.progressKey };
  } catch {
    return null;
  }
}

/** failedItems are the entries a retry brings back: the failed and the
 *  cancelled ones. */
export function failedItems(batch: RestoreBatch): RestoreBatchItem[] {
  return batch.items.filter((item) => item.outcome === "failed" || item.outcome === "cancelled");
}
