// The busy ring turns at the same pace as KnightLoader's at every level, and its
// inner arc starts ahead through `rotate` so the turn on `transform` ends
// where the next lap begins.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const CSS = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "index.css"), "utf8").replace(/\r\n/g, "\n");

function spinMs(selector: string): number {
  // The bare root block is the first to declare the token.
  const at = selector === ":root" ? CSS.lastIndexOf(":root {\n", CSS.indexOf("--motion-spin-dur:")) : CSS.indexOf(selector + " {\n");
  const body = CSS.slice(at, CSS.indexOf("\n}", at));
  const value = body.match(/--motion-spin-dur:\s*(\d+)ms;/)?.[1];
  if (!value) throw new Error(`no --motion-spin-dur in ${selector}`);
  return Number(value);
}

describe("the busy ring", () => {
  it("turns at the pace KnightLoader's ring does at every level", () => {
    expect(spinMs(':root[data-motion="subtle"]')).toBe(1200);
    expect(spinMs(":root")).toBe(800);
    expect(spinMs(':root[data-motion="storm"]')).toBe(500);
    expect(spinMs(':root[data-motion="off"]')).toBe(60000);
  });

  it("starts the inner arc ahead outside the property it turns", () => {
    const inner = CSS.match(/\.glim-busy-ring-arc--inner\s*\{([^}]*)\}/)?.[1] ?? "";
    expect(inner).not.toMatch(/transform:/);
    expect(inner).toMatch(/rotate:\s*-0\.4turn;/);
  });
});
