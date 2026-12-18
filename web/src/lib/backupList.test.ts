import { describe, expect, it } from "vitest";
import type { BackupItem, BackupItemRun } from "./api";
import { en } from "./i18n";
import {
  DEFAULT_VIEW,
  NOT_INSTALLED,
  addStart,
  batchParts,
  canBackUp,
  diskFree,
  offersDiskImages,
  entriesOf,
  entryTarget,
  filterEntries,
  itemId,
  itemProgressKey,
  itemReplicaKey,
  listedItems,
  parseTile,
  protection,
  rangeIds,
  rowStatus,
  runStrip,
  showsSelf,
  sortItems,
  stacksOf,
  tileEntries,
  tilePath,
  type ListView,
} from "./backupList";

function item(over: Partial<BackupItem> = {}): BackupItem {
  return {
    kind: "container",
    key: "plex",
    name: "plex",
    included: true,
    paused: false,
    effectiveSchedule: { kind: "everything", spec: "daily@03:00" },
    lastBackup: 1_700_000_000,
    lastRunStatus: "success",
    sourceBytes: 1024,
    installed: true,
    runs: [],
    ...over,
  };
}

function run(status: string, over: Partial<BackupItemRun> = {}): BackupItemRun {
  return { id: `run-${status}`, kind: "backup", status, startedAt: 1_700_000_000, ...over };
}

const names = (items: BackupItem[]) => items.map((i) => i.name);
const ctx = { nameOf: (i: BackupItem) => i.name, isRunning: () => false, lang: "en" };

describe("the chosen tile", () => {
  it("is read from ?kind= and written back to the same address", () => {
    for (const tile of ["container", "vm", "flash", "files", "zfs", NOT_INSTALLED] as const) {
      expect(parseTile(new URLSearchParams(tilePath(tile).split("?")[1]).get("kind"))).toBe(tile);
    }
    expect(tilePath("all")).toBe("/backups");
    expect(tilePath("files")).toBe("/backups?kind=files");
  });

  it("falls back to All for no kind, an unknown one and the self-backup, which has no tile", () => {
    expect(parseTile(null)).toBe("all");
    expect(parseTile("tapes")).toBe("all");
    expect(parseTile("config")).toBe("all");
  });

  it("stands for the entries of its kind, or for what is gone from the host", () => {
    const entries = [
      item({ name: "plex" }),
      item({ name: "pihole", installed: false }),
      item({ kind: "vm", name: "win10", installed: false }),
      item({ kind: "files", name: "Documents", installed: undefined }),
    ];
    expect(names(tileEntries(entries, "all"))).toEqual(["plex", "pihole", "win10", "Documents"]);
    expect(names(tileEntries(entries, "container"))).toEqual(["plex", "pihole"]);
    expect(names(tileEntries(entries, NOT_INSTALLED))).toEqual(["pihole", "win10"]);
  });
});

describe("what the list holds", () => {
  it("drops an entry of a switched-off kind that has neither a backup nor a run", () => {
    const items = [
      item({ name: "never-touched", kindDisabled: true, lastBackup: 0, lastRunStatus: "" }),
      item({ name: "has-backup", kindDisabled: true }),
      item({ name: "only-failed", kindDisabled: true, lastBackup: 0, runs: [run("failed")] }),
      item({ name: "enabled", lastBackup: 0 }),
    ];
    expect(names(listedItems(items))).toEqual(["has-backup", "only-failed", "enabled"]);
  });

  it("does not count BombVault's own container as an entry", () => {
    expect(names(entriesOf([item({ name: "plex" }), item({ name: "bombvault", self: true })]))).toEqual(["plex"]);
  });
});

describe("where things lead", () => {
  it("opens the page of the entry", () => {
    expect(entryTarget(item({ key: "my app" }))).toBe("/backups/container/my%20app");
    expect(entryTarget(item({ kind: "zfs", key: "0123abcd" }))).toBe("/backups/zfs/0123abcd");
    expect(entryTarget(item({ kind: "config", key: "config" }))).toBe("/backups/config/config");
  });

  it("adds the chosen tile's kind, offers the choice elsewhere and nothing while neither kind is on", () => {
    expect(addStart("zfs", { files: true, zfs: true })).toBe("zfs");
    expect(addStart("files", {})).toBe("files");
    expect(addStart("all", { files: true, zfs: true })).toBe("choose");
    expect(addStart("container", { zfs: true })).toBe("choose");
    expect(addStart("all", { container: true })).toBeNull();
  });

  it("finds a running backup under the key the server reports it by", () => {
    expect(itemProgressKey(item({ kind: "vm", key: "win11", name: "Windows 11" }))).toBe("vm:win11");
    expect(itemProgressKey(item({ kind: "files", key: "a1b2", name: "Documents" }))).toBe("files:Documents");
    expect(itemProgressKey(item({ kind: "flash", key: "flash", name: "flash" }))).toBe("flash");
  });
});

