// The way into the quick search for controls that are not the keyboard. It is
// kept apart from the window so that the rail and the phone's More sheet do
// not pull the whole search into everything that imports a glyph from them.

/** Fired on window to open the quick search. */
export const QUICK_SEARCH_EVENT = "bv:quick-search";

export function openQuickSearch(): void {
  window.dispatchEvent(new Event(QUICK_SEARCH_EVENT));
}

/** shortcutLabel is the shortcut as the hint in the rail writes it. */
export function shortcutLabel(): string {
  const mac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
  return mac ? "\u2318K" : "Ctrl+K";
}
