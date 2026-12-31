// What the pages need to say about a database dump: the engine's own name, the
// sentence for a container's data coverage, the advice for a failed dump and
// the pairing between a dump and the volume snapshot taken with it.

import type { Container, DbDataCoverage, DbEngine } from "./api";
import type { TranslationKey } from "./i18n";

/** The engines as their makers write them, so no table translates a product name. */
export const ENGINE_NAMES = {
  postgres: "PostgreSQL",
  mysql: "MySQL",
  mariadb: "MariaDB",
  mongodb: "MongoDB",
  redis: "Redis",
  valkey: "Valkey",
} as const;

/** The extension of an engine's dumps, by the tool that reads them. */
export function dumpExt(engine: DbEngine): string {
  if (engine === "mongodb") return ".archive";
  return engine === "redis" || engine === "valkey" ? ".rdb" : ".sql";
}

/** MySQL and MariaDB read a dump only on the major version it came from. */
function needsSameMajor(engine: DbEngine): boolean {
  return engine === "mysql" || engine === "mariadb";
}

const DB_DUMP_PREFIX = "dbdump:";

/** Whether a snapshot tag identifies a database dump rather than a file backup. */
export function isDbDumpIdentity(tag: string): boolean {
  return tag.startsWith(DB_DUMP_PREFIX);
}

/** The container name in a dump identity tag, "" for any other tag. */
export function dbDumpNameOf(tag: string): string {
  return isDbDumpIdentity(tag) ? tag.slice(DB_DUMP_PREFIX.length) : "";
}

/**
 * Whether a dump was taken in the same backup as a snapshot. An off-site copy
 * carries a new id and keeps the source id in `original`, so the pairing shows
 * on a remote source too.
 */
export function pairsWith(
  dump: { pairedSnapshotId?: string },
  snap: { id: string; original?: string }
): boolean {
  if (!dump.pairedSnapshotId) return false;
  return dump.pairedSnapshotId === (snap.original || snap.id);
}

const CANCELLED = "cancelled by the user";

/**
 * A cancelled dump is recorded as a failed run whose reason is the
 * cancellation, so the reason decides how it is worded, not the status.
 */
export function dumpWasCancelled(reason: string | null | undefined): boolean {
  const text = reason?.trim() ?? "";
  return text === CANCELLED || text.startsWith(CANCELLED + ": ");
}

/** What the server adds to a dump's reason when the dump may still be running in the container. */
export const ORPHAN_NOTE = "orphan stop failed";

/** Whether a dump's reason says its process may still be running in the container. */
export function dumpLeftRunning(reason: string | null | undefined): boolean {
  const text = reason?.trim() ?? "";
  return text.endsWith(": " + ORPHAN_NOTE) || text.endsWith("; " + ORPHAN_NOTE);
}

/**
 * Whether an import's note reports errors from the import tool. Every
 * successful import carries a note, and most of them only say where the
 * previous data folder was kept.
 */
export function importHadErrors(note: string | null | undefined): boolean {
  return (note ?? "").startsWith("database imported with errors");
}

const KEPT_STAMP = /\.bombvault-before-import-(\d{8}-\d{6})(?=$|[;,\s])/;

/** The time stamp that names the data folder an import kept, read off its
 *  note, or null when the note names none. */
export function keptStampOf(note: string | null | undefined): string | null {
  return KEPT_STAMP.exec(note ?? "")?.[1] ?? null;
}

/** The refusal ids POST /dbdumps/{id}/import answers with, one sentence each. */
const IMPORT_REFUSED: Record<string, TranslationKey> = {
  busy: "dbdump.importRefused.busy",
  notRunning: "dbdump.importRefused.notRunning",
  engineMismatch: "dbdump.importRefused.engineMismatch",
  noDataMount: "dbdump.importRefused.noDataMount",
  version: "dbdump.importRefused.version",
  damaged: "dbdump.importRefused.damaged",
  notADump: "dbdump.importRefused.notADump",
  noAnswer: "dbdump.importRefused.noAnswer",
  replicaSet: "dbdump.importRefused.replicaSet",
};

/**
 * The sentence for a refused import, or null for a failure of another kind.
 * A version refusal says which versions of the engine read the dump.
 */
export function importRefusedKey(code: string | undefined, engine: DbEngine): TranslationKey | null {
  if (code === "version" && needsSameMajor(engine)) return "dbdump.importRefused.versionSameMajor";
  return IMPORT_REFUSED[code ?? ""] ?? null;
}

/**
 * The warning an image update carries for a database, or null for any other
 * container. Redis and Valkey carry none, because they read the files of any
 * older version.
 */
export function updateWarnKey(
  c: Pick<Container, "dbTier" | "dbEngine" | "dbDumpEngine" | "dbSuggestedEngine">
): TranslationKey | null {
  if (c.dbTier === "") return null;
  const engine = c.dbEngine || c.dbDumpEngine || c.dbSuggestedEngine;
  if (engine === "redis" || engine === "valkey") return null;
  return needsSameMajor(engine) ? "dbdump.updateWarnSameMajor" : "dbdump.updateWarn";
}