describe("protection", () => {
  it("is given while a schedule reaches the entry and a backup of it exists", () => {
    expect(protection(item())).toBe("ok");
  });

  it("is missing for an entry no schedule reaches, whatever old backups it has", () => {
    expect(protection(item({ included: false }))).toBe("none");
    expect(protection(item({ paused: true }))).toBe("none");
    expect(protection(item({ effectiveSchedule: { kind: "none", spec: "" } }))).toBe("none");
  });

  it("is missing for an entry that is gone from the host", () => {
    expect(protection(item({ installed: false }))).toBe("none");
  });

  it("is missing for a database whose dumps are missing, as the coverage counts it", () => {
    expect(protection(item({ dbDumpGap: "db-dump-failing" }))).toBe("none");
    expect(protection(item({ dbDumpGap: "db-dump-only-copy-off" }))).toBe("none");
  });

  it("is missing for a ZFS item whose last run could not read part of its tree", () => {
    expect(protection(item({ zfsMembersSkipped: ["tank/appdata/plex"] }))).toBe("none");
    expect(protection(item({ zfsMembersSkipped: [] }))).toBe("ok");
  });

  it("is pending while the first scheduled run is still to come", () => {
    expect(protection(item({ lastBackup: 0 }))).toBe("pending");
  });

  it("is missing when nothing will run", () => {
    expect(protection(item({ lastBackup: 0, included: false }))).toBe("none");
    expect(protection(item({ lastBackup: 0, paused: true }))).toBe("none");
    expect(protection(item({ lastBackup: 0, effectiveSchedule: { kind: "none", spec: "" } }))).toBe("none");
    expect(protection(item({ lastBackup: 0, installed: false }))).toBe("none");
  });

  it("is missing for an entry the person said not to back up, whatever backups it has", () => {
    expect(protection(item({ included: false, backupDeclined: true }))).toBe("none");
    expect(protection(item({ lastBackup: 0, included: false, backupDeclined: true }))).toBe("none");
  });

  it("is missing for an entry whose section has every storage location switched off, whatever backups it has", () => {
    expect(protection(item({ noPlace: true }))).toBe("none");
    expect(protection(item({ lastBackup: 0, noPlace: true }))).toBe("none");
  });
});

describe("the one status of a row", () => {
  it("puts a failed last run before everything else", () => {
    expect(rowStatus(item({ lastRunStatus: "failed" }), 2)).toEqual({ is: "failed" });
  });

  it("then names open anomalies", () => {
    expect(rowStatus(item(), 2)).toEqual({ is: "anomalies", count: 2 });
  });

  it("shows the last backup of a protected entry", () => {
    expect(rowStatus(item(), 0)).toEqual({ is: "last" });
  });

  it("warns about an entry nothing will back up and waits for one that is scheduled", () => {
    expect(rowStatus(item({ lastBackup: 0, included: false }), 0)).toEqual({ is: "notProtected" });
    expect(rowStatus(item({ lastBackup: 0 }), 0)).toEqual({ is: "waiting" });
  });

  it("says not protected of an entry out of the schedule that still has a backup", () => {
    expect(rowStatus(item({ included: false }), 0)).toEqual({ is: "notProtected" });
  });

  it("says not protected of an entry set aside that still has a backup", () => {
    expect(rowStatus(item({ included: false, backupDeclined: true }), 0)).toEqual({ is: "notProtected" });
  });

  it("leaves only the date on an entry that is gone or whose kind is off, failed or not", () => {
    expect(rowStatus(item({ installed: false, lastRunStatus: "failed" }), 0)).toEqual({ is: "last" });
    expect(rowStatus(item({ kindDisabled: true }), 0)).toEqual({ is: "last" });
  });
});

