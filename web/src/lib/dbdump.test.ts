// The remedy table is the only place that names the dbdump.fix* keys, so it is
// also the only place a dump failure can lose its advice. The prefix list is
// imported rather than copied: a reason added to runReason.ts without a remedy
// fails here instead of showing an empty bubble.
import { describe, expect, it } from "vitest";
import type { Container, DbEngine } from "./api";
import { en, type TranslationKey } from "./i18n";
import {
  coverageKey,
  dbDumpNameOf,
  dumpLeftRunning,
  dumpRuns,
  dumpWasCancelled,
  keptStampOf,
  dumpExt,
  ENGINE_NAMES,
  importRefusedKey,
  introDatabases,
  isDbDumpIdentity,
  pairsWith,
  remedyKey,
  remedyText,
  updateWarnKey,
} from "./dbdump";
import { RUN_REASON_PREFIXES } from "./runReason";

describe("dumpWasCancelled", () => {
  it("knows a cancelled dump by its reason, with or without a note behind it", () => {
    expect(dumpWasCancelled("cancelled by the user")).toBe(true);
    expect(dumpWasCancelled("cancelled by the user: orphan stop failed")).toBe(true);
    expect(dumpWasCancelled("database dump failed: no progress")).toBe(false);
    expect(dumpWasCancelled(null)).toBe(false);
  });
});

describe("dumpLeftRunning", () => {
  it("finds the note behind a reason alone and behind a tool's message", () => {
    expect(dumpLeftRunning("cancelled by the user: orphan stop failed")).toBe(true);
    expect(dumpLeftRunning("database dump failed: the dump tool reported an error: x; orphan stop failed")).toBe(true);
    expect(dumpLeftRunning("database dump failed: the dump tool reported an error: orphan stop failed was said")).toBe(false);
    expect(dumpLeftRunning("cancelled by the user")).toBe(false);
  });
});

describe("remedyKey", () => {
  it("every dump failure has a remedy", () => {
    const missing = Object.keys(RUN_REASON_PREFIXES)
      .filter((reason) => reason.startsWith("database dump failed:"))
      .filter((reason) => remedyKey(reason) === null);
    expect(missing).toEqual([]);
  });

  it("reads a reason that carries the tool's own message", () => {
    expect(remedyKey("database dump failed: the database refused the login: FATAL x")).toBe("dbdump.fixAuth");
  });

  it("offers no remedy for a cancellation, a note or an import", () => {
    expect(remedyKey("cancelled by the user")).toBeNull();
    expect(remedyKey("database dump covers one database only")).toBeNull();
    expect(remedyKey("database dump skipped: its run could not be recorded")).toBeNull();
    expect(remedyKey("database import failed: the import tool reported an error")).toBeNull();
    expect(remedyKey("")).toBeNull();
    expect(remedyKey(undefined)).toBeNull();
  });

  it("sends the failures that share advice to the same key", () => {
    expect(remedyKey("database dump failed: the dump was empty")).toBe("dbdump.fixDumpData");
    expect(remedyKey("database dump failed: the dump ended before its completion marker")).toBe("dbdump.fixDumpData");
    expect(remedyKey("database dump failed: the dump tool reported an error")).toBe("dbdump.fixDumpData");
    expect(remedyKey("database dump failed: the repository did not accept it")).toBe("dbdump.fixRepository");
    expect(remedyKey("database dump failed: the stored size does not match what was dumped")).toBe("dbdump.fixRepository");
  });

  it("names the variables of the database that asks for a login", () => {
    const t = (key: TranslationKey) => en[key];
    const missing = (engine: string) =>
      remedyText(`database dump failed: ${engine} asks for a login that is not in the container settings: NOAUTH`, t);
    expect(missing("Redis")).toMatch(/^Redis asks .*REDIS_PASSWORD/);
    expect(missing("Valkey")).toMatch(/^Valkey asks .*REDIS_PASSWORD/);
    expect(missing("MongoDB")).toMatch(/^MongoDB asks .*MONGO_INITDB_ROOT_PASSWORD/);
    expect(remedyText("database dump failed: no usable credentials in the container settings", t)).not.toMatch(/REDIS|MONGO/);
    expect(remedyText("cancelled by the user", t)).toBeNull();
  });

  it("leaves an error from restic or Docker without advice of ours", () => {
    expect(remedyKey("exit status 1: repository is already locked")).toBeNull();
  });
});