/**
 * The databases the one-time notice introduces: those recognised by their image
 * whose dump runs. A dump switched off for every container, or for one on its
 * card or by its label, is not news to whoever did it.
 */
export function introDatabases<
  C extends Partial<Pick<Container, "dbTier" | "dbDumpOff" | "dbDumpLabelOff" | "dbDumpsGlobalOff">>,
>(containers: C[]): C[] {
  if (containers.some((c) => c.dbDumpsGlobalOff)) return [];
  return containers.filter((c) => c.dbTier === "curated" && !c.dbDumpOff && !c.dbDumpLabelOff);
}

/**
 * dumpRuns says whether a backup of the container takes a database dump. Its
 * label and the switch for every container decide before its own setting,
 * and a container that only looks like a database dumps once an engine is
 * chosen for it.
 */
export function dumpRuns(
  c: Pick<Container, "dbTier" | "dbDumpOff" | "dbDumpEngine" | "dbDumpLabelOff" | "dbDumpsGlobalOff">
): boolean {
  if (c.dbTier === "" || c.dbDumpLabelOff || c.dbDumpsGlobalOff) return false;
  if (c.dbTier === "label") return true;
  return !c.dbDumpOff && (c.dbTier !== "lookalike" || c.dbDumpEngine !== "");
}

const COVERAGE_KEYS: Record<string, TranslationKey> = {
  stopped: "dbdump.coverageStopped",
  live: "dbdump.coverageLive",
  none: "dbdump.coverageNone",
  unknown: "dbdump.coverageUnknown",
};

/** The line describing what this container's files backup is worth, or null
 *  when the backend reported no coverage at all. */
export function coverageKey(coverage: DbDataCoverage): TranslationKey | null {
  return COVERAGE_KEYS[coverage] ?? null;
}

/**
 * The advice for a failed dump, keyed by the reason the run recorded. Several
 * failures share one remedy where the same thing has to be done about them.
 * Keep in step with RUN_REASON_PREFIXES: dbdump.test.ts fails when a dump
 * failure added there has no entry here.
 */
const REMEDIES: Record<string, TranslationKey> = {
  "database dump failed: the database refused the login": "dbdump.fixAuth",
  "database dump failed: the database user lacks a privilege the dump needs": "dbdump.fixPrivileges",
  "database dump failed: the database server did not accept a connection": "dbdump.fixUnreachable",
  "database dump failed: the container is paused or restarting": "dbdump.fixNotRunning",
  "database dump failed: no dump tool found in the container": "dbdump.fixNoClient",
  "database dump failed: a password file could not be read": "dbdump.fixSecret",
  "database dump failed: no usable credentials in the container settings": "dbdump.fixNoCredentials",
  "database dump failed: Redis asks for a login that is not in the container settings": "dbdump.fixNoCredentialsRedis",
  "database dump failed: Valkey asks for a login that is not in the container settings": "dbdump.fixNoCredentialsRedis",
  "database dump failed: MongoDB asks for a login that is not in the container settings": "dbdump.fixNoCredentialsMongo",
  "database dump failed: the database's system tables need an upgrade": "dbdump.fixNeedsUpgrade",
  "database dump failed: time limit reached": "dbdump.fixTimeout",
  "database dump failed: the backup's own time limit was reached": "dbdump.fixBackupCap",
  "database dump failed: no progress": "dbdump.fixStalled",
  "database dump failed: the dump helper gave no result": "dbdump.fixHelper",
  "database dump failed: the dump was empty": "dbdump.fixDumpData",
  "database dump failed: the dump ended before its completion marker": "dbdump.fixDumpData",
  "database dump failed: the dump tool reported an error": "dbdump.fixDumpData",
  "database dump failed: Docker refused the command": "dbdump.fixDocker",
  "database dump failed: the repository did not accept it": "dbdump.fixRepository",
  "database dump failed: the stored size does not match what was dumped": "dbdump.fixRepository",
  "database dump failed: a damaged dump snapshot could not be removed": "dbdump.fixLeftover",
};

/**
 * remedyKey maps a recorded reason to the advice shown next to it. A reason
 * that carries the tool's own message behind ": " still matches. Cancellations,
 * the success notes, imports and errors from restic or Docker have no advice of
 * ours.
 */
export function remedyKey(reason: string | null | undefined): TranslationKey | null {
  const text = reason?.trim() ?? "";
  if (!text) return null;
  const exact = REMEDIES[text];
  if (exact) return exact;
  for (const [failure, key] of Object.entries(REMEDIES)) {
    if (text.startsWith(failure + ": ")) return key;
  }
  return null;
}

const ASKING_ENGINE = /^database dump failed: (\S+) asks for a login/;

/** The advice of remedyKey as text, with the name of the engine that asks for a login filled in. */
export function remedyText(reason: string | null | undefined, t: (key: TranslationKey) => string): string | null {
  const key = remedyKey(reason);
  return key && t(key).replace("{engine}", ASKING_ENGINE.exec(reason ?? "")?.[1] ?? "");
}
