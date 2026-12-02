// The contrast arithmetic of WCAG 2, and the inks the colour engine computes
// with it. Every ink handed out here reaches 4.5:1, the minimum for body text,
// whatever colour somebody picked or the device supplied.

/** The ratio body text needs, and the floor of every ink computed here. */
export const MIN_TEXT_CONTRAST = 4.5;

import { darkenTo, INK_LIGHTNESS, lightenTo, oklabOf, srgbOf, stoneOf } from "./oklab";

// Carbon's own ink: on a yellow accent a brown-tinted black reads as a smudge.
const DARK_INK = "#161616";
const WHITE = "#FFFFFF";
const BLACK = "#000000";

/**
 * The stone steps of index.css the inks are measured on, as the lightness, the
 * share of the accent's chroma and its cap: each theme's card, where accent
 * text mostly sits, and each theme's text, which a filled control's hover moves
 * toward. OLED's darker card only adds to the dark figure, so the dark ink
 * holds there as well. On light the step itself is set on surface2 and clears
 * it for any colour, so the card and the wash are the grounds left to check.
 */
export const STONE = {
  lightCard: [0.997, 0.01, 0.002],
  darkCard: [0.235, 0.07, 0.011],
  lightText: [0.2, 0.05, 0.009],
  darkText: [0.95, 0.03, 0.005],
} as const;
// The share of the accent in --accent-soft, which applyAccent writes.
const SOFT_SHARE = 0.14;

type Rgb = [number, number, number];

function validHex(hex: string): boolean {
  return /^#[0-9a-fA-F]{6}$/.test(hex);
}

