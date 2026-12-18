import { describe, expect, it } from "vitest";
import type { TimelinePlace, TimelineRow } from "./api";
import { keptBackups, pillBar } from "./selfBackup";

describe("pillBar", () => {
  it("fills one pill per kept backup and dashes the next one", () => {
    expect(pillBar(3, 7, true)).toEqual({ slots: 7, filled: 3, next: true });
  });

  it("has no next pill while the backups are off or the bar is full", () => {
    expect(pillBar(3, 7, false).next).toBe(false);
    expect(pillBar(7, 7, true)).toEqual({ slots: 7, filled: 7, next: false });
  });

  it("scales a long rule down to thirty pills", () => {
    expect(pillBar(50, 100, true)).toEqual({ slots: 30, filled: 15, next: true });
  });

  it("never draws more filled pills than slots", () => {
    expect(pillBar(9, 7, true)).toEqual({ slots: 7, filled: 7, next: false });
  });

  it("shows only the kept backups when the rule has no count", () => {
    expect(pillBar(4, 0, true)).toEqual({ slots: 4, filled: 4, next: false });
    expect(pillBar(0, 0, true)).toEqual({ slots: 0, filled: 0, next: false });
  });
});

const home: TimelinePlace = { place: "local", label: "Local", kind: "home", remote: false, enabled: true, appendOnly: false, state: "read" };
const row = (key: string, ...places: string[]): TimelineRow => ({
  key,
  time: "2026-12-01T03:00:00Z",
  places: places.map((place) => ({ place, snapshotIds: [key], tags: [] })),
});

describe("keptBackups", () => {
  it("counts the backups the home holds", () => {
    expect(keptBackups([home], [row("a", "local"), row("b", "local", "offsite:x"), row("c", "offsite:x")])).toBe(2);
  });

  it("is zero without a home", () => {
    expect(keptBackups([], [row("a", "local")])).toBe(0);
  });
});