describe("coverageKey", () => {
  it("has a sentence for every coverage the backend can report", () => {
    expect(coverageKey("stopped")).toBe("dbdump.coverageStopped");
    expect(coverageKey("live")).toBe("dbdump.coverageLive");
    expect(coverageKey("none")).toBe("dbdump.coverageNone");
    expect(coverageKey("unknown")).toBe("dbdump.coverageUnknown");
    expect(coverageKey("")).toBeNull();
  });
});

describe("pairsWith", () => {
  const dump = { pairedSnapshotId: "abc123" };

  it("matches the snapshot the dump was taken with", () => {
    expect(pairsWith(dump, { id: "abc123" })).toBe(true);
  });

  it("matches an off-site copy through its original id", () => {
    expect(pairsWith(dump, { id: "copy999", original: "abc123" })).toBe(true);
  });

  it("matches nothing when the dump names no snapshot", () => {
    expect(pairsWith({}, { id: "abc123" })).toBe(false);
    expect(pairsWith({ pairedSnapshotId: "" }, { id: "" })).toBe(false);
  });
});

describe("dump identities", () => {
  it("reads the container name out of a dump tag", () => {
    expect(isDbDumpIdentity("dbdump:immich_postgres")).toBe(true);
    expect(dbDumpNameOf("dbdump:immich_postgres")).toBe("immich_postgres");
  });

  it("leaves a container identity alone", () => {
    expect(isDbDumpIdentity("container:immich_postgres")).toBe(false);
    expect(dbDumpNameOf("container:immich_postgres")).toBe("");
  });
});

describe("ENGINE_NAMES", () => {
  it("names the engines as their makers write them", () => {
    expect(Object.values(ENGINE_NAMES)).toEqual(["PostgreSQL", "MySQL", "MariaDB", "MongoDB", "Redis", "Valkey"]);
  });
});

describe("dumpExt", () => {
  it("names the file each engine's own tools read", () => {
    expect(["postgres", "mysql", "mariadb", "mongodb", "redis", "valkey"].map((e) => dumpExt(e as DbEngine))).toEqual([
      ".sql",
      ".sql",
      ".sql",
      ".archive",
      ".rdb",
      ".rdb",
    ]);
  });
});

describe("importRefusedKey", () => {
  it("offers a newer major version only where the engine reads an older dump", () => {
    expect(importRefusedKey("version", "postgres")).toBe("dbdump.importRefused.version");
    expect(importRefusedKey("version", "mariadb")).toBe("dbdump.importRefused.versionSameMajor");
    expect(importRefusedKey("version", "mysql")).toBe("dbdump.importRefused.versionSameMajor");
  });

  it("asks for the version of the dump or a newer one for MongoDB, Redis and Valkey", () => {
    for (const engine of ["mongodb", "redis", "valkey"] as const) {
      expect(importRefusedKey("version", engine)).toBe("dbdump.importRefused.version");
    }
  });

  it("says why a database cannot take the dump", () => {
    expect(importRefusedKey("noAnswer", "redis")).toBe("dbdump.importRefused.noAnswer");
    expect(importRefusedKey("replicaSet", "mongodb")).toBe("dbdump.importRefused.replicaSet");
  });

  it("words every other refusal the same for all engines", () => {
    expect(importRefusedKey("busy", "mysql")).toBe("dbdump.importRefused.busy");
    expect(importRefusedKey("tool failed", "postgres")).toBeNull();
  });
});

