// What the emergency window says about the key of another install: the state
// of each place the key was tried on, why a step was refused, and what of the
// places goes into this server's settings.

import type {
  DepositRefusal,
  EmergencyPlace,
  EmergencyRefusal,
  EmergencySession,
  EmergencyState,
  ReleaseState,
  SealedLoss,
  Settings,
} from "./api";
import type { TranslationKey } from "./i18n";
import { DOMAIN_LABEL } from "./storageLocations";

type T = (key: TranslationKey, n?: number) => string;

/** A refusal of the emergency, of the request for a deposit in the group, or
 *  of the settings restore that follows. "release-decided" and
 *  "deposit-codes-needed" are left out: only the instance that keeps a deposit
 *  and the one that makes it are told so. The two refusals for the session are
 *  said by useOwnLogin's sentences. */
export type EmergencyCode = EmergencyRefusal | Exclude<DepositRefusal, "release-decided" | "deposit-codes-needed"> | "settings-other-key";

const REFUSAL: Record<EmergencyCode, TranslationKey> = {
  "kit-sealed": "emergency.code.kit-sealed",
  "kit-identity": "emergency.code.kit-identity",
  "kit-not-for-identity": "emergency.code.kit-not-for-identity",
  "not-a-kit": "emergency.code.not-a-kit",
  "kit-key-broken": "emergency.code.kit-key-broken",
  "kit-no-key": "emergency.code.kit-no-key",
  "emergency-key": "emergency.code.emergency-key",
  "password-no-key": "emergency.code.password-no-key",
  "emergency-ended": "emergency.code.emergency-ended",
  "adopt-own-backups": "emergency.code.adopt-own-backups",
  "adopt-same-key": "emergency.code.adopt-same-key",
  "adopt-nothing-readable": "emergency.code.adopt-nothing-readable",
  "adopt-in-use": "emergency.code.adopt-in-use",
  "backup-key-locked": "emergency.code.backup-key-locked",
  "settings-other-key": "emergency.code.settings-other-key",
  "deposit-none": "emergency.code.deposit-none",
  "release-declined": "emergency.code.release-declined",
  "release-limit": "emergency.code.release-limit",
  "deposit-version": "emergency.code.deposit-version",
  "deposit-code-shape": "emergency.code.deposit-code-shape",
  "deposit-code": "emergency.code.deposit-code",
  "member-gone": "emergency.code.member-gone",
  "member-silent": "emergency.code.member-silent",
  "keeper-too-old": "emergency.code.keeper-too-old",
  "adopt-busy": "emergency.code.adopt-busy",
  "sign-ins-exist": "emergency.code.sign-ins-exist",
  "kit-ambiguous": "emergency.code.kit-ambiguous",
  "keeper-full": "deposit.code.keeper-full",
  "deposit-owner": "deposit.code.deposit-owner",
  "deposit-unreadable": "deposit.code.deposit-unreadable",
  "deposit-busy": "deposit.code.deposit-busy",
  "own-login-needed": "secrets.ownLoginNeeded",
};

/** refusalKey is the sentence of a refusal code this client knows. */
export function refusalKey(code: string): TranslationKey | undefined {
  return REFUSAL[code as EmergencyCode];
}

/** refusalText is the sentence of a refusal code. A code this client does not
 *  know shows what the server said. */
export function refusalText(t: T, code: string | undefined, said: string | undefined): string {
  const key = code ? REFUSAL[code as EmergencyCode] : undefined;
  return key ? t(key) : (said ?? t("settings.error"));
}

/** The states of a request for a deposit in which the person has to ask
 *  again, each with the sentence that says so. */
export const RELEASE_OVER: Partial<Record<ReleaseState | "unasked", TranslationKey>> = {
  expired: "emergency.release.expired",
  released: "emergency.release.released",
  unasked: "emergency.release.unasked",
};

const CODE_LENGTH = 20;
const CODE_GROUP = 5;

/** The characters of a typed recovery code that count: letters and digits,
 *  in upper case. The server sets the look-alikes right. */
function codeCharacters(typed: string): string {
  return typed.toUpperCase().replace(/[^0-9A-Z]/g, "");
}

/** recoveryCodeShown is a typed recovery code in its four groups of five,
 *  whatever spaces, dashes or case it was typed or pasted with. */
export function recoveryCodeShown(typed: string): string {
  const groups = codeCharacters(typed).slice(0, CODE_LENGTH).match(new RegExp(`.{1,${CODE_GROUP}}`, "g")) ?? [];
  return groups.join("-");
}

export function recoveryCodeComplete(typed: string): boolean {
  return codeCharacters(typed).length === CODE_LENGTH;
}

/** placeAdvice says why a place did not open and what to do about it, undefined
 *  for one that is readable. */
