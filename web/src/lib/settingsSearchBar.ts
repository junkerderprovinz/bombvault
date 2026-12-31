// The settings search bar stands on the settings page and its magnifier in the
// sidebar. The bar keeps the state, and the magnifier reads and turns it here.
import { useSyncExternalStore } from "react";

let shown = false;
let turn: () => void = () => undefined;
const readers = new Set<() => void>();

function subscribe(reader: () => void): () => void {
  readers.add(reader);
  return () => readers.delete(reader);
}

export function setSettingsSearchShown(next: boolean): void {
  if (next === shown) return;
  shown = next;
  readers.forEach((reader) => reader());
}

export function useSettingsSearchShown(): boolean {
  return useSyncExternalStore(subscribe, () => shown);
}

/** onSettingsSearchTurn has the bar on screen answer the magnifier. */
export function onSettingsSearchTurn(handler: () => void): () => void {
  turn = handler;
  return () => {
    turn = () => undefined;
  };
}

export function turnSettingsSearch(): void {
  turn();
}
