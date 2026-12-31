// The focus ring is the accent's ink, opaque, so it follows a picked accent and
// a rainbow position. It stands on the ground around a control: the page, the
// rail, a card, a well or a row's hover. A field shows its focus with a fill of
// its own instead.
import { describe, expect, it } from "vitest";
import { DEFAULT_ACCENT_PRESETS } from "./accent";
import { hueVars, RAINBOW } from "./appearance";
import { accentInks, contrastRatio, MIN_TEXT_CONTRAST } from "./contrast";
import { darkenTo, darkInkCss, inkCss, INK_LIGHTNESS, lightenTo, lightInkCss, oklabOf, srgbOf } from "./oklab";
import { block, CSS, DARK_BLOCK, LIGHT_BLOCK, OLED_BLOCK, painted } from "./stoneTokens.testsupport";

const MIN_GRAPHIC_CONTRAST = 3;
const RING_GROUNDS = ["stone-ground", "stone-sidebar", "stone-surface", "stone-surface2", "hover"];

/** A row's hover as index.css paints it: `lightness` with 0.22 of the accent's chroma. */
function hover(accent: string, lightness: number): string {
  const [, a, b] = oklabOf(accent);
  return srgbOf([lightness, a * 0.22, b * 0.22]);
}
const PICKED = ["#FFFF00", "#0000FF", "#777777", "#FAFAFA", "#050505"];

const darkInk = (hex: string) => accentInks(hex).dark ?? lightenTo(hex, INK_LIGHTNESS.dark);
const lightInk = (hex: string) => accentInks(hex).light ?? darkenTo(hex, INK_LIGHTNESS.light);
// The stone takes its tint from the accent the ring stands beside, and a
// rainbow position sits on the stone of the one accent.
const THEMES = {
  dark: { grounds: (accent: string) => ({ ...painted(block(DARK_BLOCK), accent), hover: hover(accent, 0.345) }), ink: darkInk, step: (hue: string) => lightenTo(hue, INK_LIGHTNESS.dark) },
  OLED: {
    grounds: (accent: string) => ({ ...painted(block(DARK_BLOCK), accent), ...painted(block(OLED_BLOCK), accent), hover: hover(accent, 0.315) }),
    ink: darkInk,
    step: (hue: string) => lightenTo(hue, INK_LIGHTNESS.dark),
  },
  light: { grounds: (accent: string) => ({ ...painted(block(LIGHT_BLOCK), accent), hover: hover(accent, 0.885) }), ink: lightInk, step: (hue: string) => darkenTo(hue, INK_LIGHTNESS.light) },
};

describe("the focus ring", () => {
  it("is the ink of a control's own fill where that fill is the accent", () => {
    const rule = /\.glim-nav-search \{([^}]*)\}/.exec(CSS)![1];
    expect(rule).toContain("--focus-ring: var(--accent-contrast);");
  });

  it("is the accent's ink in every theme block, which derives it on the OKLab steps", () => {
    const flat = [...CSS.matchAll(/--focus-ring(?:-flat)?:\s*([^;]+);/g)]
      .map((m) => m[1].trim())
      .filter((value) => !value.includes("--item-hue-ring") && value !== "var(--accent-contrast)");
    expect(flat.length).toBeGreaterThan(0);
    for (const value of flat) expect(value).toBe("var(--accent-text)");
    expect(block(DARK_BLOCK)).toContain(`--accent-text: var(--accent-ink-dark, ${darkInkCss("var(--accent)")});`);
    expect(block(LIGHT_BLOCK)).toContain(`--accent-text: var(--accent-ink-light, ${lightInkCss("var(--accent)")});`);
  });

  for (const [theme, { grounds, ink, step }] of Object.entries(THEMES)) {
    it(`reaches 3:1 around a control for every preset and picked accent on ${theme}`, () => {
      const misses = [...DEFAULT_ACCENT_PRESETS, ...PICKED].flatMap((hex) =>
        RING_GROUNDS.map((g) => [g, contrastRatio(ink(hex), grounds(hex)[g])] as const)
          .filter(([, r]) => r < MIN_GRAPHIC_CONTRAST)
          .map(([g, r]) => `${hex} on ${g}: ${r.toFixed(2)}:1`),
      );
      expect(misses).toEqual([]);
    });

    it(`gives every rainbow position a ring at 3:1 and an ink at 4.5:1 on ${theme}`, () => {
      const stone = grounds(RAINBOW[2]);
      const misses = RAINBOW.flatMap((hue) => [
        ...RING_GROUNDS.filter((g) => contrastRatio(step(hue), stone[g]) < MIN_GRAPHIC_CONTRAST).map((g) => `${hue} ring on ${g}`),
        ...(contrastRatio(step(hue), stone["stone-surface"]) < MIN_TEXT_CONTRAST ? [`${hue} ink on the card`] : []),
      ]);
      expect(misses).toEqual([]);
    });
  }

  it("takes a rainbow position's ink for its ring", () => {
    expect(hueVars(5)["--item-hue-ring"]).toBe(inkCss("var(--rb-5)"));
  });
});
