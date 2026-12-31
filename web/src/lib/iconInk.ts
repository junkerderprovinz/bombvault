import { contrastRatio } from "./contrast";
import { oklabOf, srgbOf, type Oklab } from "./oklab";

export interface InkedIcon {
  /** The icon's leading colour, which its tile lights up in. */
  tile: string;
  ink: string;
  /** The icon in that one ink, as RGBA. */
  pixels: Uint8ClampedArray<ArrayBuffer>;
}

/** The grey of an icon that has no colour of its own. */
const NO_COLOUR = "#4D5562";
const WHITE = "#ffffff";
const NEAR_BLACK = "#161616";

/** The ink left on the lesser part of a figure. */
const FAINT = 0.4;

const HUES = 24;

interface Dot {
  at: number;
  weight: number;
  lab: Oklab;
}

/** inkIcon works out how a program's icon looks on a lit tile, from its
 *  pixels alone. Null for a picture with nothing in it. */
export function inkIcon(rgba: Uint8ClampedArray, width: number): InkedIcon | null {
  const dots = readDots(rgba);
  if (dots.length === 0) return null;
  const tile = leadingColour(dots);
  const ink = contrastRatio(tile, WHITE) >= 2 ? WHITE : NEAR_BLACK;
  const shade = inkShares(dots, rgba, width, ink);
  const level = parseInt(ink.slice(1, 3), 16);
  const pixels = new Uint8ClampedArray(rgba.length);
  for (const [i, dot] of dots.entries()) {
    pixels.fill(level, dot.at * 4, dot.at * 4 + 3);
    pixels[dot.at * 4 + 3] = Math.round(dot.weight * shade[i] * 255);
  }
  return { tile, ink, pixels };
}

function readDots(rgba: Uint8ClampedArray): Dot[] {
  const labs = new Map<number, Oklab>();
  const dots: Dot[] = [];
  for (let at = 0; at * 4 < rgba.length; at++) {
    const [r, g, b, a] = rgba.subarray(at * 4, at * 4 + 4);
    if (a < 8) continue;
    const colour = (r << 16) | (g << 8) | b;
    let lab = labs.get(colour);
    if (!lab) labs.set(colour, (lab = oklabOf(`#${colour.toString(16).padStart(6, "0")}`)));
    dots.push({ at, weight: a / 255, lab });
  }
  return dots;
}

const sum = (values: number[]) => values.reduce((a, b) => a + b, 0);
const unit = (value: number) => Math.min(1, Math.max(0, value));
const chroma = ([, a, b]: Oklab) => Math.hypot(a, b);

function mean(dots: Dot[]): Oklab {
  const all = sum(dots.map((d) => d.weight));
  return [0, 1, 2].map((i) => sum(dots.map((d) => d.lab[i] * d.weight)) / all) as Oklab;
}

/** The mean of the hue that covers most of the icon. White, black and grey
 *  count only where there is next to no colour. */
function leadingColour(dots: Dot[]): string {
  const coloured = dots.filter((d) => chroma(d.lab) > 0.045 && d.lab[0] > 0.2);
  if (sum(coloured.map((d) => d.weight)) < sum(dots.map((d) => d.weight)) * 0.05) return NO_COLOUR;
  const hueOf = ({ lab }: Dot) => Math.floor(((Math.atan2(lab[2], lab[1]) / (2 * Math.PI) + 1) % 1) * HUES);
  const cover = new Array<number>(HUES).fill(0);
  for (const d of coloured) cover[hueOf(d)] += d.weight * chroma(d.lab);
  const around = (h: number) => [h, (h + 1) % HUES, (h + HUES - 1) % HUES];
  const reach = cover.map((_, h) => sum(around(h).map((n) => cover[n])));
  const lead = around(reach.indexOf(Math.max(...reach)));
  return srgbOf(mean(coloured.filter((d) => lead.includes(hueOf(d)))));
}

