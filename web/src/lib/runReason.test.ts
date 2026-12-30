// runReason has no framework dependency, and RunReasonText returns a plain
// element tree, so both are checked as objects without jsdom. The stub resolver
// returns the key, which makes the chosen translation assertable.
import { describe, expect, it } from "vitest";
import {
  backupNotes,
  isOwnReason,
  dataMissing,
  imageNotSaved,
  dataOutsideHost,
  isWarningNote,
  runReason,
  runReasonParts,
  RunReasonText,
  RUN_REASON_PREFIXES,
  restoreNotes,
} from "./runReason";
import type { TranslationKey } from "./i18n";

const t = (key: TranslationKey): string => key;

interface ElementNode {
  type?: unknown;
  props?: { dir?: string; children?: unknown };
}

function children(node: unknown): unknown[] {
  const kids = (node as ElementNode).props?.children;
  return Array.isArray(kids) ? kids : [kids];
}

describe("the notes of a restored stack member", () => {
  it("say it stayed stopped and why the project folder failed", () => {
    const left = restoreNotes("the project folder of this stack did not come back, so the container was left stopped: restic restore failed");
    expect(left.stayedStopped).toBe(true);
    expect(left.folderFailed).toBe("restic restore failed");
  });

  it("name the folders a restore left out", () => {
    const note = "folders in this backup were left out, because they hold files now and are no longer selected: /mnt/user/appdata/media";
    expect(restoreNotes(note).leftOut).toBe(note);
    expect(isWarningNote(note)).toBe(true);
  });

  it("say it stayed stopped for a database without its data and for its dependents", () => {
    expect(restoreNotes("restored without its data, because only database dumps of it exist: start it and import a dump").stayedStopped).toBe(true);
    expect(restoreNotes('restored and left stopped: not started: dependency "pg" was not restored/started').stayedStopped).toBe(true);
    expect(restoreNotes("").stayedStopped).toBe(false);
  });
});

