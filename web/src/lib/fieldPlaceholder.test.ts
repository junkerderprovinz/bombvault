// A placeholder is the only hint some fields give, so it is measured against
// the fills a field rests on: the stone steps and the field's washes over a
// card and a well. Muted text falls under 4.5:1 on a well's field, the sub step
// reads 4.5:1 or more on all of them.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { DEFAULT_ACCENT_PRESETS } from "./accent";
import { contrastRatio, MIN_TEXT_CONTRAST } from "./contrast";
import { block, CSS, DARK_BLOCK, LIGHT_BLOCK, painted, washed } from "./stoneTokens.testsupport";

const SRC = join(dirname(fileURLToPath(import.meta.url)), "..");

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((entry) => {
    const path = join(dir, entry);
    if (statSync(path).isDirectory()) return sources(path);
    return /\.tsx?$/.test(entry) && !/\.test\.tsx?$/.test(entry) ? [path] : [];
  });
}

// The field washes of index.css: rest on a card, rest in a well, and focus.
const WASHES = {
  dark: { toward: "white", rest: 0.075, well: 0.09, focus: 0.13 },
  light: { toward: "black", rest: 0.05, well: 0.06, focus: 0.14 },
} as const;

describe("a focused field on the light theme", () => {
  it("takes a wash of the accent, and of its own hue in a rainbow position", () => {
    const steps = [...CSS.matchAll(/--field-focus:\s*([^;]+);/g)].map((m) => m[1]);
    expect(steps).toHaveLength(2);
    for (const step of steps) expect(step).toMatch(/^light-dark\(color-mix\(in srgb, var\(--accent\) 14%, transparent\),/);
    expect(CSS).toMatch(/\[data-rainbow\] \.glim-hue \{\s*--accent: var\(--item-hue\);[^}]*--field-focus:/);
  });
});

describe("a field's placeholder", () => {
  for (const [theme, selector] of [
    ["dark", DARK_BLOCK],
    ["light", LIGHT_BLOCK],
  ] as const) {
    it(`reads at 4.5:1 on every field fill of the ${theme} theme`, () => {
      const misses: string[] = [];
      for (const accent of DEFAULT_ACCENT_PRESETS) {
        const tokens = painted(block(selector), accent);
        const wash = WASHES[theme];
        const fills: Record<string, string> = {
          ground: tokens["stone-ground"],
          card: tokens["stone-surface"],
          surface2: tokens["stone-surface2"],
          surface3: tokens["stone-surface3"],
          rest: washed(tokens["stone-surface"], wash.toward, wash.rest),
          well: washed(tokens["stone-surface2"], wash.toward, wash.well),
          focus: washed(tokens["stone-surface"], theme === "light" ? accent : wash.toward, wash.focus),
          "focus in a well": washed(tokens["stone-surface2"], theme === "light" ? accent : wash.toward, wash.focus),
        };
        for (const [name, fill] of Object.entries(fills)) {
          const r = contrastRatio(tokens["field-placeholder"], fill);
          if (r < MIN_TEXT_CONTRAST) misses.push(`${accent} on ${name}: ${r.toFixed(2)}`);
        }
      }
      expect(misses).toEqual([]);
    });
  }

  it("is what every placeholder in the stylesheet and the markup is painted with", () => {
    const rules = [...CSS.matchAll(/::placeholder\s*\{([^}]*)\}/g)].map((m) => m[1]);
    for (const rule of rules.filter((r) => /\bcolor:/.test(r))) {
      expect(rule).toContain("var(--field-placeholder)");
    }
    const utilities = sources(SRC).flatMap((path) =>
      [...readFileSync(path, "utf8").matchAll(/placeholder:text-(?!(?:xs|sm|base|lg|\d?xl)\b)([\w-]+)/g)].map(
        (m) => `${path}: ${m[1]}`,
      ),
    );
    expect(utilities.length).toBeGreaterThan(0);
    for (const u of utilities) expect(u).toMatch(/: fieldPlaceholder$/);
  });
});
