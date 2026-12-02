import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { DEFAULT_ACCENT_PRESETS } from "./accent";
import {
  HOVER_RAISED,
  MIN_HOVER_STEP,
  MIN_TEXT_CONTRAST,
  STONE,
  accentHovers,
  accentInks,
  accentRaised,
  contrastOn,
  contrastRatio,
  raisedCss,
} from "./contrast";
import { darkenTo, INK_LIGHTNESS, lightenTo, oklabOf, srgbOf, stoneOf } from "./oklab";

const CSS = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "index.css"), "utf8");

// The colours a picker or a device can hand the engine that the presets never
// come near: the two ends, the grey in the middle, and two saturated hues.
const HARD = {
  nearWhite: "#FAFAFA",
  nearBlack: "#0A0A0A",
  midGrey: "#777777",
  blue: "#0000FF",
  yellow: "#FFFF00",
};

// --accent-soft over a ground: 14% of the accent.
function wash(ground: string, accent: string): string {
  const channels = (h: string) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
  const a = channels(accent);
  return "#" + channels(ground).map((v, i) => Math.round(v + (a[i] - v) * 0.14).toString(16).padStart(2, "0")).join("");
}

describe("the ink on a fill", () => {
  it.each(Object.entries(HARD))("reaches 4.5:1 on %s", (_name, hex) => {
    expect(contrastRatio(hex, contrastOn(hex))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it("goes past the near-black toward black on a mid-tone neither ink reads on", () => {
    const ink = contrastOn(HARD.midGrey);
    expect(ink).not.toBe("#161616");
    expect(ink).not.toBe("#FFFFFF");
    expect(contrastRatio(HARD.midGrey, ink)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it("keeps the near-black on every preset", () => {
    for (const hex of DEFAULT_ACCENT_PRESETS) expect(contrastOn(hex)).toBe("#161616");
  });
});

describe("accent text", () => {
  it("needs nothing set for any preset", () => {
    for (const hex of DEFAULT_ACCENT_PRESETS) expect(accentInks(hex)).toEqual({ light: undefined, dark: undefined });
  });

  it.each(Object.entries(HARD))("reaches 4.5:1 on both themes for %s", (_name, hex) => {
    const inks = accentInks(hex);
    const light = inks.light ?? darkenTo(hex, INK_LIGHTNESS.light);
    const dark = inks.dark ?? lightenTo(hex, INK_LIGHTNESS.dark);
    expect(contrastRatio(light, stoneOf(hex, 0.955, 0.03, 0.005))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    expect(contrastRatio(light, stoneOf(hex, ...STONE.lightCard))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    expect(contrastRatio(dark, stoneOf(hex, ...STONE.darkCard))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    // OLED's card.
    expect(contrastRatio(dark, stoneOf(hex, 0.22, 0.07, 0.011))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it.each(Object.entries(HARD))("reads at 4.5:1 on its own wash on both themes for %s", (_name, hex) => {
    const inks = accentInks(hex);
    const lightCard = stoneOf(hex, ...STONE.lightCard);
    const darkCard = stoneOf(hex, ...STONE.darkCard);
    expect(contrastRatio(inks.light ?? darkenTo(hex, INK_LIGHTNESS.light), wash(lightCard, hex))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    expect(contrastRatio(inks.dark ?? lightenTo(hex, INK_LIGHTNESS.dark), wash(darkCard, hex))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it("needs nothing set for any colour across the picker", () => {
    // Twelve hues at four chromas on four lightness steps.
    const sweep = [0.45, 0.6, 0.75, 0.9].flatMap((l) =>
      [0.02, 0.08, 0.2, 0.3].flatMap((c) =>
        Array.from({ length: 12 }, (_, i) => srgbOf([l, c * Math.cos((i * Math.PI) / 6), c * Math.sin((i * Math.PI) / 6)])),
      ),
    );
    expect(sweep.filter((hex) => accentInks(hex).light || accentInks(hex).dark)).toEqual([]);
  });

  it("sets nothing for a value that is not a colour", () => {
    expect(accentInks("system")).toEqual({ light: undefined, dark: undefined });
  });
});

// The hover as index.css mixes it: 85% of the fill, the rest the text colour.
function hoverMix(hex: string, text: string): string {
  const parts = (h: string) => {
    const n = parseInt(h.slice(1), 16);
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
  };
  const f = parts(hex);
  const t = parts(text);
  return "#" + f.map((v, i) => Math.round(v + (t[i] - v) * 0.15).toString(16).padStart(2, "0")).join("");
}

describe("the hover of an accent fill", () => {
  it("steps a light accent toward its ink on the dark theme, where the step toward the text would barely move it", () => {
    const { light, dark } = accentHovers("#FCC419");
    expect(light).toBeUndefined();
    expect(contrastRatio("#FCC419", dark!)).toBeGreaterThanOrEqual(MIN_HOVER_STEP);
    expect(contrastRatio(contrastOn("#FCC419"), dark!)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it("hovers every preset a visible step on both themes and keeps its ink", () => {
    for (const hex of DEFAULT_ACCENT_PRESETS) {
      const hovers = accentHovers(hex);
      const light = hovers.light ?? hoverMix(hex, stoneOf(hex, ...STONE.lightText));
      const dark = hovers.dark ?? hoverMix(hex, stoneOf(hex, ...STONE.darkText));
      for (const hover of [light, dark]) {
        expect(contrastRatio(hex, hover), hex).toBeGreaterThanOrEqual(MIN_HOVER_STEP);
        expect(contrastRatio(contrastOn(hex), hover), hex).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
      }
    }
  });

  it.each(Object.entries(HARD))("keeps the fill's ink at 4.5:1 under the pointer on both themes for %s", (_name, hex) => {
    const ink = contrastOn(hex);
    const hovers = accentHovers(hex);
    expect(contrastRatio(ink, hovers.light ?? hoverMix(hex, stoneOf(hex, ...STONE.lightText)))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    expect(contrastRatio(ink, hovers.dark ?? hoverMix(hex, stoneOf(hex, ...STONE.darkText)))).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it("steps a mid-grey away from its dark ink on the light theme instead of toward it", () => {
    const light = accentHovers(HARD.midGrey).light;
    expect(light).toBeDefined();
    expect(contrastRatio(light!, "#ffffff")).toBeLessThan(contrastRatio(HARD.midGrey, "#ffffff"));
  });

  it("sets nothing for a value that is not a colour", () => {
    expect(accentHovers("system")).toEqual({ light: undefined, dark: undefined });
  });
});

// --hover-raised for an accent as index.css paints it, at one theme's lightness.
function raisedHover(hex: string, lightness: number): string {
  const [, a, b] = oklabOf(hex);
  return srgbOf([lightness, a * HOVER_RAISED.chroma, b * HOVER_RAISED.chroma]);
}

const lighter = (a: string, b: string) => contrastRatio(a, "#000000") > contrastRatio(b, "#000000");

describe("a quiet button's fill on the lit row", () => {
  it("is measured on the raised hover index.css paints", () => {
    const step = (l: number) => `oklab(from var(--accent) ${l} calc(a * var(--hover-chroma)) calc(b * var(--hover-chroma)))`;
    expect(CSS).toContain(`--hover-chroma: ${HOVER_RAISED.chroma};`);
    expect(CSS).toContain(`--hover-raised: light-dark(${step(HOVER_RAISED.light)}, ${step(HOVER_RAISED.dark)});`);
    expect(CSS).toContain(`--hover-raised: light-dark(${step(HOVER_RAISED.light)}, ${step(HOVER_RAISED.oled)});`);
  });

  it("takes Sunflower a deeper step on the light theme and leaves it alone on the dark ones", () => {
    const { light, dark } = accentRaised("#FCC419");
    expect(light).toBeDefined();
    expect(lighter("#FCC419", light!)).toBe(true);
    expect(contrastRatio(light!, raisedHover("#FCC419", HOVER_RAISED.light))).toBeGreaterThanOrEqual(MIN_HOVER_STEP);
    expect(contrastRatio(contrastOn("#FCC419"), light!)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    expect(dark).toBeUndefined();
  });

  it("leaves every other preset its own fill", () => {
    for (const hex of DEFAULT_ACCENT_PRESETS.filter((hex) => hex !== "#FCC419")) {
      expect(accentRaised(hex), hex).toEqual({ light: undefined, dark: undefined });
    }
  });

  it("stands every colour a visible step off the raised hover, the way the ramp goes, and keeps its ink", () => {
    const ramps = [
      ["light", [HOVER_RAISED.light], false],
      ["dark", [HOVER_RAISED.dark, HOVER_RAISED.oled], true],
    ] as const;
    const misses: string[] = [];
    for (let r = 0; r < 256; r += 15) {
      for (let g = 0; g < 256; g += 15) {
        for (let b = 0; b < 256; b += 15) {
          const hex = "#" + [r, g, b].map((v) => v.toString(16).padStart(2, "0")).join("").toUpperCase();
          const ink = contrastOn(hex);
          const raised = accentRaised(hex);
          for (const [theme, steps, up] of ramps) {
            const grounds = steps.map((l) => raisedHover(hex, l));
            const clears = (c: string) => grounds.every((ground) => contrastRatio(c, ground) >= MIN_HOVER_STEP);
            const fill = raised[theme] ?? hex;
            if (!clears(fill)) misses.push(`${hex} on ${theme}: ${fill} within a hair of the raised hover`);
            if (raised[theme] && clears(hex)) misses.push(`${hex} on ${theme}: moved though it stood clear`);
            if (raised[theme] && lighter(fill, hex) !== up) misses.push(`${hex} on ${theme}: moved against the ramp`);
            if (contrastRatio(ink, fill) < MIN_TEXT_CONTRAST) misses.push(`${hex} on ${theme}: its ink at ${contrastRatio(ink, fill).toFixed(2)}:1`);
          }
        }
      }
    }
    expect(misses).toEqual([]);
  });

  it("gives a rainbow position one value for both themes", () => {
    expect(raisedCss("#FCC419")).toBe(`light-dark(${accentRaised("#FCC419").light}, #FCC419)`);
    expect(raisedCss("#1D99F3")).toBe("#1D99F3");
  });

  it("sets nothing for a value that is not a colour", () => {
    expect(accentRaised("system")).toEqual({ light: undefined, dark: undefined });
  });
});
