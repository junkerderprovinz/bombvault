import { describe, expect, it } from "vitest";
import { relativeDay } from "./relativeDay";

const unix = (y: number, m: number, d: number, h = 3) => new Date(y, m - 1, d, h).getTime() / 1000;
const NOW = new Date(2026, 11, 17, 15);

describe("relativeDay", () => {
  it("says today and yesterday in words", () => {
    expect(relativeDay(unix(2026, 12, 17), "en", NOW)).toBe("today");
    expect(relativeDay(unix(2026, 12, 16, 23), "en", NOW)).toBe("yesterday");
    expect(relativeDay(unix(2026, 12, 17), "de", NOW)).toBe("heute");
  });

  it("names the weekday within the last week", () => {
    expect(relativeDay(unix(2026, 12, 14), "en", NOW)).toBe("Monday");
  });

  it("falls back to the date after a week", () => {
    expect(relativeDay(unix(2026, 12, 1), "en", NOW)).toMatch(/December/);
  });
});
