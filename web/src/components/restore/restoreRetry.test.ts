import { describe, expect, it } from "vitest";

import type { RestoreBatch, RestoreBatchItem } from "../../lib/api";
import { failedItems, readStored, storedItem } from "./restoreRetry";
import type { RestoreChoice } from "./restoreJob";

const choice: RestoreChoice = {
  kind: "container",
  id: "plex",
  snapshotId: "s1",
  source: "local",
  what: "all",
  where: "beside",
  paths: [],
  folder: "",
  leaveStopped: false,
  withoutRuntime: false,
  backupFirst: false,
};

function item(idx: number, outcome: RestoreBatchItem["outcome"], label = `entry ${idx}`): RestoreBatchItem {
  return { idx, label, choice: "", outcome, error: "", runId: "" };
}

function batch(...items: RestoreBatchItem[]): RestoreBatch {
  return { id: "b1", createdAt: 0, retryOf: "", items };
}

describe("failedItems", () => {
  it("lists the failed and the cancelled entries and no others", () => {
    const b = batch(item(0, "done"), item(1, "failed"), item(2, "cancelled"), item(3, "skipped"), item(4, "waiting"));
    expect(failedItems(b).map((i) => i.idx)).toEqual([1, 2]);
  });

  it("is empty when every entry was restored", () => {
    expect(failedItems(batch(item(0, "done"), item(1, "done")))).toEqual([]);
  });
});

describe("a stored restore", () => {
  it("comes back with the options it was started with", () => {
    const stored = storedItem({ label: "Plex", choice, runTarget: "plex", progressKey: "container:plex", outcome: "failed" });
    const back = readStored({ ...item(0, "failed"), choice: JSON.stringify(stored.choice) });
    expect(back).toEqual({ choice, runTarget: "plex", progressKey: "container:plex" });
  });

  it("is null for a record that does not read", () => {
    expect(readStored({ ...item(0, "failed"), choice: "not json" })).toBeNull();
    expect(readStored({ ...item(0, "failed"), choice: "{}" })).toBeNull();
  });
});
