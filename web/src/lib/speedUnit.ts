import type { SpeedUnit } from "@glimstone/core";
import { useSyncExternalStore } from "react";
import { ADOPTED_EVENT, save as saveDisplayPrefs } from "./displayPrefs";

const KEY = "bv-speed-unit";
const CHANGED = "bv:speed-unit-changed";

/** The unit speeds read in, megabytes unless megabits were chosen. */
export function getSpeedUnit(): SpeedUnit {
  try {
    return localStorage.getItem(KEY) === "bits" ? "bits" : "bytes";
  } catch {
    return "bytes";
  }
}

export function setSpeedUnit(unit: SpeedUnit): void {
  try {
    localStorage.setItem(KEY, unit);
  } catch {
    // Without storage the choice cannot be kept.
  }
  window.dispatchEvent(new Event(CHANGED));
  saveDisplayPrefs();
}

const EVENTS = [CHANGED, ADOPTED_EVENT, "storage"];

function subscribe(reread: () => void): () => void {
  for (const e of EVENTS) window.addEventListener(e, reread);
  return () => {
    for (const e of EVENTS) window.removeEventListener(e, reread);
  };
}

export function useSpeedUnit(): SpeedUnit {
  return useSyncExternalStore(subscribe, getSpeedUnit);
}
