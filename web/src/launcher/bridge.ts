// The launcher is the start screen of the Android app. It runs from the app's
// own assets, before any server is open, and talks to the app through the
// `bombvaultApp` object the app injects. Every message is JSON. The app
// answers a fetch with the response and everything else with the whole state.

export interface Server {
  id: string;
  name: string;
  /** Empty for a group member whose address is not known yet. */
  url: string;
  /** The server came from the paired group. */
  member?: boolean;
  /** Unix seconds of when the group last had it in reach, 0 when unknown. */
  seen?: number;
  /** The member did not come along when the group moved into a fortress. */
  behind?: boolean;
}

export type ProblemKind = "untrusted" | "changed" | "unreachable" | "keyChanged";

/** Why the last attempt to open a server came back to the launcher. */
export interface Problem {
  id: string;
  kind: ProblemKind;
  /** SHA-256 of the certificate the server presented, for the two certificate kinds, or
   *  of the key a server of the group answered with over the relay, for keyChanged. */
  fingerprint?: string;
  /** What the WebView reported, for an unreachable server. */
  detail?: string;
  /** The relay was tried as well, for a server of the group. */
  relay?: boolean;
}

/** What kind of network failure kept a server from opening. */
export type NetworkReason = "timeout" | "refused" | "noRoute" | "name" | "offline" | "certificate" | "dropped";

const NETWORK_REASONS: [RegExp, NetworkReason][] = [
  [/ERR_(CONNECTION_)?TIMED_OUT|ERR_TIMEOUT/, "timeout"],
  [/ERR_CONNECTION_REFUSED/, "refused"],
  [/ERR_ADDRESS_(UNREACHABLE|INVALID)|ERR_NETWORK_ACCESS_DENIED/, "noRoute"],
  [/ERR_NAME_NOT_RESOLVED|ERR_NAME_RESOLUTION_FAILED/, "name"],
  [/ERR_INTERNET_DISCONNECTED/, "offline"],
  [/ERR_CERT_|ERR_SSL_|ERR_BAD_SSL/, "certificate"],
  [/ERR_CONNECTION_(RESET|CLOSED|ABORTED|FAILED)|ERR_EMPTY_RESPONSE|ERR_NETWORK_CHANGED/, "dropped"],
];

/** networkReason reads the error the WebView named, such as
 *  "net::ERR_CONNECTION_TIMED_OUT"; undefined for one it does not know. */
export function networkReason(detail: string): NetworkReason | undefined {
  return NETWORK_REASONS.find(([pattern]) => pattern.test(detail))?.[1];
}

/** An instance of the group as its announce names it. */
export interface GroupMember {
  id: string;
  name: string;
  version: string;
}

/** Why a pairing code was refused, in the terms of BombVault's own pairing card. */
export type PairError =
  | { reason: "count"; count: number }
  | { reason: "word"; word: string; position: number }
  | { reason: "checksum" };

/** What the settings page says about the app and the phone it runs on. */
export interface AppInfo {
  version: string;
  versionCode: number;
  /** Android's API level, such as 36. */
  android: string;
  /** The name the person gave the phone, which the group sees while none is chosen here. */
  model: string;
  /** The name chosen in the settings, empty while the phone's own is used. */
  deviceName: string;
  /** The package of the store that installed the app, "" for an APK
   *  installed by hand. Older apps send none. */
  installer?: string;
}

/** Where a restore of a settings file stands, as the app reports it. */
export type RestoreStep =
  | { stage: "password"; wrong?: boolean }
  | { stage: "words"; error?: PairError }
  | { stage: "refused"; why: "kind" | "version" | "broken" }
  | { stage: "done"; launcher: Record<string, string> };

/** The BombVault that runs on the phone itself. An app without the engine sends none. */
export interface PhoneEngine {
  /** The build carries the engine; false on a phone it was not made for. */
  supported: boolean;
  /** The person turned it on. */
  wanted: boolean;
  state: "off" | "starting" | "running" | "failed";
  /** Android lets the engine read all of the phone's files. */
  files: boolean;
  /** Android leaves the app out of battery optimisation. */
  battery: boolean;
  root: {
    /** The switch is shown on every phone, since a root manager can hide su until it allowed the app. */
    offered: boolean;
    on: boolean;
    /** The root manager refused or no su answered when last asked. */
    denied: boolean;
  };
  /** How far Shizuku is from being usable, absent in an app older than the support. */
  shizuku?: "missing" | "stopped" | "needspermission" | "ready";
  /** The last lines the engine wrote, while it failed. */
  detail?: string;
}

