import { describe, expect, it } from "vitest";
import { segmentFit } from "./segmentLayout";

const GAP = 3.2;

describe("segmentFit", () => {
  it("keeps the pinned width while the segments fit side by side at it", () => {
    expect(segmentFit(900, 200, [120, 180, 90], GAP, null, false)).toEqual({ fit: "even", cut: [false, false, false] });
  });

  it("shares the row by the labels when the pinned widths do not fit", () => {
    expect(segmentFit(360, 200, [100, 110, 120], GAP, null, false).fit).toBe("content");
  });

  it("shares the row by the labels when one is longer than the pinned width", () => {
    expect(segmentFit(900, 200, [90, 260, 90], GAP, null, false).fit).toBe("content");
  });

  it("keeps the labels of a hugging strip while they fit", () => {
    expect(segmentFit(400, null, [80, 90, 100], GAP, null, false).fit).toBe("content");
  });

  it("drops the glyphs and keeps the words while those fit alone", () => {
    expect(segmentFit(380, 200, [120, 140, 130], GAP, [92, 112, 102], false)).toEqual({ fit: "words", cut: [false, false, false] });
  });

  it("drops the labels for glyphs when the words do not fit alone either", () => {
    expect(segmentFit(300, 200, [140, 150, 160], GAP, [112, 122, 132], false)).toEqual({ fit: "squeezed", cut: [false, false, false] });
  });

  it("shares the row evenly and cuts only the labels too long for a share when a segment has no glyph", () => {
    // (300 - 2 * 3.2) / 3 leaves each segment 97.87px.
    expect(segmentFit(300, 200, [60, 150, 97], GAP, null, false)).toEqual({ fit: "truncated", cut: [false, true, false] });
  });

  it("turns a strip of one into a list rather than cutting its labels when a segment has no glyph", () => {
    expect(segmentFit(300, 200, [60, 150, 97], GAP, null, true)).toEqual({ fit: "list", cut: [false, false, false] });
  });

  it("drops the labels for glyphs before it turns a strip into a list", () => {
    expect(segmentFit(300, 200, [140, 150, 160], GAP, [112, 122, 132], true).fit).toBe("squeezed");
  });

  it("never turns a strip whose labels fit together into a list", () => {
    expect(segmentFit(360, 200, [100, 110, 120], GAP, null, true).fit).toBe("content");
  });

  it("does not cut a row that fits to the pixel short over clientWidth rounding", () => {
    expect(segmentFit(299, null, [100, 100, 99.6], 0, null, false).fit).toBe("content");
  });
});