export function placeAdvice(t: T, place: EmergencyPlace, source: EmergencySession["source"]): string | undefined {
  switch (place.state) {
    case "readable":
      return undefined;
    case "missing":
      if (place.folder) return t("emergency.place.missingDo").replace("{folder}", () => place.folder ?? "");
      return t(remotePlace(place) ? "emergency.place.missingRemote" : "emergency.place.missingOutside");
    case "wrong-key":
      return t(source === "typed" ? "emergency.place.wrong-passwordDo" : "emergency.place.wrong-keyDo");
    case "unreachable":
      return t("emergency.place.unreachableDo");
    case "sign-in":
      return t("emergency.place.sign-inDo");
  }
}

/** placeName is what a place is called: its section and whether it is the
 *  local or the off-site one, or the name the old install gave it. A typed
 *  place has neither and goes by its address. */
export function placeName(t: T, place: EmergencyPlace): string {
  const label = place.domain ? (DOMAIN_LABEL as Record<string, TranslationKey | undefined>)[place.domain] : undefined;
  const section = label ? t(label) : "";
  if (place.kind === "shared") return t("emergency.placeShared").replace("{name}", () => place.name ?? "");
  if (place.kind === "named" || place.kind === "destination") return [place.name, section].filter(Boolean).join(" · ");
  if (!section) return place.location;
  return `${section} · ${t(place.kind === "offsite" ? "source.offsite" : "source.local")}`;
}

const PATH_KEY = {
  containers: ["containersPath", "containersOffsite"],
  vms: ["vmsPath", "vmsOffsite"],
  flash: ["flashPath", "flashOffsite"],
  files: ["filesPath", "filesOffsite"],
  zfs: ["zfsPath", "zfsOffsite"],
  config: ["configPath", "configOffsite"],
} as const;

export type PlaceSettings = Partial<Pick<Settings, (typeof PATH_KEY)[keyof typeof PATH_KEY][number]>>;

function remotePlace(place: EmergencyPlace): boolean {
  return !place.folder && /^[a-z0-9+.-]+:/i.test(place.location) && !place.location.startsWith("/");
}

/** The kind of sign-in an address asks for, null for one that needs none or
 *  brings its own. */
export function signInKind(address: string): "s3" | "b2" | "rest" | null {
  if (address.includes("@")) return null;
  const scheme = /^\s*(s3|b2|rest):/i.exec(address)?.[1].toLowerCase();
  return (scheme as "s3" | "b2" | "rest" | undefined) ?? null;
}

const readableLast = (a: EmergencyPlace, b: EmergencyPlace) => Number(a.state === "readable") - Number(b.state === "readable");

/**
 * settingsOfPlaces turns the places of an emergency into the settings that
 * point this server at them. Of two places for one field the readable one
 * counts. A section's own folder can lie at a remote address, which the path
 * field holds as well. A named repository and a destination are no setting of
 * a section. The self-backup's place is selfBackupPlace's to say.
 */
export function settingsOfPlaces(places: EmergencyPlace[]): PlaceSettings {
  const patch: PlaceSettings = {};
  for (const place of [...places].sort(readableLast)) {
    const keys = place.domain ? PATH_KEY[place.domain as keyof typeof PATH_KEY] : undefined;
    if (!keys) continue;
    if (place.kind === "local" && place.folder) patch[keys[0]] = place.folder;
    else if (place.domain === "config") continue;
    else if (place.kind === "local" && remotePlace(place)) patch[keys[0]] = place.location;
    else if (place.kind === "offsite") patch[keys[1]] = place.folder ?? place.location;
  }
  return patch;
}

/** Where the settings of the old server can be read from. */
export interface SelfBackupPlace {
  source: "local" | "offsite";
  /** The folder or the address it lies at. */
  at: string;
}

/**
 * selfBackupPlace is the self-backup the key opened, a local folder first, or
 * undefined without one. A self-backup whose own folder lies in a storage
 * location is read the way an off-site copy is.
 */
export function selfBackupPlace(places: EmergencyPlace[]): SelfBackupPlace | undefined {
  const opened = places.filter((place) => place.domain === "config" && place.state === "readable");
  const local = opened.find((place) => place.folder);
  if (local?.folder) return { source: "local", at: local.folder };
  return opened[0] && { source: "offsite", at: opened[0].location };
}

/** The key of the emergency in progress is the one this server backs up
 *  under: it was taken over, or APP_KEY was set to it by hand. */
export function sessionKeyInUse(state: EmergencyState | null): boolean {
  return state?.session?.refusal === "adopt-same-key";
}

/** The emergency in progress took its key over. */
export function takenOver(state: EmergencyState | null): boolean {
  return sessionKeyInUse(state) && state?.backupKey === "adopted";
}

const REPLACED_LABEL: Record<keyof EmergencySession["replaces"], TranslationKey> = {
  cloudSignIn: "emergency.replaces.cloud",
  rcloneConfig: "emergency.replaces.rclone",
};

