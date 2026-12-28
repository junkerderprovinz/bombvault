// How the segments of a horizontal selector share their one row ("The one
// horizontal selector" in design-language.md). The module has no imports, so
// a check can run it in Node without a bundler.

/**
 * How a strip holds its labels on its one row: at its own widths while they
 * fit there, at each label's one-line width while they fit together, as words
 * without their glyphs while those fit, as glyphs alone after that. A strip
 * without glyphs that picks one value turns into a dropdown of its labels, and
 * any other shares the row evenly with the long labels cut short.
 */
export type SelectorFit = "even" | "content" | "words" | "squeezed" | "list" | "truncated";

/**
 * SegmentFit is how a strip holds its labels, and for each segment whether
 * its label is cut short.
 */
export interface SegmentFit {
  fit: SelectorFit;
  cut: boolean[];
}

/**
 * clientWidth rounds the room to a whole pixel, so a row that fits exactly can
 * come out half a pixel short.
 */
const ROUNDING = 1;

/** totalWidth is the width of segments side by side, without their gaps. */
export const totalWidth = (widths: readonly number[]) => widths.reduce((sum, w) => sum + w, 0);

/**
 * segmentFit decides how segments whose labels need `oneLine` pixels on one
 * line share `room`. `even` is the width each one takes in the strip's own
 * layout, pinned or an even share, and null for a strip whose segments hug
 * their labels. `words` is what each label needs without its glyph, or null for
 * a strip that cannot show glyphs alone, and `list` says that the strip may
 * turn into a dropdown.
 */
export function segmentFit(
  room: number,
  even: number | null,
  oneLine: readonly number[],
  gap: number,
  words: readonly number[] | null,
  list: boolean,
): SegmentFit {
  const count = oneLine.length;
  const free = room + ROUNDING - gap * (count - 1);
  const whole = (fit: SelectorFit): SegmentFit => ({ fit, cut: oneLine.map(() => false) });
  if (even !== null && even * count <= free && oneLine.every((w) => w <= even + ROUNDING)) return whole("even");
  if (totalWidth(oneLine) <= free) return whole("content");
  if (words) return whole(totalWidth(words) <= free ? "words" : "squeezed");
  if (list) return whole("list");
  const share = (room - gap * (count - 1)) / count;
  return { fit: "truncated", cut: oneLine.map((w) => w > share + ROUNDING) };
}