describe("runReason", () => {
  it("translates database dump reasons with detail", () => {
    expect(runReason("database dump failed: the database refused the login: FATAL x", t)).toBe(
      "runReason.dbdumpAuth: FATAL x"
    );
    expect(runReasonParts("database dump failed: the database refused the login: FATAL x", t)).toEqual({
      head: "runReason.dbdumpAuth",
      detail: "FATAL x",
    });
  });

  it("translates every reason it knows, with and without a detail", () => {
    for (const [reason, key] of Object.entries(RUN_REASON_PREFIXES)) {
      expect(runReason(reason, t)).toBe(key);
      expect(runReasonParts(`${reason}: tail`, t)).toEqual({ head: key, detail: "tail" });
    }
  });

  it("covers the reasons that carry more than a tool message", () => {
    expect(runReason("database dump failed: the database's system tables need an upgrade", t)).toBe(
      "runReason.dbdumpNeedsUpgrade"
    );
    expect(runReason("database dump failed: the backup's own time limit was reached", t)).toBe(
      "runReason.dbdumpBackupCap"
    );
    expect(runReason("database dump failed: a damaged dump snapshot could not be removed: 1a2b3c4d", t)).toBe(
      "runReason.dbdumpLeftover: 1a2b3c4d"
    );
    expect(runReason("database import failed and the old data could not be put back: /a, /b", t)).toBe(
      "runReason.dbimportRollback: /a, /b"
    );
    expect(runReason("database import failed: the import tool reported an error: exit 1", t)).toBe(
      "runReason.dbimportFailed: exit 1"
    );
  });

  it("counts the errors an import reported, and keeps the folder as the detail", () => {
    const counted = (key: TranslationKey, n?: number): string => `${key}(${n})`;
    expect(
      runReasonParts("database imported with errors: 1, the previous data folder is kept at /mnt/pg.old", counted)
    ).toEqual({ head: "runReason.dbimportErrors(1)", detail: "/mnt/pg.old" });
    expect(
      runReasonParts("database imported with errors: 12, the previous data folder is kept at /mnt/pg.old", counted)
    ).toEqual({ head: "runReason.dbimportErrors(12)", detail: "/mnt/pg.old" });
  });

  it("prefers an exact match over a prefix", () => {
    expect(runReason("cancelled by the user", t)).toBe("runReason.cancelled");
    expect(runReasonParts("cancelled by the user", t)).toEqual({
      head: "runReason.cancelled",
      detail: "",
    });
  });

  it("translates the note that a dump may still be running", () => {
    expect(runReasonParts("cancelled by the user: orphan stop failed", t)).toEqual({
      head: "runReason.cancelled",
      detail: "",
      note: "runReason.dbdumpOrphan",
    });
    expect(runReason("database dump failed: the dump tool reported an error: ERROR 1045; orphan stop failed", t)).toBe(
      "runReason.dbdumpTool: ERROR 1045; runReason.dbdumpOrphan"
    );
    expect(runReason("database dump failed: time limit reached: orphan stop failed", t)).toBe(
      "runReason.dbdumpTimeout; runReason.dbdumpOrphan"
    );
  });

  it("names the apps an import left stopped in the reader's language", () => {
    const withApps = (key: TranslationKey): string => `${key} {apps}`;
    expect(
      runReasonParts(
        "database imported; the previous data folder was kept: /mnt/pg.old; could not start these apps again: immich_server, immich_ml",
        withApps
      )
    ).toEqual({
      head: "runReason.dbimportKeptOld {apps}",
      detail: "/mnt/pg.old",
      note: "runReason.dbimportAppsDown immich_server, immich_ml",
      apps: { key: "runReason.dbimportAppsDown", names: ["immich_server", "immich_ml"] },
    });
    expect(
      runReason(
        "database import failed: the import tool reported an error: exit 1: x; these apps stay stopped until the data folder is sorted out: immich_server",
        withApps
      )
    ).toBe("runReason.dbimportFailed {apps}: exit 1: x; runReason.dbimportAppsStopped immich_server");
  });

  it("counts the apps so their sentence can agree with them", () => {
    const counts: number[] = [];
    const record = (key: TranslationKey, n?: number): string => {
      if (n !== undefined) counts.push(n);
      return key;
    };
    const kept = "database imported; the previous data folder was kept: /mnt/pg.old";
    runReasonParts(`${kept}; could not start these apps again: immich_server`, record);
    runReasonParts(`${kept}; could not start these apps again: immich_server, immich_ml, immich_web`, record);
    expect(counts).toEqual([1, 3]);
  });

  it("hands back a reason it does not know", () => {
    expect(runReason("Fatal: repository is already locked", t)).toBe("Fatal: repository is already locked");
    expect(runReasonParts("Fatal: repository is already locked", t)).toEqual({
      head: "Fatal: repository is already locked",
      detail: "",
    });
    expect(runReason("", t)).toBe("");
  });

  it("says after how many hours the stall guard stopped a run", () => {
    const counted = (key: TranslationKey, n?: number): string => `${key}(${n})`;
    expect(runReason("stopped by the stall guard after 1 hour without progress", counted)).toBe("runReason.stalled(1)");
    expect(runReason("stopped by the stall guard after 3 hours without progress", counted)).toBe("runReason.stalled(3)");
  });

  it("names the dataset a stalled ZFS run was reading", () => {
    const withDataset = (key: TranslationKey, n?: number): string => `${key}(${n}) {dataset}`;
    expect(
      runReason("stopped by the stall guard after 2 hours without progress while reading tank/app data", withDataset)
    ).toBe("runReason.stalledReading(2) tank/app data");
    expect(isOwnReason("stopped by the stall guard after 2 hours without progress while reading tank/app")).toBe(true);
    expect(isOwnReason("stopped by the stall guard after 2 hours without progress")).toBe(true);
  });

  it("owns a reason only while it stands alone", () => {
    expect(isOwnReason("database dump failed: the dump was empty")).toBe(true);
    expect(isOwnReason("database dump failed: the dump was empty: exit 1")).toBe(false);
    expect(isOwnReason("Fatal: repository is already locked")).toBe(false);
  });
});

describe("a refused run about a key", () => {
  it.each([
    ["adopt-busy", "emergency.code.adopt-busy"],
    ["kit-ambiguous", "emergency.code.kit-ambiguous"],
    ["release-limit", "emergency.code.release-limit"],
    ["deposit-changed", "deposit.code.deposit-changed"],
    ["release-decided", "deposit.code.release-decided"],
    ["own-login-needed", "secrets.ownLoginNeeded"],
  ])("says the stored code %s as its sentence", (code, key) => {
    expect(runReason(code, t)).toBe(key);
  });

  it("keeps the sentence an older run stored", () => {
    expect(runReason("this is not a BombVault recovery kit", t)).toBe("this is not a BombVault recovery kit");
  });
});

