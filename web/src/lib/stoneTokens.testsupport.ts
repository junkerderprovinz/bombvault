// Reads the stone steps of a theme block in index.css and paints them as hex
// for a given accent, the way the browser resolves
// `oklch(from var(--tone) L calc(min(calc(c * S), CAP) * var(--tone-strength)) h)`
// with the ground tone following the accent at its default strength of 1.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { stoneOf } from "./oklab";

export const CSS = readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "index.css"), "utf8");

export const DARK_BLOCK = ':root,\n[data-theme="dark"]';
export const LIGHT_BLOCK = '[data-theme="light"]';
export const OLED_BLOCK = '[data-theme="dark"][data-oled]';

const STONE = /^oklch\(from var\(--tone\) ([\d.]+) calc\(min\(calc\(c \* ([\d.]+)\), ([\d.]+)\) \* var\(--tone-strength\)\) h\)$/;

/** The body of the first rule whose selector is exactly `selector`, without its
 *  comments and with the space after each property name evened out. */
export function block(selector: string): string {
  const start = CSS.indexOf(`\n${selector} {\n`);
  if (start < 0) throw new Error(`no block ${selector}`);
  return CSS.slice(start, CSS.indexOf("\n}\n", start))
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/(--[\w-]+):\s+/g, "$1: ");
}

/** Every token of `body` that is a stone step or a hex, painted for `accent`. */
export function painted(body: string, accent: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [, name, raw] of body.matchAll(/--([\w-]+):\s*([^;]+);/g)) {
    const value = raw.trim();
    const step = STONE.exec(value);
    if (step) out[name] = stoneOf(accent, Number(step[1]), Number(step[2]), Number(step[3]));
    else if (/^#[0-9a-fA-F]{6}$/.test(value)) out[name] = value;
  }
  return out;
}

/** `share` of white, black or a hex laid over `ground`, as a translucent wash paints it. */
export function washed(ground: string, toward: string, share: number): string {
  const channels = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const end = channels({ white: "#ffffff", black: "#000000" }[toward] ?? toward);
  return "#" + channels(ground).map((v, i) => Math.round(v + (end[i] - v) * share).toString(16).padStart(2, "0")).join("");
}
