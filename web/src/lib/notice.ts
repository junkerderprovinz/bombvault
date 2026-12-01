// Which notices were dismissed in this browser, under the keys GlimStone's
// notices use with BombVault's prefix. They are not synced with the display
// preferences: a new browser is a fresh look at the same server, and a warning
// is worth reading there once more.

import { useSyncExternalStore } from "react";

const PREFIX = "bv-notice-";

// Where the browser refuses storage, a dismissal holds while the page is open.
const dismissedHere = new Set<string>();
const listeners = new Set<() => void>();

function changed(): void {
  for (const listener of listeners) listener();
}

function storedIds(): string[] {
  try {
    const keys = Array.from({ length: localStorage.length }, (_, i) => localStorage.key(i) ?? "");
    return keys.filter((key) => key.startsWith(PREFIX)).map((key) => key.slice(PREFIX.length));
  } catch {
    return [];
  }
}

export function noticeDismissed(id: string): boolean {
  if (dismissedHere.has(id)) return true;
  try {
    return localStorage.getItem(PREFIX + id) === "1";
  } catch {
    return false;
  }
}

export function dismissNotice(id: string): void {
  dismissedHere.add(id);
  try {
    localStorage.setItem(PREFIX + id, "1");
  } catch {
    // The notice comes back with the next visit.
  }
  changed();
}

/** restoreNotices brings back every dismissed notice, the ones on screen too. */
export function restoreNotices(): void {
  dismissedHere.clear();
  try {
    for (const id of storedIds()) localStorage.removeItem(PREFIX + id);
  } catch {
    // A browser that refuses storage kept nothing to remove.
  }
  changed();
}

export function dismissedNoticeCount(): number {
  return new Set([...dismissedHere, ...storedIds()]).size;
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useNoticeDismissed(id: string): boolean {
  return useSyncExternalStore(subscribe, () => noticeDismissed(id));
}

export function useDismissedNoticeCount(): number {
  return useSyncExternalStore(subscribe, dismissedNoticeCount);
}