describe("RunReasonText", () => {
  it("isolates the detail and leaves the head to the page direction", () => {
    const parts = children(RunReasonText({ reason: "database dump failed: the dump tool reported an error: ERROR 1045", t }));
    expect(parts[0]).toBe("runReason.dbdumpTool");
    expect(parts[1]).toBe(": ");
    const detail = parts[2] as ElementNode;
    expect(detail.type).toBe("bdi");
    expect(detail.props?.dir).toBe("ltr");
    expect(detail.props?.children).toBe("ERROR 1045");
  });

  it("follows the page direction for the note that a dump may still be running", () => {
    const parts = children(
      RunReasonText({ reason: "database dump failed: the dump tool reported an error: ERROR 1045; orphan stop failed", t })
    );
    expect(parts[0]).toBe("runReason.dbdumpTool");
    expect((parts[2] as ElementNode).props?.children).toBe("ERROR 1045");
    expect(parts.slice(3)).toEqual(["; ", "runReason.dbdumpOrphan"]);
  });

  it("isolates every app name in the note that says which apps stay stopped", () => {
    const withApps = (key: TranslationKey): string => `${key} {apps}`;
    const parts = children(
      RunReasonText({
        reason:
          "database import failed: the import tool reported an error: exit 1; " +
          "these apps stay stopped until the data folder is sorted out: immich_server, immich_ml",
        t: withApps,
      })
    );
    const note = children(parts[parts.length - 1]);
    expect(note[0]).toBe("runReason.dbimportAppsStopped ");
    const first = note[1] as ElementNode;
    expect(first.type).toBe("bdi");
    expect(first.props?.dir).toBe("ltr");
    expect(first.props?.children).toBe("immich_server");
    expect(note[2]).toBe(", ");
    expect((note[3] as ElementNode).props?.children).toBe("immich_ml");
  });

  it("isolates the dataset a stalled ZFS run was reading", () => {
    const withDataset = (key: TranslationKey): string => `${key} {dataset}.`;
    const parts = children(
      RunReasonText({ reason: "stopped by the stall guard after 1 hour without progress while reading tank/app", t: withDataset })
    );
    expect(parts[0]).toBe("runReason.stalledReading ");
    const dataset = parts[1] as ElementNode;
    expect(dataset.type).toBe("bdi");
    expect(dataset.props?.dir).toBe("ltr");
    expect(dataset.props?.children).toBe("tank/app");
    expect(parts[2]).toBe(".");
  });

  it("renders a reason without a detail as bare text", () => {
    const parts = children(RunReasonText({ reason: "database dump failed: no progress", t }));
    expect(parts).toEqual(["runReason.dbdumpStalled"]);
  });
});

describe("data outside Host Data", () => {
  const note = "data folders outside Host Data were not backed up: /mnt/.ix-apps/app_mounts/nc/data";

  it("is a warning on a successful run", () => {
    expect(isWarningNote(note)).toBe(true);
    expect(dataOutsideHost(note)).toBe(true);
    expect(dataOutsideHost("database dump covers one database only")).toBe(false);
  });

  it("is translated up to the paths", () => {
    const parts = runReasonParts(note, t);
    expect(parts.head).toBe("runReason.dataOutsideHost");
    expect(parts.detail).toBe("/mnt/.ix-apps/app_mounts/nc/data");
  });
});

describe("data folders that are not there", () => {
  const note = "data folders that could not be found were not backed up: /mnt/user/appdata/media";

  it("is a warning of its own and is not called outside Host Data", () => {
    expect(isWarningNote(note)).toBe(true);
    expect(dataMissing(note)).toBe(true);
    expect(dataOutsideHost(note)).toBe(false);
  });

  it("is translated up to the paths", () => {
    const parts = runReasonParts(note, t);
    expect(parts.head).toBe("runReason.dataMissing");
    expect(parts.detail).toBe("/mnt/user/appdata/media");
  });
});

describe("an image that was not saved", () => {
  const note = "the self-built image could not be backed up";

  it("is a warning with a translation", () => {
    expect(isWarningNote(note)).toBe(true);
    expect(runReasonParts(note, t).head).toBe("runReason.imageNotSaved");
  });

  it("is found behind another note", () => {
    const both = `data folders that could not be found were not backed up: /mnt/user/a; ${note}`;
    expect(backupNotes(both)).toEqual(["data folders that could not be found were not backed up: /mnt/user/a", note]);
    expect(imageNotSaved(both)).toBe(true);
    expect(imageNotSaved("data folders that could not be found were not backed up: /mnt/user/a")).toBe(false);
  });
});

describe("files restic could not read", () => {
  const note = "some files could not be read and are missing from this backup: error: open /data/key.pem: permission denied";

  it("is a warning on a successful run, translated up to restic's reason", () => {
    expect(isWarningNote(note)).toBe(true);
    const parts = runReasonParts(note, t);
    expect(parts.head).toBe("runReason.filesUnreadable");
    expect(parts.detail).toBe("error: open /data/key.pem: permission denied");
  });
});

