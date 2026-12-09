// GlimStone's light, glyph style, layout and ground tone, set as data-light,
// data-glyphs, data-layout, data-tone and --tone on <html> and stored like the
// other look settings. index.css keys the light engine, the line drawings, the
// flat cards and the stone's lean off them; this file picks the values and
// stamps them.
import {
  applyLayout,
  applyLight,
  applyTone,
  applyToneStrength,
  DEFAULT_LAYOUT,
  DEFAULT_LIGHT,
  DEFAULT_TONE_STRENGTH,
  LAYOUTS,
  LIGHT_LEVELS,
  LIGHT_STORED,
  stoneTap,
  TONE_STRENGTHS,
  type Layout,
  type Light,
  type ToneStrength,
} from "@glimstone/core/appearance";
import { applyGlyphs, DEFAULT_GLYPHS, GLYPH_STYLES, type GlyphStyle } from "@glimstone/core/glyphStyle";
import { parseHex } from "./accent";
import { save as saveDisplayPrefs } from "./displayPrefs";

export { GLYPH_STYLES, LAYOUTS, LIGHT_LEVELS, stoneTap, TONE_STRENGTHS, type GlyphStyle, type Layout, type Light, type ToneStrength };

const LIGHT_KEY = "bv-light";
const GLYPHS_KEY = "bv-glyphs";
const LAYOUT_KEY = "bv-layout";
const TONE_KEY = "bv-tone";
const TONE_STRENGTH_KEY = "bv-tone-strength";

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

/** The stone's own colour, or undefined while it follows the accent. */
export function getTone(): string | undefined {
  const value = localStorage.getItem(TONE_KEY);
  return value !== null && parseHex(value) ? value : undefined;
}

/** The stored strength of the ground tone, "soft" when unset or corrupt. */
export function getToneStrength(): ToneStrength {
  return stored(TONE_STRENGTH_KEY, TONE_STRENGTHS, DEFAULT_TONE_STRENGTH);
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

/** setTone persists the stone's colour, or with undefined lets it follow the
 *  accent again, and applies it at once. */
export function setTone(tone: string | undefined): void {
  if (tone) localStorage.setItem(TONE_KEY, tone);
  else localStorage.removeItem(TONE_KEY);
  saveDisplayPrefs();
  applyTone(tone);
}

/** setToneStrength persists the choice and applies it at once. */
export function setToneStrength(strength: ToneStrength): void {
  localStorage.setItem(TONE_STRENGTH_KEY, strength);
  saveDisplayPrefs();
  applyToneStrength(strength);
}

/** Called in main.tsx before the first render, so the first paint already has
 *  the right light, glyphs and layout. */
export function applyStoredLook(): void {
  applyLight(getLight());
  applyGlyphs(getGlyphs());
  applyLayout(getLayout());
}

/** Called in main.tsx and by the phone app, which keeps the rest of its look. */
export function applyStoredTone(): void {
  applyToneStrength(getToneStrength());
  applyTone(getTone());
}
