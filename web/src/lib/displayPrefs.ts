// The look of the interface lives on the server, so clearing a browser does not
// lose it. localStorage stays the cache every axis reads, because those reads
// happen synchronously before first paint and keep the app from flashing the
// default theme. A cleared browser renders defaults for a moment and then picks
// up the stored look.

import { withinBase } from "./base";
import { isHanded, keepChoice } from "./handedLook";

/** Every localStorage key that describes how the interface looks. The filters
 *  and the order of a list (bv-backups-view) belong to one page, and syncing
 *  them would move someone else's filter under your cursor. The
 *  password-visibility toggle is per session. */
const KEYS = [
  "bv-theme",
  "bv-accent",
  "bv-rainbow",
  "bv-disco",
  "bv-motion",
  "bv-shape",
  "bv-light",
  "bv-glyphs",
  "bv-layout",
  "bv-tone",
  "bv-tone-strength",
  "bv-labels-buttons",
  "bv-labels-sidebar",
  "bv-labels-tabs",
  "bv-lang",
  "bv-speed-unit",
  // The order of the Settings tiles, which a reader arranges once for good.
  "bombvault.settingsOrder",
  // Which Settings pages also sit in the sidebar.
  "bombvault.navPins",
  // Whether keeping fewer backups asks first. Someone who answered "don't ask
  // again" should not be asked again on the next browser.
  "bombvault.askKeepLess",
  // The picture or the switches on the Storage locations page.
  "bombvault.flowView",
] as const;

/** Fired on `window` once this browser has adopted the server's look.
 *  main.tsx re-applies the document-element axes and I18nProvider re-reads
 *  the language. An event rather than a reload: a reload needs a loop guard,
 *  and a session-scoped guard also blocks the reload a restored tab needs. */
export const ADOPTED_EVENT = "bv-display-prefs-adopted";

export type DisplayPrefs = Record<string, string>;

/** What the server keeps under the keys the device in hand decides here. */
const kept: DisplayPrefs = {};

/** collect reads the current look out of localStorage. Absent keys are omitted
 *  rather than sent as empty, so "this browser has never set a theme" stays
 *  distinguishable from "the theme is the empty string". */
export function collect(): DisplayPrefs {
  const out: DisplayPrefs = {};
  for (const k of KEYS) {
    try {
      const v = isHanded(k) ? kept[k] : localStorage.getItem(k);
      if (typeof v === "string") out[k] = v;
    } catch {
      // Storage disabled (private window, blocked site data). Nothing to
      // collect, and nothing to report: the page still works on defaults.
    }
  }
  return out;
}

/** write puts the server's values into localStorage and reports whether that
 *  actually changed anything. Only known keys are written: the column is
 *  written by this client, but a hand-edited or older value must not be able to
 *  put arbitrary keys into a visitor's browser storage. */
function write(prefs: DisplayPrefs): boolean {
  let changed = false;
  for (const k of KEYS) {
    const v = prefs[k];
    if (typeof v !== "string") continue;
    if (isHanded(k)) {
      kept[k] = v;
      continue;
    }
    try {
      if (localStorage.getItem(k) !== v) {
        localStorage.setItem(k, v);
        changed = true;
      }
    } catch {
      // See collect().
    }
  }
  return changed;
}

/** save pushes the current look to the server without waiting: a theme toggle
 *  must not block on the network or fail visibly, and the browser has already
 *  applied it. `picked` names the key somebody just chose a value for, where
 *  the device in hand may decide it. */
export function save(picked?: "bv-theme" | "bv-lang"): void {
  if (picked) keepChoice(picked);
  const prefs = collect();
  // A tab whose storage was cleared underneath it has nothing worth sending.
  if (Object.keys(prefs).length === 0) return;
  const body = JSON.stringify(prefs);
  void fetch(withinBase("/api/display-prefs"), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body,
  }).catch(() => {
    // Offline or mid-restart. The next change tries again, and the browser
    // cache means nothing is lost in the meantime.
  });
}

/** sync reconciles this browser with the server once, at boot. A differing look
 *  is adopted and announced with ADOPTED_EVENT. An empty server is seeded from
 *  this browser, so the first load after an upgrade keeps the look the user
 *  already had. */
export async function sync(): Promise<void> {
  let res: Response;
  try {
    res = await fetch(withinBase("/api/display-prefs"));
  } catch {
    return; // Offline: the cache stays the look.
  }
  if (!res.ok) return;
  let body: { ok?: boolean; prefs?: DisplayPrefs; stored?: boolean };
  try {
    body = (await res.json()) as typeof body;
  } catch {
    return;
  }
  if (body.ok === false) return;

  if (!body.stored || !body.prefs || Object.keys(body.prefs).length === 0) {
    save(); // Nothing up there yet: this browser becomes the starting point.
    return;
  }

  if (!write(body.prefs)) return; // Already in agreement.

  // The axes read localStorage only at boot, so a booted page has to be told.
  window.dispatchEvent(new Event(ADOPTED_EVENT));
}