/** How much ink each dot takes, from 0 to 1. */
function inkShares(dots: Dot[], rgba: Uint8ClampedArray, width: number, ink: string): number[] {
  const ground = standsOnGround(dots, width);
  // Smaller steps than these are the shading of a single colour.
  const parted = partIn(dots, 0, 0.22) ?? (ground ? (partIn(dots, 1, 0.12) ?? partIn(dots, 2, 0.12)) : null);
  if (!parted) {
    // One colour all over, in which a small sign may still stand out.
    const middle = mean(dots)[0];
    return dots.map((d) => 1 - (1 - FAINT) * unit((Math.abs(d.lab[0] - middle) - 0.2) / 0.1));
  }

  // The part along the rim is the ground of a sign, or else the body of a figure.
  const rim = dots.flatMap((d, i) => (onRim(d, rgba, width) ? [parted[i]] : []));
  const high = sum(rim) / rim.length;
  if (ground) {
    // A shaded ground comes a little way towards its sign.
    const sign = parted.map((p) => unit(((high > 0.5 ? 1 - p : p) - 0.3) / 0.7));
    const cover = sum(sign) / dots.length;
    // A sign as large as its ground is a sheet with a frame around it.
    if (cover > 0.03 && cover < 0.7) return sign.map((s) => 1 - s);
  }
  const bodyIsHigh = Math.abs(high - 0.5) < 0.2 ? ink === WHITE : high > 0.5;
  return parted.map((p) => FAINT + (1 - FAINT) * (bodyIsHigh ? p : 1 - p));
}

/** Parts the dots in two along one axis of their colour: 0 for the low part, 1
 *  for the high one and between them on a soft edge. Null where the two lie
 *  closer than `least`. */
function partIn(dots: Dot[], axis: 0 | 1 | 2, least: number): number[] | null {
  const cut = split(dots, axis);
  const low = dots.filter((d) => d.lab[axis] < cut);
  const high = dots.filter((d) => d.lab[axis] >= cut);
  if (low.length === 0 || high.length === 0) return null;
  const [from, to] = [mean(low)[axis], mean(high)[axis]];
  if (to - from < least) return null;
  const step = (to - from) / 3;
  return dots.map((d) => unit((d.lab[axis] - from) / step - 1));
}

function onRim({ at, weight }: Dot, rgba: Uint8ClampedArray, width: number): boolean {
  if (weight < 0.5) return false;
  const [x, y] = [at % width, Math.floor(at / width)];
  const clear = (nx: number, ny: number) => nx < 0 || nx >= width || !(rgba[(ny * width + nx) * 4 + 3] >= 128);
  return clear(x - 1, y) || clear(x + 1, y) || clear(x, y - 1) || clear(x, y + 1);
}

/** Whether the icon fills a square or a circle, which makes its outer colour
 *  the ground of a sign and not the sign itself. */
function standsOnGround(dots: Dot[], width: number): boolean {
  const solid = dots.filter((d) => d.weight >= 0.5);
  const xs = solid.map((d) => d.at % width);
  const ys = solid.map((d) => Math.floor(d.at / width));
  const span = (v: number[]) => v.reduce((a, b) => Math.max(a, b)) - v.reduce((a, b) => Math.min(a, b)) + 1;
  const [w, h] = [span(xs), span(ys)];
  return solid.length / (w * h) > 0.74 && Math.min(w, h) / Math.max(w, h) > 0.65;
}

/** The value that parts the dots along an axis into the two groups that differ
 *  most (Otsu's method). */
function split(dots: Dot[], axis: 0 | 1 | 2): number {
  const STEPS = 64;
  // Lightness runs from 0 to 1, the two colour axes stay within 0.4 of 0.
  const from = axis === 0 ? 0 : -0.5;
  const at = new Array<number>(STEPS).fill(0);
  for (const d of dots) at[Math.min(STEPS - 1, Math.floor((d.lab[axis] - from) * STEPS))] += d.weight;
  const all = sum(at);
  const moment = sum(at.map((n, i) => n * i));
  let [below, belowMoment, best, cut] = [0, 0, 0, 0];
  for (let i = 0; i < STEPS - 1; i++) {
    below += at[i];
    belowMoment += at[i] * i;
    if (below === 0 || below === all) continue;
    const gap = belowMoment / below - (moment - belowMoment) / (all - below);
    const spread = below * (all - below) * gap * gap;
    if (spread > best) [best, cut] = [spread, (i + 1) / STEPS];
  }
  return cut + from;
}
