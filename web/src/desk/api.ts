// The tray window talks to the BombVault service on the same computer. The
// window loads from the tray's own asset server, which hands every /api
// request to the service over its local socket, so these are plain fetches
// with the paths the service answers. Restores use the folder set routes of
// lib/api, which the service answers the same way.
import type { NodeWaiting, PhraseRefusal } from "../lib/api";
import { withinBase } from "../lib/base";

/** A folder this computer backs up, as the service reports it. */
export interface DeskFolder {
  /** The folder set's id, for the routes of lib/api. */
  id: string;
  name: string;
  /** The path as this computer writes it, such as C:\Users\anna\Documents. */
  path: string;
  /** Unix seconds of its last successful backup, 0 for never. */
  lastBackup: number;
}

/** A place this computer can back up to by itself: a disk plugged into it,
 *  a share on the network, or a cloud target set up in the app. */
export interface DeskTarget {
  id: string;
  kind: "disk" | "share" | "cloud";
  name: string;
  /** Where it is, such as E:\ or \\nas\backup. */
  detail: string;
}

/** What the first start offers: the folders of this computer's profile and
 *  the places it found to back up to. */
export interface DeskSetup {
  folders: { name: string; path: string; picked: boolean }[];
  targets: DeskTarget[];
  /** The time a new computer backs up every day, such as 12:30. */
  time: string;
}

/** What the tray shows: how this computer runs, which server it belongs to,
 *  and how its backups stand. */
export interface DeskState {
  /** "alone" while it plans its own backups, "member" once it joined a
   *  server with the phrase. Absent until the first start is done. */
  mode?: "alone" | "member";
  /** The server this computer joined, and whether that server plans it. */
  home?: { name: string; online: boolean; plans: boolean };
  /** Where it backs up to while it plans its own backups. */
  target?: { name: string; online: boolean };
  computer: { name: string; os: string };
  /** The newest backup that ended, absent before the first. */
  lastBackup?: { at: number; ok: boolean };
  /** Unix seconds of the next backup, 0 while none is planned. */
  nextAt: number;
  /** A backup that runs now, with how far it got, 0 to 1. */
  running?: { startedAt: number; done: number };
  /** What holds back a backup that is due, absent while nothing does. */
  waiting?: NodeWaiting;
  /** While paused: Unix seconds of when the pause ends, 0 until resumed. */
  pausedUntil?: number;
  folders: DeskFolder[];
}

/** plansHere is a computer that plans its own backups: on its own, or as a
 *  member its server does not plan. */
export function plansHere(state: DeskState): boolean {
  return !state.home?.plans;
}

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

/** GET /api/desk/setup */
export function deskSetup(): Promise<DeskSetup> {
  return call("/api/desk/setup");
}

/** POST /api/desk/alone sets this computer up on its own: the folders, the
 *  place they go and the daily time. */
export function setUpAlone(setup: { folders: string[]; target: string; time: string }): Promise<{ ok: boolean; error?: string; state?: DeskState }> {
  return call("/api/desk/alone", { method: "POST", body: JSON.stringify(setup) });
}

/** POST /api/desk/join joins the server a phrase belongs to. A refusal names
 *  the word at fault like the server's own join does. */
export function joinServer(phrase: string): Promise<PhraseRefusal & { state?: DeskState }> {
  return call("/api/desk/join", { method: "POST", body: JSON.stringify({ phrase }) });
}

/** POST /api/desk/open opens the app's main window. */
export function openMain(): Promise<{ ok: boolean }> {
  return call("/api/desk/open", { method: "POST", body: "{}" });
}

/** PUT /api/desk/pause pauses or resumes this computer's backups. */
export function pauseDesk(pause: PauseFor): Promise<{ ok: boolean; state?: DeskState }> {
  return call("/api/desk/pause", { method: "PUT", body: JSON.stringify({ pause }) });
}
