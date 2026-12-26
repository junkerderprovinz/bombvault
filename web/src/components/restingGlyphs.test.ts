// Glyphs in lists, tab rows and menus rest grey and take the accent when they
// are reached, and a lit menu row or dropdown option fills with the accent, as
// GlimStone draws them. The colours live only in index.css, so this reads it.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const CSS = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "index.css"), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  ""
);

/** The selectors of a list, split on the commas outside any parentheses. */
function selectors(list: string): string[] {
  const out: string[] = [];
  let depth = 0;
  let from = 0;
  for (let i = 0; i < list.length; i++) {
    if (list[i] === "(") depth++;
    else if (list[i] === ")") depth--;
    else if (list[i] === "," && depth === 0) {
      out.push(list.slice(from, i));
      from = i + 1;
    }
  }
  out.push(list.slice(from));
  return out.map((s) => s.trim().replace(/\s+/g, " "));
}

/** Every declaration block whose selector list contains `selector`. */
function blocks(selector: string): string[] {
  const out: string[] = [];
  const rule = /([^{}]+)\{([^{}]*)\}/g;
  for (let m = rule.exec(CSS); m; m = rule.exec(CSS)) {
    if (selectors(m[1]!).includes(selector)) out.push(m[2]!);
  }
  return out;
}

const HUE_REST =
  ".glim-hue-icon:not(.glim-active, .glim-sel-seg, .glim-sel-tile, .glim-nav-row, .glim-settings-row) svg";

describe("resting glyphs", () => {
  it("rest grey on a hued item and take the accent on hover and focus", () => {
    expect(blocks(HUE_REST).join()).toMatch(/color:\s*var\(--stone-text-muted\)/);
    expect(blocks(`${HUE_REST.replace(" svg", "")}:is(:hover, :focus-visible) svg`).join()).toMatch(
      /color:\s*var\(--accent-glyph-lit\)/
    );
  });

  it("are never painted in the accent at rest", () => {
    expect(CSS).not.toMatch(/\.glim-hue-icon:not\([^)]*\) svg\s*\{\s*color:\s*var\(--accent\)/);
    expect(CSS).not.toMatch(
      /\.glim-sel-seg\.glim-hue-icon:not\(\.glim-active\) > svg\s*\{\s*color:\s*var\(--accent-glyph(-lit)?\)/
    );
  });

  it("rest grey on an idle segment and light up when it is reached", () => {
    expect(blocks(".glim-sel-seg.glim-hue-icon:not(.glim-active) > svg").join()).toMatch(
      /color:\s*var\(--stone-text-muted\)/
    );
    expect(blocks(".glim-sel-seg:not(.glim-active, :disabled):is(:hover, :focus-visible) > svg").join()).toMatch(
      /color:\s*var\(--accent-glyph-lit\)/
    );
  });

  it("rest grey in a dropdown and take the lit option's ink", () => {
    expect(blocks(".glim-select-item .glim-select-glyph").join()).toMatch(/color:\s*var\(--stone-text-muted\)/);
    const lit = blocks(".glim-select-item[data-highlighted]:not([data-disabled])").join();
    expect(lit).toMatch(/background-color:\s*var\(--accent-raised\)/);
    expect(lit).toMatch(/color:\s*var\(--accent-contrast\)/);
    expect(CSS).not.toMatch(/\.glim-select-item\[data-highlighted\]\s*\{\s*background:\s*var\(--hover\)/);
  });
});
