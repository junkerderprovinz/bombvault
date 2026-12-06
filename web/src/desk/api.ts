// The tray window talks to the node service on the same computer. The window
// loads from the tray's own asset server, which hands every /api request to
// the service over its local socket, so these are plain fetches with the
// paths the service answers. Restores use the node's folder set routes from
// lib/api, which the service answers the same way.
import type { NodeWaiting } from "../lib/api";
import { withinBase } from "../lib/base";

/** A folder this computer's home backs up, as the service reports it. */
export interface DeskFolder {
  /** The folder set's id, for the routes of lib/api. */
  id: string;
  name: string;
  /** The path as this computer writes it, such as C:\Users\anna\Documents. */
  path: string;
  /** Unix seconds of its last successful backup, 0 for never. */
  lastBackup: number;
}

/** What the tray shows: whether the computer is paired, with which home, and
 *  how its backups stand. */
export interface DeskState {
  /** The home this computer backs up for, absent until it is paired. */
  home?: { name: string; online: boolean };
  computer: { name: string; os: string };
  /** The newest backup that ended, absent before the first. */
  lastBackup?: { at: number; ok: boolean };
  /** Unix seconds of the next backup home plans, 0 while it plans none. */
  nextAt: number;
  /** A backup that runs now, with how far it got, 0 to 1. */
  running?: { startedAt: number; done: number };
  /** What holds back a backup that is due, absent while nothing does. */
  waiting?: NodeWaiting;
  /** While paused: Unix seconds of when the pause ends, 0 until resumed. */
  pausedUntil?: number;
  folders: DeskFolder[];
}

/** Why the service refused a pairing code: the code is not whole, a newer
 *  one replaced it, or the home it names did not answer. */
export type PairRefusal = "pair-code-invalid" | "pair-code-used" | "pair-home-unreachable";

/** How long a pause lasts: an hour, until tomorrow morning, until the person
 *  resumes, or "off" to resume now. */
export type PauseFor = "hour" | "tomorrow" | "open" | "off";

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(withinBase(path), { ...init, headers: { "Content-Type": "application/json" } });
  const body = (await res.json().catch(() => null)) as T | null;
  if (body === null) throw new Error(`${res.status} ${res.statusText}`);
  return body;
}

/** GET /api/desk/state */
export function deskState(): Promise<DeskState> {
  return call("/api/desk/state");
}

/** POST /api/desk/pair checks the code against the home it names, keeps the
 *  key it carries and connects. */
export function pairDesk(code: string): Promise<{ ok: boolean; code?: PairRefusal; state?: DeskState }> {
  return call("/api/desk/pair", { method: "POST", body: JSON.stringify({ code }) });
}

/** PUT /api/desk/pause pauses or resumes this computer's backups. */
export function pauseDesk(pause: PauseFor): Promise<{ ok: boolean; state?: DeskState }> {
  return call("/api/desk/pause", { method: "PUT", body: JSON.stringify({ pause }) });
}

/** A pairing code as home hands it out. */
export const PAIRING_PREFIX = "bvnode1.";

/** pairingCode finds the code in what was pasted, which may carry spaces or
 *  line breaks from the place it was copied out of. */
export function pairingCode(text: string): string | null {
  const code = text.replace(/\s+/g, "");
  return code.startsWith(PAIRING_PREFIX) && code.length > PAIRING_PREFIX.length + 16 ? code : null;
}
