// A filled control answers the pointer by a colour step (rule 21): the accent
// reads --accent-hover, a state button's wash deepens, a surface takes
// --hover (hoverTint.test.ts). Opacity would let the card show through and
// brightness() moves light and dark themes the same way, so neither may come
// back as a hover.
//
// Raising an element from hidden to shown, `hover:opacity-100`, is a reveal and
// not a step, so it stays allowed.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const SRC = join(dirname(fileURLToPath(import.meta.url)), "..");
const CSS = readFileSync(join(SRC, "index.css"), "utf8");

/** The rail's logo is a picture with no fill to step, so it dims instead. */
const ALLOWED = ["components/Sidebar.tsx hover:opacity-90"];

const DIMMING = /\b(?:hover|group-hover|peer-hover):(?:opacity-(?!100\b)\d+|brightness-\d+|saturate-\d+|\[filter:[^\]]*\])/g;

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return name === "locales" ? [] : sources(path);
    return /\.tsx?$/.test(name) && !/\.test\.tsx?$/.test(name) ? [path] : [];
  });
}

describe("hover by a colour step", () => {
  it("steps the accent toward the text and deepens a state button's wash", () => {
    expect(CSS).toMatch(/--accent-hover:\s*var\(--accent-hover-picked, color-mix\(in srgb, var\(--accent\) 85%, var\(--stone-text\)\)\)/);
    for (const tone of ["ok", "fail", "warn"]) {
      expect(CSS).toMatch(new RegExp(`--status-${tone}-wash:\\s*color-mix\\(in srgb, var\\(--status-${tone}-solid\\) 17%, transparent\\)`));
      // A little less deep on the dark ramp, so the hue's words keep 4.5:1 on it over a well.
      expect(CSS).toMatch(
        new RegExp(`--status-${tone}-wash-hover:\\s*light-dark\\(color-mix\\(in srgb, var\\(--status-${tone}-solid\\) 24%, transparent\\), color-mix\\(in srgb, var\\(--status-${tone}-solid\\) 22%, transparent\\)\\)`),
      );
    }
  });

  it("fills a quiet action on the lit row a step off --hover-raised, in a rainbow position's hue too", () => {
    expect(CSS).toMatch(/--accent-raised:\s*var\(--accent-raised-picked, var\(--accent\)\);/);
    const position = CSS.match(/\[data-rainbow\] \.glim-hue \{([^}]*--accent: var\(--item-hue\);[^}]*)\}/)?.[1] ?? "";
    for (const line of ["--accent-raised: var(--item-hue-raised);", "--color-accentRaised: var(--accent-raised);", "--color-hoverRaised: var(--hover-raised);"]) {
      expect(position).toContain(line);
    }
    const fills = [...CSS.matchAll(/([^{}]*\.glim-list-row[^{}]*\.glim-btn-subtle[^{}]*)\{([^{}]*background-color:[^{}]*)\}/g)];
    expect(fills.length).toBeGreaterThan(0);
    for (const [, selector, body] of fills) expect(body.trim(), selector.trim()).toBe("background-color: var(--accent-raised);");
  });

  it("leaves a disabled GlimStone button its wash under the pointer", () => {
    for (const tone of ["accent", "neutral", "subtle", "ok", "danger", "warn"]) {
      expect(CSS).not.toContain(`.glim-btn--${tone}:hover`);
      expect(CSS).toContain(`.glim-btn--${tone}:not(:disabled):hover`);
    }
  });

  it("dims nothing under the pointer in a component", () => {
    const files = sources(SRC);
    expect(files.length).toBeGreaterThan(100);
    const found: string[] = [];
    for (const path of files) {
      const name = path.slice(SRC.length + 1).replace(/\\/g, "/");
      const text = readFileSync(path, "utf8");
      for (const m of text.matchAll(DIMMING)) {
        if (ALLOWED.includes(`${name} ${m[0]}`)) continue;
        found.push(`${name}:${text.slice(0, m.index).split("\n").length} ${m[0]}`);
      }
    }
    expect(found).toEqual([]);
  });

  it("brightens nothing under the pointer in the stylesheet", () => {
    const found: string[] = [];
    for (const rule of CSS.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      const [, selector, body] = rule;
      if (!/:hover|:is\([^)]*:hover/.test(selector)) continue;
      // Turning a mark white on a brand's fill is a colour, not a step.
      if (/brightness\((?!0\)\s*invert)/.test(body)) found.push(selector.trim());
    }
    expect(found).toEqual([]);
  });
});
