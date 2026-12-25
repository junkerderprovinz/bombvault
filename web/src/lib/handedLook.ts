import { appDevice } from "./appDevice";

// A page inside another instance's remote window or the Android app opens in
// the theme and language of the device it is looked at on. A remote window is a
// frame without storage, so whoever opens it names the frame after the look,
// and that name outlives a reload. The app says it in window.bombvaultDevice.

export interface WindowLook {
  theme: "dark" | "light";
  lang: string;
  oled: boolean;
}

/** lookName is the name of a remote window's frame that opens in `look`. */
export function lookName({ theme, lang, oled }: WindowLook): string {
  return new URLSearchParams({ theme, lang, ...(oled ? { oled: "1" } : {}) }).toString();
}

const handed = new Set<string>();

/** takeHandedLook puts the look of the device in hand where the page reads its own. */
export function takeHandedLook(remoteWindow: boolean): void {
  const named = new URLSearchParams(remoteWindow ? window.name : "");
  const device = appDevice();
  if (named.has("oled")) localStorage.setItem("bv-oled", "1");
  for (const [key, value] of [
    ["bv-theme", device?.theme ?? named.get("theme")],
    ["bv-lang", device?.lang ?? named.get("lang")],
  ] as const) {
    if (!value) continue;
    localStorage.setItem(key, value);
    handed.add(key);
  }
}

/** isHanded tells a choice of the device in hand from one kept for this server. */
export function isHanded(key: string): boolean {
  return handed.has(key);
}

/** keepChoice makes a handed key this server's own again, once someone picks a value here. */
export function keepChoice(key: string): void {
  handed.delete(key);
}