/** replacedText names this server's own sign-ins that the kit's would
 *  replace, in a list. */
export function replacedText(t: T, lang: string, replaces: EmergencySession["replaces"]): string {
  const kinds = (Object.keys(REPLACED_LABEL) as (keyof EmergencySession["replaces"])[]).filter((kind) => replaces[kind]);
  return new Intl.ListFormat(lang, { type: "conjunction" }).format(kinds.map((kind) => t(REPLACED_LABEL[kind])));
}

const LOSS_LABEL: Record<keyof SealedLoss["kinds"], TranslationKey> = {
  cloud: "emergency.lost.cloud",
  rclone: "emergency.lost.rclone",
  registry: "emergency.lost.registry",
  notifications: "emergency.lost.notifications",
  "home-assistant": "emergency.lost.home-assistant",
  group: "emergency.lost.group",
  peers: "emergency.lost.peers",
  other: "emergency.lost.other",
};

/** lossText names what a settings restore could not bring over, or undefined
 *  when it brought everything. */
export function lossText(t: T, lang: string, lost: SealedLoss | undefined): string | undefined {
  if (!lost || lost.count === 0) return undefined;
  const kinds = (Object.keys(LOSS_LABEL) as (keyof SealedLoss["kinds"])[]).filter((kind) => (lost.kinds[kind] ?? 0) > 0);
  const sentence = t("emergency.lost", lost.count);
  if (kinds.length === 0) return sentence;
  const list = new Intl.ListFormat(lang, { type: "conjunction" }).format(kinds.map((kind) => t(LOSS_LABEL[kind])));
  return `${sentence} ${t("emergency.lostKinds").replace("{list}", () => list)}`;
}

/** problemPlaces are the places that did not open and leave a gap: no readable
 *  place holds the same section. */
export function problemPlaces(places: EmergencyPlace[]): EmergencyPlace[] {
  const covered = new Set(places.filter((place) => place.state === "readable").map((place) => place.domain));
  return places.filter((place) => place.state !== "readable" && (!place.domain || !covered.has(place.domain)));
}

/** What the window does next by itself on the way to the old server's backups. */
export type Move = "save-sign-ins" | "adopt" | "bring-back" | "done";

/** Where the window stops, because only the person can say how to go on. */
export const STOPS = [
  // Backups of its own that the old server's key could not open.
  "own-backups",
  // The kit says something the person has to know or decide on.
  "kit",
  // The key opened nothing.
  "nothing",
  // Settings of its own that the old server's would replace.
  "set-up",
  // Sign-ins of its own that the kit's would replace.
  "replace-sign-ins",
  "sign-in",
  // Some places did not open.
  "places",
] as const;

export type Stop = (typeof STOPS)[number];

/** What the person has already said yes to. */
export type Agreed = ReadonlySet<Stop>;

export function isStop(next: Stop | Move): next is Stop {
  return (STOPS as readonly string[]).includes(next);
}

/**
 * nextStep decides how an emergency goes on. Nothing of this server is
 * replaced before the person agreed to it. `reopening` is an install whose
 * key was locked: it only gets its key back and keeps its settings.
 */
export function nextStep(
  state: EmergencyState,
  { agreed, signInsSaved, reopening }: { agreed: Agreed; signInsSaved: boolean; reopening: boolean }
): Stop | Move {
  const session = state.session;
  if (!session) return "done";
  const inUse = sessionKeyInUse(state);
  if (session.refusal === "adopt-own-backups") return "own-backups";
  const told = session.places.some((place) => place.kind === "shared" && place.held) || (session.kit.newerWith && !inUse);
  if (told && !agreed.has("kit")) return "kit";

  const readable = session.places.some((place) => place.state === "readable");
  if (reopening && readable) return inUse ? "done" : "adopt";
  const missing = session.places.filter((place) => place.state === "sign-in");
  const typed = session.source === "typed";
  // A typed sign-in that was refused is corrected where it was typed.
  const byHand = missing.length > 0 && !(typed && !readable && missing.every((place) => signInKind(place.location)));
  if (!readable && !byHand) return "nothing";
  if (session.setUp && !reopening && !agreed.has("set-up")) return "set-up";

  const kitCarries = session.cloudSignIn || session.rcloneConfig;
  if (kitCarries && !signInsSaved && !agreed.has("replace-sign-ins") && session.places.some(remotePlace)) {
    return session.replaces.cloudSignIn || session.replaces.rcloneConfig ? "replace-sign-ins" : "save-sign-ins";
  }
  const problems = problemPlaces(session.places);
  if (problems.length > 0 && (!readable || !agreed.has("places"))) return problems.some((place) => place.state === "sign-in") ? "sign-in" : "places";
  if (!inUse) return "adopt";
  return reopening ? "done" : "bring-back";
}