describe("updateWarnKey", () => {
  const db = { dbTier: "curated", dbEngine: "", dbDumpEngine: "", dbSuggestedEngine: "" } as const;

  it("promises an import into the new version only where the engine reads an older dump", () => {
    expect(updateWarnKey({ ...db, dbEngine: "mongodb" })).toBe("dbdump.updateWarn");
    expect(updateWarnKey({ ...db, dbEngine: "postgres" })).toBe("dbdump.updateWarn");
    expect(updateWarnKey({ ...db, dbEngine: "mariadb" })).toBe("dbdump.updateWarnSameMajor");
    expect(updateWarnKey({ ...db, dbTier: "lookalike", dbDumpEngine: "mysql" })).toBe("dbdump.updateWarnSameMajor");
    expect(updateWarnKey({ ...db, dbTier: "lookalike", dbSuggestedEngine: "postgres" })).toBe("dbdump.updateWarn");
  });

  it("says nothing for Redis and Valkey, which read the files of any older version", () => {
    expect(updateWarnKey({ ...db, dbEngine: "redis" })).toBeNull();
    expect(updateWarnKey({ ...db, dbEngine: "valkey" })).toBeNull();
  });

  it("says nothing for a container that is not a database", () => {
    expect(updateWarnKey({ ...db, dbTier: "" })).toBeNull();
  });
});

describe("introDatabases", () => {
  function row(name: string, over: Partial<Container> = {}): Container {
    return {
      name,
      dbTier: "curated",
      dbDumpOff: false,
      dbDumpLabelOff: false,
      dbDumpsGlobalOff: false,
      ...over,
    } as Container;
  }

  it("introduces the recognised databases whose dump runs", () => {
    const rows = [
      row("immich_postgres"),
      row("switched_off", { dbDumpOff: true }),
      row("label_off", { dbDumpLabelOff: true }),
      row("by_label", { dbTier: "label" }),
      row("plex", { dbTier: "" }),
    ];
    expect(introDatabases(rows).map((c) => c.name)).toEqual(["immich_postgres"]);
  });

  it("introduces nothing while dumps are off for every container", () => {
    expect(introDatabases([row("immich_postgres", { dbDumpsGlobalOff: true })])).toEqual([]);
  });
});

describe("dumpRuns", () => {
  const db = (over: Partial<Container> = {}) =>
    ({
      dbTier: "curated",
      dbDumpOff: false,
      dbDumpEngine: "",
      dbDumpLabelOff: false,
      dbDumpsGlobalOff: false,
      ...over,
    }) as Container;

  it("is on for a recognised database until it is switched off", () => {
    expect(dumpRuns(db())).toBe(true);
    expect(dumpRuns(db({ dbDumpOff: true }))).toBe(false);
    expect(dumpRuns(db({ dbTier: "" }))).toBe(false);
  });

  it("lets the label and the switch for every container decide first", () => {
    expect(dumpRuns(db({ dbTier: "label", dbDumpOff: true }))).toBe(true);
    expect(dumpRuns(db({ dbDumpLabelOff: true }))).toBe(false);
    expect(dumpRuns(db({ dbTier: "label", dbDumpsGlobalOff: true }))).toBe(false);
  });

  it("waits for an engine before it dumps a container that only looks like a database", () => {
    expect(dumpRuns(db({ dbTier: "lookalike" }))).toBe(false);
    expect(dumpRuns(db({ dbTier: "lookalike", dbDumpEngine: "postgres" }))).toBe(true);
  });
});

describe("keptStampOf", () => {
  it("reads the time stamp of the kept data folder off an import's note", () => {
    const kept = "/mnt/tank/appdata/pg.bombvault-before-import-20261015-194119";
    expect(keptStampOf(`database imported; the previous data folder was kept: ${kept}`)).toBe("20261015-194119");
    expect(keptStampOf(`database imported; the previous data folder was kept: ${kept}; could not start these apps again: app`)).toBe(
      "20261015-194119"
    );
    expect(keptStampOf(`database imported with errors: 2, the previous data folder is kept at ${kept}`)).toBe("20261015-194119");
  });

  it("finds none in a note that names no kept folder", () => {
    expect(keptStampOf("")).toBeNull();
    expect(keptStampOf(undefined)).toBeNull();
    expect(keptStampOf("database imported; the previous data folder was kept: /mnt/x.bombvault-before-import-2026")).toBeNull();
  });
});