export interface LauncherState {
  servers: Server[];
  /** The names of the servers saved by address alone, which the app let go
   *  and names once until a pairing brings them back. */
  addressGone?: string[];
  /** Whether the app is in a BombVault group, and connected to its relay. */
  group: {
    paired: boolean;
    connected: boolean;
    /** An instance said that this phone waits for its approval there. */
    waiting?: boolean;
    /** The instances found with words not yet taken over, while the person
     *  looks before adding them, and whether the relay they are looked for on
     *  answers. */
    joining?: { members: GroupMember[]; connected: boolean };
  };
  /** Whether the app may use the camera, for the scanner. */
  camera: boolean;
  /** The app lock: whether it is on, and whether the phone has a screen lock to use for it. Older apps send none. */
  lock?: { on: boolean; available: boolean };
  app: AppInfo;
  phone?: PhoneEngine;
  /** The settings export and restore. An app older than the file sends none. */
  backup?: { restore?: RestoreStep };
  problem?: Problem;
  pairError?: PairError;
}

/** A server's answer to a question the app asked it, such as the activity
 *  question: its runs, the progress events in flight and the next scheduled
 *  runs. Status 0 means it was not reached and
 *  -1 that its certificate is not the one trusted for it; the body then says why. */
export interface Fetched {
  status: number;
  body: string;
}

export type Request =
  | { op: "state" }
  | { op: "open"; id: string }
  | { op: "phone"; on: boolean }
  | { op: "phoneRoot"; on: boolean }
  | { op: "phoneShizuku" }
  | { op: "phoneFiles" }
  | { op: "phoneBattery" }
  | { op: "trust"; id: string; fingerprint: string }
  | { op: "trustKey"; id: string; fingerprint: string }
  | { op: "dismiss" }
  | { op: "dismissAddressGone" }
  | { op: "activity"; ticket: number; id: string }
  | { op: "look"; ticket: number; id: string }
  | { op: "deviceName"; name: string }
  | { op: "removeAll" }
  | { op: "join"; code: string }
  | { op: "adopt" }
  | { op: "cancelJoin" }
  | { op: "leave" }
  | { op: "camera" }
  | { op: "lock"; on: boolean }
  | { op: "exportSettings"; password: string; launcher: Record<string, string> }
  | { op: "restoreSettings" }
  | { op: "restorePassword"; password: string }
  | { op: "restoreWords"; words: string }
  | { op: "restoreCancel" }
  | { op: "paste"; ticket: number };

type Reply =
  | ({ op: "state" } & LauncherState)
  | ({ op: "activity" | "look"; ticket: number } & Fetched)
  | { op: "pasted"; ticket: number; text: string };

export interface Bridge {
  send(req: Request): void;
  /** Calls `onState` with every state the app reports and returns the unsubscribe. */
  listen(onState: (s: LauncherState) => void): () => void;
  /** Asks what runs on the server, over the group or with the app's session for it. */
  activity(id: string): Promise<Fetched>;
  /** Asks how the server looks: the display preferences it keeps for its interface. */
  look(id: string): Promise<Fetched>;
  /** The phone's clipboard as text; a WebView cannot read it itself. */
  paste(): Promise<string>;
}

/** The transport underneath a Bridge: the injected object, or a stand-in. */
export interface Port {
  postMessage(data: string): void;
  addEventListener(type: "message", fn: (e: { data: string }) => void): void;
  removeEventListener(type: "message", fn: (e: { data: string }) => void): void;
}

export function bridgeOver(port: Port): Bridge {
  let ticket = 0;
  const waiting = new Map<number, (f: Fetched) => void>();
  const pasting = new Map<number, (text: string) => void>();
  port.addEventListener("message", (e) => {
    const reply = JSON.parse(e.data) as Reply;
    if (reply.op === "activity" || reply.op === "look") {
      waiting.get(reply.ticket)?.({ status: reply.status, body: reply.body });
      waiting.delete(reply.ticket);
    } else if (reply.op === "pasted") {
      pasting.get(reply.ticket)?.(reply.text);
      pasting.delete(reply.ticket);
    }
  });
  const send = (req: Request) => port.postMessage(JSON.stringify(req));
  const ask = (op: "activity" | "look", id: string) => {
    ticket += 1;
    const t = ticket;
    return new Promise<Fetched>((resolve) => {
      waiting.set(t, resolve);
      send({ op, ticket: t, id });
    });
  };
  return {
    send,
    listen(onState) {
      const fn = (e: { data: string }) => {
        const reply = JSON.parse(e.data) as Reply;
        if (reply.op === "state") onState(reply);
      };
      port.addEventListener("message", fn);
      return () => port.removeEventListener("message", fn);
    },
    activity: (id) => ask("activity", id),
    look: (id) => ask("look", id),
    paste() {
      ticket += 1;
      const t = ticket;
      return new Promise((resolve) => {
        pasting.set(t, resolve);
        send({ op: "paste", ticket: t });
      });
    },
  };
}

export function appBridge(): Bridge | null {
  const port = (window as unknown as { bombvaultApp?: Port }).bombvaultApp;
  return port ? bridgeOver(port) : null;
}

/** The address as the list shows it, the way it would be typed. */
export function displayAddress(url: string): string {
  return url.replace(/^https:\/\//, "").replace(/\/$/, "");
}

export function origin(url: string): string {
  try {
    return new URL(url).origin;
  } catch {
    return url;
  }
}
