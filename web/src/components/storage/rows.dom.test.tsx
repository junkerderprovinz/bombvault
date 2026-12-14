// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { Selector, type SelectorItem, type SelectorVariant } from "../Selector";
import { SettingRow } from "./rows";

// jsdom applies plain rules but neither Tailwind's utilities nor anything
// under an at-rule, so the test loads index.css's top-level rules alone.
function topLevelRules(css: string): string {
  const rules: string[] = [];
  let depth = 0;
  let start = 0;
  for (let i = 0; i < css.length; i++) {
    if (css[i] === "{") {
      if (depth === 0) start = i;
      depth++;
    } else if (css[i] === "}") {
      depth--;
      if (depth === 0) {
        const prelude = css.slice(css.lastIndexOf("}", start) + 1, start).replace(/\/\*[\s\S]*?\*\//g, "").trim();
        if (!prelude.startsWith("@")) rules.push(`${prelude} ${css.slice(start, i + 1)}`);
      }
    }
  }
  return rules.join("\n");
}

beforeAll(() => {
  const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "../../index.css"), "utf8");
  const style = document.createElement("style");
  style.textContent = topLevelRules(css);
  document.head.append(style);
});

afterEach(cleanup);

const GLYPHS: SelectorItem[] = [
  { id: "filled", label: "Filled", icon: <svg /> },
  { id: "line", label: "Line", icon: <svg /> },
];
const WORDS: SelectorItem[] = [
  { id: "never", label: "Never" },
  { id: "always", label: "Always" },
];

function strip(items: SelectorItem[], variant?: SelectorVariant) {
  return <Selector items={items} label="Glyphs" select="one" active={items[0]!.id} onChange={() => {}} variant={variant} inline />;
}

const heights = () => screen.getAllByRole("tab").map((seg) => getComputedStyle(seg).height);

describe("a selector in a settings row", () => {
  // The groove's ring is 0.2rem on each side, so 25.6px segments make the
  // whole control 32px, the height of a field.
  it("is as tall as a field, groove and all", () => {
    render(<SettingRow label="Glyphs">{strip(GLYPHS)}</SettingRow>);
    expect(heights()).toEqual(["25.6px", "25.6px"]);
  });

  it("is as tall as a field when its segments are only words", () => {
    render(<SettingRow label="Notify">{strip(WORDS)}</SettingRow>);
    expect(heights()).toEqual(["25.6px", "25.6px"]);
  });

  it("gives chips without a groove the field height itself", () => {
    render(<SettingRow label="Notify">{strip(WORDS, "chip")}</SettingRow>);
    expect(heights()).toEqual(["32px", "32px"]);
  });

  it("leaves a selector outside a settings row at the button height", () => {
    render(strip(GLYPHS));
    expect(heights()).toEqual(["32px", "32px"]);
  });
});
