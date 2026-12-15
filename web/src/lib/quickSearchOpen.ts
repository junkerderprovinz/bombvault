// The way into the quick search for controls that are not the keyboard. It is
// kept apart from the window so that the phone's More sheet does not pull the
// whole search into everything that imports a glyph from it.

/** Fired on window to open the quick search. */
export const QUICK_SEARCH_EVENT = "bv:quick-search";

export function openQuickSearch(): void {
  window.dispatchEvent(new Event(QUICK_SEARCH_EVENT));
}
