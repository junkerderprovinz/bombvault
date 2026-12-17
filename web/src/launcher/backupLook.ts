import { FOLLOWED_KEYS } from "./look";

/** The launcher's own preferences a settings file carries: the look, the language and the motion. */
const LOOK_KEYS: readonly string[] = [
  ...FOLLOWED_KEYS,
  "bv-lang",
  "bv-oled",
  "bv-disco",
  "bv-motion",
  "bv-light",
  "bv-glyphs",
  "bv-layout",
  "bv-accent-device",
  "bv-labels-sidebar",
  "bv-labels-tabs",
  "bv-labels-bottombar",
  "bv-app-look-local",
];

/** Reads the look keys out of [storage]. */
export function collectLook(storage: Storage): Record<string, string> {
  const look: Record<string, string> = {};
  for (const key of LOOK_KEYS) {
    const value = storage.getItem(key);
    if (value !== null) look[key] = value;
  }
  return look;
}

/** Writes the look keys of [look] to [storage] and ignores any other key. */
export function putLook(storage: Storage, look: Record<string, string>): void {
  for (const key of LOOK_KEYS) {
    const value = look[key];
    if (typeof value === "string") storage.setItem(key, value);
  }
}
