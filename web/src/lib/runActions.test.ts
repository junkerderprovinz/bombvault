import { describe, expect, it } from "vitest";
import { offersSnapshotActions } from "./runActions";

describe("the snapshot actions of a run window", () => {
  it.each([
    ["a backup that wrote a snapshot", { kind: "backup", snapshotId: "abc" }, false, true],
    ["an import that wrote a snapshot", { kind: "import", snapshotId: "abc" }, false, true],
    ["a restore run, which only retries what failed", { kind: "restore", snapshotId: "abc" }, false, false],
    ["a backup that wrote no snapshot", { kind: "backup", snapshotId: "" }, false, false],
    ["a run that is still going", { kind: "backup", snapshotId: "abc" }, true, false],
  ])("%s", (_, run, inFlight, expected) => {
    expect(offersSnapshotActions(run, inFlight)).toBe(expected);
  });
});
