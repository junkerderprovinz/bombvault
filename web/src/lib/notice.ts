// Which notices were dismissed in this browser, under the keys GlimStone's
// notices use with BombVault's prefix. They are not synced with the display
// preferences: a new browser is a fresh look at the same server, and a warning
// is worth reading there once more.

import { useSyncExternalStore } from "react";

// Where the browser refuses storage, a dismissal holds while the page is open.
const dismissedHere = new Set<string>();
const listeners = new Set<() => void>();

const storageKey = (id: string) => `bv-notice-${id}`;

export function noticeDismissed(id: string): boolean {
  if (dismissedHere.has(id)) return true;
  try {
    return localStorage.getItem(storageKey(id)) === "1";
  } catch {
    return false;
  }
}

export function dismissNotice(id: string): void {
  dismissedHere.add(id);
  try {
    localStorage.setItem(storageKey(id), "1");
  } catch {
    // The notice comes back with the next visit.
  }
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useNoticeDismissed(id: string): boolean {
  return useSyncExternalStore(subscribe, () => noticeDismissed(id));
}
