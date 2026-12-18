import { describe, expect, it } from "vitest";
import type { Snapshot } from "./api";
import { backupFacts, newerSide, type TakeoverApi } from "./useTakeOver";

const snap = (id: string, time: string): Snapshot => ({ id, time, paths: [], tags: [], hostname: "tower" });

function listing(snapshots: Snapshot[] | Error): TakeoverApi {
  return {
    takeOver: async () => ({ ok: true }),
    unlink: async () => ({ ok: true }),
    snapshots: async () => {
      if (snapshots instanceof Error) throw snapshots;
      return { ok: true, snapshots };
    },
  };
}

describe("backupFacts", () => {
  it("counts the backups and dates the newest", async () => {
    const api = listing([snap("a", "2026-12-01T03:00:00Z"), snap("b", "2026-12-09T03:07:00Z")]);
    expect(await backupFacts(api, "nextcloud")).toEqual({ count: 2, latest: Date.parse("2026-12-09T03:07:00Z") / 1000 });
  });

  it("has no newest date for an entry without backups", async () => {
    expect(await backupFacts(listing([]), "nextcloud")).toEqual({ count: 0, latest: 0 });
  });

  it("is null when the list cannot be read", async () => {
    expect(await backupFacts(listing(new Error("down")), "nextcloud")).toBeNull();
  });
});

describe("newerSide", () => {
  it("picks the side with the newer backup", () => {
    expect(newerSide({ count: 17, latest: 900 }, { count: 3, latest: 800 })).toBe("old");
    expect(newerSide({ count: 17, latest: 700 }, { count: 3, latest: 800 })).toBe("current");
  });

  it("leaves a tie or an unread side with the current entry", () => {
    expect(newerSide({ count: 1, latest: 800 }, { count: 1, latest: 800 })).toBe("current");
    expect(newerSide(null, null)).toBe("current");
    expect(newerSide({ count: 1, latest: 5 }, null)).toBe("old");
  });
});