describe("an entry with a replica", () => {
  const zfs = (over: Partial<BackupItem> = {}) => item({ kind: "zfs", key: "z1", lastBackup: 0, lastRunStatus: "", ...over });

  it("counts as protected once the replica has succeeded without a backup", () => {
    expect(protection(zfs({ replica: { lastAt: 1_700_000_000, lastStatus: "success" } }))).toBe("ok");
    expect(protection(zfs({ replica: { lastAt: 0, lastStatus: "failed" } }))).toBe("pending");
    expect(protection(zfs())).toBe("pending");
  });

  it("shows the replica where the first backup is still awaited", () => {
    expect(rowStatus(zfs({ replica: { lastAt: 1_700_000_000, lastStatus: "success" } }), 0)).toEqual({
      is: "replicated",
      at: 1_700_000_000,
    });
    expect(rowStatus(zfs({ replica: { lastAt: 0, lastStatus: "" } }), 0)).toEqual({ is: "waiting" });
  });

  it("names a failed replica before the date of a backup", () => {
    expect(rowStatus(item({ replica: { lastAt: 1, lastStatus: "failed" } }), 0)).toEqual({ is: "replicaFailed" });
  });

  it("keeps the date of a backup when there is one", () => {
    expect(rowStatus(item({ replica: { lastAt: 1, lastStatus: "success" } }), 0)).toEqual({ is: "last" });
  });

  it("reports its run under a key of its own", () => {
    expect(itemReplicaKey(zfs())).toBe("zfs-replica:z1");
    expect(itemReplicaKey(zfs())).not.toBe(itemProgressKey(zfs()));
  });
});

describe("the run strip", () => {
  it("is ten pills, oldest first, empty where nothing ran", () => {
    const strip = runStrip(item({ runs: [run("success"), run("failed")] }), () => false);
    expect(strip).toHaveLength(10);
    expect(strip.slice(0, 8)).toEqual(Array(8).fill("none"));
    expect(strip.slice(8)).toEqual(["fail", "ok"]);
  });

  it("shows the newest ten of a longer list", () => {
    const runs = Array.from({ length: 14 }, (_, i) => run(i === 0 ? "failed" : "success", { id: `r${i}` }));
    const strip = runStrip(item({ runs }), () => false);
    expect(strip).toHaveLength(10);
    expect(strip.at(-1)).toBe("fail");
  });

  it("colours a run an anomaly was raised on, whatever its outcome", () => {
    const runs = [run("success", { id: "a" }), run("success", { id: "b" })];
    expect(runStrip(item({ runs }), (id) => id === "b").slice(8)).toEqual(["warn", "ok"]);
  });

  it("colours a successful run that left the container's data out", () => {
    const note = "data folders outside Host Data were not backed up: /mnt/.ix-apps/app_mounts/nc/data";
    expect(runStrip(item({ runs: [run("success", { note })] }), () => false).slice(9)).toEqual(["warn"]);
  });

  it("keeps a cancelled and a skipped run grey", () => {
    expect(runStrip(item({ runs: [run("cancelled"), run("skipped")] }), () => false).slice(8)).toEqual(["none", "none"]);
  });

  it("gives no pill to a database dump, a restore or a run that is still going", () => {
    const runs = [
      run("running"),
      run("success", { kind: "dbdump" }),
      run("failed", { kind: "restore" }),
      run("success", { kind: "import" }),
      run("success"),
    ];
    expect(runStrip(item({ runs }), () => false).filter((tone) => tone !== "none")).toEqual(["ok", "ok"]);
  });
});

describe("filtering", () => {
  const entries = [
    item({ name: "plex" }),
    item({ name: "paused", included: false }),
    item({ name: "own-off", paused: true }),
    item({ name: "never", lastBackup: 0 }),
    item({ name: "pihole", installed: false }),
    item({ kind: "files", name: "Documents", installed: undefined }),
  ];
  const view = (over: Partial<ListView>): ListView => ({ ...DEFAULT_VIEW, ...over });
  const left = (v: ListView, query = "") => names(filterEntries(entries, "all", v, query, (i) => i.name));

  it("by schedule", () => {
    expect(left(view({ schedule: "scheduled" }))).toEqual(["plex", "never", "pihole", "Documents"]);
    expect(left(view({ schedule: "paused" }))).toEqual(["paused", "own-off"]);
  });

  it("by backup", () => {
    expect(left(view({ backup: "never" }))).toEqual(["never"]);
    expect(left(view({ backup: "backedUp" }))).not.toContain("never");
  });

  it("by whether the container or VM is still installed", () => {
    expect(left(view({ installed: "notInstalled" }))).toEqual(["pihole"]);
    expect(left(view({ installed: "installed" }))).not.toContain("pihole");
  });

  it("by a search in the name, whatever its case", () => {
    expect(left(DEFAULT_VIEW, "  DOC ")).toEqual(["Documents"]);
  });

  it("by a search in the image, the address and the former names", () => {
    const found = (query: string) =>
      names(
        filterEntries(
          [
            item({ name: "plex", image: "linuxserver/plex:latest", ip: "192.168.20.31" }),
            item({ name: "vaultwarden", formerNames: ["bitwarden"] }),
            item({ name: "plain" }),
          ],
          "all",
          DEFAULT_VIEW,
          query,
          (i) => i.name
        )
      );
    expect(found("LinuxServer")).toEqual(["plex"]);
    expect(found("20.31")).toEqual(["plex"]);
    expect(found("bitw")).toEqual(["vaultwarden"]);
    expect(found("p")).toEqual(["plex", "plain"]);
  });

  it("inside the chosen tile only", () => {
    expect(names(filterEntries(entries, "files", DEFAULT_VIEW, "", (i) => i.name))).toEqual(["Documents"]);
  });
});