describe("files another program held open", () => {
  const note =
    "some files were open in another program and are missing from this backup: /C/Users/anna/mail.db, /C/Users/anna/notes.db; some files could not be read and are missing from this backup: open /C/Users/anna/key.pem: access denied; older backups were kept";

  it("is a note of its own that names the files by their paths", () => {
    expect(isWarningNote(note)).toBe(true);
    const [inUse, unreadable, kept] = backupNotes(note);
    const parts = runReasonParts(inUse, t);
    expect(parts.head).toBe("runReason.filesInUse");
    expect(parts.detail).toBe("/C/Users/anna/mail.db, /C/Users/anna/notes.db");
    expect(runReasonParts(unreadable, t).head).toBe("runReason.filesUnreadable");
    expect(runReasonParts(kept, t).head).toBe("runReason.olderBackupsKept");
  });
});

describe("a backup that saw less than it should", () => {
  const note = "selected folders are missing from this backup: /mnt/user/data/pics; older backups were kept";

  it("is a warning that names the folder and says what happened to the older backups", () => {
    expect(isWarningNote(note)).toBe(true);
    expect(backupNotes(note)).toEqual(["selected folders are missing from this backup: /mnt/user/data/pics", "older backups were kept"]);
    const parts = runReasonParts(backupNotes(note)[0], t);
    expect(parts.head).toBe("runReason.foldersMissing");
    expect(parts.detail).toBe("/mnt/user/data/pics");
    expect(runReasonParts("older backups were kept", t).head).toBe("runReason.olderBackupsKept");
  });

  it("is a warning when the backup read nothing", () => {
    expect(isWarningNote("this backup holds no files, while earlier backups held some; older backups were kept")).toBe(true);
  });

  it("is a warning on the run of a stack's member", () => {
    expect(isWarningNote("the project folder of this stack holds no files and was not backed up: /mnt/user/stacks/site")).toBe(true);
  });
});

describe("containers left without a network", () => {
  const note = "some containers have no network until they are restarted: bombvault";

  it("is a warning, translated up to the names", () => {
    expect(isWarningNote(note)).toBe(true);
    const parts = runReasonParts(note, t);
    expect(parts.head).toBe("runReason.noNetworkUntilRestart");
    expect(parts.detail).toBe("bombvault");
  });
});

describe("containers that did not start again", () => {
  const note = "some containers did not start again: qbittorrent, prowlarr";

  it("is a warning, translated up to the names", () => {
    expect(isWarningNote(note)).toBe(true);
    const parts = runReasonParts(note, t);
    expect(parts.head).toBe("runReason.containersNotBack");
    expect(parts.detail).toBe("qbittorrent, prowlarr");
  });

  it("is read off a restore's notes", () => {
    expect(restoreNotes(`restored without the GPU or runtime the container used; ${note}`).notBack).toEqual([
      "qbittorrent",
      "prowlarr",
    ]);
  });
});

describe("isWarningNote", () => {
  it("warns about a successful import that left an app stopped", () => {
    expect(isWarningNote("database imported; the previous data folder was kept: /mnt/pg.old")).toBe(false);
    expect(
      isWarningNote("database imported; the previous data folder was kept: /mnt/pg.old; could not start these apps again: immich_server")
    ).toBe(true);
  });
});

describe("what a VM backup leaves out", () => {
  const tpm = "the state of the VM's TPM is not in this backup";
  const disks = "some disks of the VM are not in this backup: vdb (network), sda (lun)";

  it("is a warning on a successful run, each note on its own", () => {
    expect(isWarningNote(tpm)).toBe(true);
    expect(isWarningNote(disks)).toBe(true);
    expect(backupNotes(`${tpm}; ${disks}`)).toEqual([tpm, disks]);
  });
});

describe("a desktop run whose folder or storage location is gone", () => {
  it("reads in the desktop app's own words", () => {
    expect(runReason("the folder of this set is not on this computer", t)).toBe("runReason.setFolderGoneDesktop");
    expect(runReason("the storage location is not on this computer", t)).toBe("runReason.repoGoneDesktop");
  });
});

describe("a backup whose storage location went away while it ran", () => {
  it("says so in the reader's language", () => {
    expect(runReason("backup failed: the storage location went away during the backup", t)).toBe("runReason.repoWentAway");
  });
});

describe("a backup whose storage location left its folder while it ran", () => {
  it("names the folder after the reason in the reader's language", () => {
    const left =
      "backup failed: the storage location disappeared during the backup, and what it wrote may be in this folder on the computer's own disk";
    expect(runReason(`${left}: /mnt/usb/repo`, t)).toBe("runReason.repoLeft: /mnt/usb/repo");
  });
});