function rgb(hex: string): Rgb {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function hexOf(c: Rgb): string {
  return "#" + c.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("").toUpperCase();
}

/** `amount` of `to` in `from`, the way color-mix() in srgb mixes. */
function mix(from: Rgb, to: Rgb, amount: number): Rgb {
  return [0, 1, 2].map((i) => from[i] + (to[i] - from[i]) * amount) as Rgb;
}

/**
 * Relative luminance. The channels are linearised first, because the raw
 * values overstate blue and understate green.
 */
function luminance(r: number, g: number, b: number): number {
  const lin = (v: number) => {
    const s = v / 255;
    return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

function ratio(a: Rgb, b: Rgb): number {
  const x = luminance(...a);
  const y = luminance(...b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** The WCAG contrast ratio of two `#rrggbb` colours, from 1 to 21. */
export function contrastRatio(a: string, b: string): number {
  return ratio(rgb(a), rgb(b));
}

/**
 * `from` moved toward `to` just far enough to reach the minimum against every
 * ground. The ratios only grow on the way, as long as `to` lies on the far side
 * of `from` from the grounds, so halving finds the least amount.
 */
function pushed(from: Rgb, to: Rgb, ...grounds: Rgb[]): string {
  const reaches = (t: number) => {
    const c = mix(from, to, t).map(Math.round) as Rgb;
    return grounds.every((g) => ratio(c, g) >= MIN_TEXT_CONTRAST);
  };
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 16; i++) {
    const mid = (lo + hi) / 2;
    if (reaches(mid)) hi = mid;
    else lo = mid;
  }
  return hexOf(mix(from, to, hi));
}

/**
 * The ink for text or a glyph on a fill of the given colour: white or Carbon's
 * near-black, whichever reads better. On the mid-tones where neither reaches
 * 4.5:1 the near-black goes on toward black until it does, which it always
 * can. An unparseable colour gets the near-black, the default accent's ink.
 */
export function contrastOn(hex: string): string {
  if (!validHex(hex)) return DARK_INK;
  const fill = rgb(hex);
  const onWhite = ratio(fill, rgb(WHITE));
  const onDark = ratio(fill, rgb(DARK_INK));
  if (onWhite > onDark && onWhite >= MIN_TEXT_CONTRAST) return WHITE;
  if (onDark >= MIN_TEXT_CONTRAST) return DARK_INK;
  return pushed(rgb(DARK_INK), rgb(BLACK), fill);
}

/**
 * The accent as text on each theme, where index.css's own OKLab step falls
 * short of 4.5:1 on the theme's grounds or on the accent's own wash. Undefined
 * for a theme means the step holds and nothing needs setting, which is the case
 * for every preset.
 *
 * Each starts from the stylesheet's step (oklab.ts) and, should that fall
 * short, goes on in sRGB: the light ink toward black, the dark ink toward white.
 */
export function accentInks(hex: string): { light: string | undefined; dark: string | undefined } {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const accent = rgb(hex);
  const light = rgb(darkenTo(hex, INK_LIGHTNESS.light));
  const dark = rgb(lightenTo(hex, INK_LIGHTNESS.dark));
  const lightCard = rgb(stoneOf(hex, ...STONE.lightCard));
  const darkCard = rgb(stoneOf(hex, ...STONE.darkCard));
  // The wash darkens the light card and lightens the dark one, so it is the
  // tighter ground on either theme.
  const lightGrounds = [lightCard, mix(lightCard, accent, SOFT_SHARE).map(Math.round) as Rgb];
  const darkGrounds = [darkCard, mix(darkCard, accent, SOFT_SHARE).map(Math.round) as Rgb];
  const reads = (ink: Rgb, grounds: Rgb[]) => grounds.every((g) => ratio(ink, g) >= MIN_TEXT_CONTRAST);
  return {
    light: reads(light, lightGrounds) ? undefined : pushed(light, rgb(BLACK), ...lightGrounds),
    dark: reads(dark, darkGrounds) ? undefined : pushed(dark, rgb(WHITE), ...darkGrounds),
  };
}

// The share of the theme's text in the hover's color-mix() in index.css.
const HOVER_STEP = 0.15;

/** The least contrast between a control's resting fill and its hovered one, so a hover always shows. */
export const MIN_HOVER_STEP = 1.08;

/**
 * The hover of an accent fill on each theme, where index.css's step toward the
 * text colour would take the fill's ink under 4.5:1 or barely move the fill.
 * The first happens on the mid-tones, where the ink only just clears the fill:
 * a grey such as #777777 carries a dark ink, and on the light theme its hover
 * darkens toward it. The second happens where the accent is already close to
 * the text colour, as a light accent is on the dark theme. The hover then
 * takes the same step away from the ink, or toward it where that moves the
 * fill too little, keeping the ink at 4.5:1. Undefined means the stylesheet's
 * step holds.
 */
export function accentHovers(hex: string): { light: string | undefined; dark: string | undefined } {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const fill = rgb(hex);
  const ink = rgb(contrastOn(hex));
  const away = luminance(...ink) > luminance(...fill) ? rgb(BLACK) : rgb(WHITE);
  const step = (to: Rgb) => mix(fill, to, HOVER_STEP).map(Math.round) as Rgb;
  const reads = (c: Rgb) => ratio(ink, c) >= MIN_TEXT_CONTRAST;
  const shows = (c: Rgb) => ratio(fill, c) >= MIN_HOVER_STEP;
  const hover = (text: string) => {
    if (reads(step(rgb(text))) && shows(step(rgb(text)))) return undefined;
    const steps = [step(away), step(ink)].filter(reads);
    return hexOf(steps.find(shows) ?? steps[0] ?? step(away));
  };
  return { light: hover(stoneOf(hex, ...STONE.lightText)), dark: hover(stoneOf(hex, ...STONE.darkText)) };
}

/**
 * --hover-raised in index.css: its OKLab lightness on each theme and the share
 * of the accent's chroma it takes.
 */
export const HOVER_RAISED = { light: 0.86, dark: 0.41, oled: 0.405, chroma: 0.22 } as const;

/**
 * The accent a quiet button fills with under the pointer where it rests on
 * --hover-raised, as a list row's action does on the lit row. A light accent
 * can sit within a hair of that step on the light theme, and a deep one on the
 * dark themes. There the fill moves in OKLab one step further the way the ramp
 * goes, deeper on light and lighter on dark, just far enough to clear
 * MIN_HOVER_STEP, and keeps its hue and its ink. Undefined means the accent
 * itself clears the step.
 */
export function accentRaised(hex: string): { light: string | undefined; dark: string | undefined } {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const [l, a, b] = oklabOf(hex);
  const raised = (lightness: number) => srgbOf([lightness, a * HOVER_RAISED.chroma, b * HOVER_RAISED.chroma]);
  const step = (grounds: string[], to: (lightness: number) => string, end: number) => {
    const clears = (lightness: number) => grounds.every((g) => contrastRatio(to(lightness), g) >= MIN_HOVER_STEP);
    if (clears(l)) return undefined;
    let near = l;
    let far = end;
    for (let i = 0; i < 16; i++) {
      const mid = (near + far) / 2;
      if (clears(mid)) far = mid;
      else near = mid;
    }
    return to(far);
  };
  return {
    light: step([raised(HOVER_RAISED.light)], (lightness) => darkenTo(hex, lightness), 0),
    dark: step([raised(HOVER_RAISED.dark), raised(HOVER_RAISED.oled)], (lightness) => lightenTo(hex, lightness), 1),
  };
}

/**
 * accentRaised as one value for both themes, for a colour the stylesheet only
 * meets through a custom property on the root, such as a rainbow position.
 */
export function raisedCss(hex: string): string {
  const { light, dark } = accentRaised(hex);
  return light || dark ? `light-dark(${light ?? hex}, ${dark ?? hex})` : hex;
}