describe("sorting", () => {
  const sorted = (items: BackupItem[], field: ListView["sort"]["field"], reversed = false, over = {}) =>
    names(sortItems(items, { field, reversed }, { ...ctx, ...over }));

  it("by name in both directions, numbers in their natural order", () => {
    const items = [item({ name: "node10" }), item({ name: "Alpha" }), item({ name: "node2" })];
    expect(sorted(items, "name")).toEqual(["Alpha", "node2", "node10"]);
    expect(sorted(items, "name", true)).toEqual(["node10", "node2", "Alpha"]);
  });

  it("by status: running, failed, never backed up, fine", () => {
    const items = [
      item({ name: "fine" }),
      item({ name: "never", lastBackup: 0, lastRunStatus: "" }),
      item({ name: "failed", lastRunStatus: "failed" }),
      item({ name: "running" }),
    ];
    const isRunning = (i: BackupItem) => i.name === "running";
    expect(sorted(items, "status", false, { isRunning })).toEqual(["running", "failed", "never", "fine"]);
    expect(sorted(items, "status", true, { isRunning })).toEqual(["fine", "never", "failed", "running"]);
  });

  it("by last backup, newest first, and by size, largest first", () => {
    const items = [
      item({ name: "old", lastBackup: 100, sourceBytes: 5 }),
      item({ name: "new", lastBackup: 300, sourceBytes: null }),
      item({ name: "mid", lastBackup: 200, sourceBytes: 50 }),
    ];
    expect(sorted(items, "lastBackup")).toEqual(["new", "mid", "old"]);
    expect(sorted(items, "lastBackup", true)).toEqual(["old", "mid", "new"]);
    expect(sorted(items, "size")).toEqual(["mid", "old", "new"]);
  });

  it("by address as numbers, with what has none last", () => {
    const items = [
      item({ name: "ten", ip: "192.168.20.10" }),
      item({ name: "none" }),
      item({ name: "nine", ip: "192.168.20.9" }),
      item({ name: "other-net", ip: "10.0.0.200" }),
    ];
    expect(sorted(items, "ip")).toEqual(["other-net", "nine", "ten", "none"]);
    expect(sorted(items, "ip", true)).toEqual(["none", "ten", "nine", "other-net"]);
  });

  it("by schedule, with what never runs last and equal schedules side by side", () => {
    const at = (spec: string) => ({ kind: "domain" as const, spec });
    const items = [
      item({ name: "off", included: false }),
      item({ name: "b-4am", effectiveSchedule: at("daily@04:00") }),
      item({ name: "a-3am", effectiveSchedule: at("daily@03:00") }),
      item({ name: "a-4am", effectiveSchedule: at("daily@04:00") }),
    ];
    expect(sorted(items, "schedule")).toEqual(["a-3am", "a-4am", "b-4am", "off"]);
  });

  it("keeps what is gone from the host after what is installed, in every order", () => {
    const items = [item({ name: "a-gone", installed: false }), item({ name: "z-here" }), item({ name: "b-here" })];
    expect(sorted(items, "name")).toEqual(["b-here", "z-here", "a-gone"]);
    expect(sorted(items, "name", true)).toEqual(["z-here", "b-here", "a-gone"]);
  });
});

