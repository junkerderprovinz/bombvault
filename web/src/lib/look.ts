// GlimStone's light, glyph style and layout, set as data-light, data-glyphs and
// data-layout on <html> and stored like the other look settings. index.css
// keys the light engine, the line drawings and the flat cards off the
// attributes; this file picks the values and stamps them.
import {
  applyLayout,
  applyLight,
  DEFAULT_LAYOUT,
  DEFAULT_LIGHT,
  LAYOUTS,
  LIGHT_LEVELS,
  LIGHT_STORED,
  stoneTap,
  type Layout,
  type Light,
} from "@glimstone/core/appearance";
import { applyGlyphs, DEFAULT_GLYPHS, GLYPH_STYLES, type GlyphStyle } from "@glimstone/core/glyphStyle";
import { save as saveDisplayPrefs } from "./displayPrefs";

export { GLYPH_STYLES, LAYOUTS, LIGHT_LEVELS, stoneTap, type GlyphStyle, type Layout, type Light };

const LIGHT_KEY = "bv-light";
const GLYPHS_KEY = "bv-glyphs";
const LAYOUT_KEY = "bv-layout";

function stored<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  const value = localStorage.getItem(key);
  return value !== null && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

/** The stored light, "edge" when unset or corrupt. A found "stone" survives the next reload. */
export function getLight(): Light {
  return stored(LIGHT_KEY, LIGHT_STORED, DEFAULT_LIGHT);
}

/** The stored glyph style, "filled" when unset or corrupt. */
export function getGlyphs(): GlyphStyle {
  return stored(GLYPHS_KEY, GLYPH_STYLES, DEFAULT_GLYPHS);
}

/** The stored layout, "cards" when unset or corrupt. */
export function getLayout(): Layout {
  return stored(LAYOUT_KEY, LAYOUTS, DEFAULT_LAYOUT);
}

/** setLight persists the choice and applies it at once. */
export function setLight(light: Light): void {
  localStorage.setItem(LIGHT_KEY, light);
  saveDisplayPrefs();
  applyLight(light);
}

/** setGlyphs persists the choice and applies it at once. */
export function setGlyphs(glyphs: GlyphStyle): void {
  localStorage.setItem(GLYPHS_KEY, glyphs);
  saveDisplayPrefs();
  applyGlyphs(glyphs);
}

/** setLayout persists the choice and applies it at once. */
export function setLayout(layout: Layout): void {
  localStorage.setItem(LAYOUT_KEY, layout);
  saveDisplayPrefs();
  applyLayout(layout);
}

/** Called in main.tsx before the first render, so the first paint already has
 *  the right light, glyphs and layout. */
export function applyStoredLook(): void {
  applyLight(getLight());
  applyGlyphs(getGlyphs());
  applyLayout(getLayout());
}