describe("BombVault's own container", () => {
  const self = item({ name: "bombvault", self: true, lastBackup: 0 });

  it("shows under All and under Containers", () => {
    expect(showsSelf(self, "all", DEFAULT_VIEW, "")).toBe(true);
    expect(showsSelf(self, "container", DEFAULT_VIEW, "bomb")).toBe(true);
    expect(showsSelf(self, "vm", DEFAULT_VIEW, "")).toBe(false);
    expect(showsSelf(undefined, "all", DEFAULT_VIEW, "")).toBe(false);
  });

  it("leaves when a filter or the search rules it out", () => {
    expect(showsSelf(self, "all", { ...DEFAULT_VIEW, schedule: "scheduled" }, "")).toBe(false);
    expect(showsSelf(self, "all", { ...DEFAULT_VIEW, backup: "never" }, "")).toBe(false);
    expect(showsSelf(self, "all", { ...DEFAULT_VIEW, installed: "notInstalled" }, "")).toBe(false);
    expect(showsSelf(self, "all", { ...DEFAULT_VIEW, installed: "installed" }, "")).toBe(true);
    expect(showsSelf(self, "all", DEFAULT_VIEW, "plex")).toBe(false);
  });
});

describe("picking a range", () => {
  const order = ["a", "b", "c", "d", "e"];

  it("takes every row between the one picked last and the clicked one, in either direction", () => {
    expect(rangeIds(order, "b", "d")).toEqual(["b", "c", "d"]);
    expect(rangeIds(order, "d", "b")).toEqual(["b", "c", "d"]);
    expect(rangeIds(order, "c", "c")).toEqual(["c"]);
  });

  it("is the clicked row alone without a row picked before, or with one that is out of view", () => {
    expect(rangeIds(order, null, "d")).toEqual(["d"]);
    expect(rangeIds(order, "gone", "d")).toEqual(["d"]);
  });

  it("tells a container from a VM of the same name", () => {
    expect(itemId(item({ key: "debian" }))).not.toBe(itemId(item({ kind: "vm", key: "debian" })));
  });
});

describe("acting on several entries", () => {
  it("backs up what is installed, not BombVault itself and nothing of a kind that is off", () => {
    expect(canBackUp(item())).toBe(true);
    expect(canBackUp(item({ installed: false }))).toBe(false);
    expect(canBackUp(item({ self: true }))).toBe(false);
    expect(canBackUp(item({ kindDisabled: true }))).toBe(false);
    expect(canBackUp(item({ kind: "files", installed: undefined }))).toBe(true);
  });

  it("splits a selection into one batch per kind, each with the keys of its routes", () => {
    const parts = batchParts([
      item({ key: "plex" }),
      item({ kind: "vm", key: "win11", name: "Windows 11" }),
      item({ key: "gitea" }),
      item({ kind: "files", key: "f1", name: "Documents" }),
    ]);
    expect(parts).toEqual([
      { kind: "container", keys: ["plex", "gitea"] },
      { kind: "vm", keys: ["win11"] },
      { kind: "files", keys: ["f1"] },
    ]);
  });
});

describe("stacks", () => {
  const member = (name: string, over: Partial<BackupItem> = {}) => item({ key: name, name, stack: "immich", ...over });

  it("are the compose projects with two or more backed-up containers, by name", () => {
    const stacks = stacksOf(
      [
        member("immich_redis"),
        member("immich"),
        member("zeta-app", { stack: "zeta" }),
        member("zeta-db", { stack: "zeta" }),
        member("lonely", { stack: "solo" }),
        item({ name: "no-stack" }),
        item({ kind: "vm", name: "vm", stack: "immich" }),
      ],
      "en"
    );
    expect(stacks.map((s) => [s.project, names(s.members)])).toEqual([
      ["immich", ["immich", "immich_redis"]],
      ["zeta", ["zeta-app", "zeta-db"]],
    ]);
  });

  it("count a container that is gone, and not one that was never backed up", () => {
    const gone = member("immich_postgres", { installed: false, lastBackup: 0 });
    const fresh = member("immich_ml", { lastBackup: 0 });
    expect(names(stacksOf([member("immich"), gone, fresh], "en")[0].members)).toEqual(["immich", "immich_postgres"]);
    expect(stacksOf([member("immich"), fresh], "en")).toEqual([]);
  });
});

describe("a desktop build without disk images", () => {
  it("is any build that does not ask for them, since only a tree with the disk pages can offer one", () => {
    expect(offersDiskImages(undefined)).toBe(false);
    expect(offersDiskImages("")).toBe(false);
    expect(offersDiskImages("off")).toBe(false);
    expect(offersDiskImages("on")).toBe(true);
  });

  it("offers folders alone", () => {
    for (const key of ["desk.aloneSub", "backups.add.hintDesktop"] as const) {
      expect(en[diskFree(key, true)]).toBe(en[key]);
      expect(en[diskFree(key, false)]).not.toMatch(/disk/i);
    }
  });
});
