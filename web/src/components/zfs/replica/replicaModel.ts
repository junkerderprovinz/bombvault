import type {
  GroupMember,
  ZFSReplica,
  ZFSReplicaKeep,
  ZFSReplicaKeepCounts,
  ZFSReplicaKeepPreset,
  ZFSReplicaPool,
  ZFSReplicaServer,
  ZFSReplicaState,
} from "../../../lib/api";
import { humanBytes } from "../../../lib/forecast";
import type { TranslationKey } from "../../../lib/i18n";
import { KEEP_PRESETS } from "../../../lib/keepPlan";
import { zfsCodeSentence } from "../../../lib/zfsCodes";

type Translate = (key: TranslationKey, n?: number) => string;

/** The keep rule a new replica starts with: about a month of dailies and
 *  weeklies. */
export const DEFAULT_KEEP: ZFSReplicaKeep = { preset: "own", own: [0, 7, 3, 0, 0] };

export const KEEP_PRESET_KEY = {
  short: "zfs.replica.keep.short",
  balanced: "zfs.replica.keep.balanced",
  long: "zfs.replica.keep.long",
  own: "zfs.replica.keep.own",
} as const satisfies Record<ZFSReplicaKeepPreset, TranslationKey>;

/** The labels of the five numbers, in the order the counts hold them. */
export const KEEP_FIELDS: readonly { label: TranslationKey; unit?: TranslationKey }[] = [
  { label: "zfs.replica.keep.latest" },
  { label: "zfs.replica.keep.daily", unit: "unitFields.unitDays" },
  { label: "zfs.replica.keep.weekly", unit: "unitFields.unitWeeks" },
  { label: "zfs.replica.keep.monthly", unit: "unitFields.unitMonths" },
  { label: "zfs.replica.keep.yearly", unit: "unitFields.unitYears" },
];

const KEEP_SUMMARY_KEYS: readonly TranslationKey[] = [
  "zfs.replica.keepSummary.latest",
  "zfs.replica.keepSummary.daily",
  "zfs.replica.keepSummary.weekly",
  "zfs.replica.keepSummary.monthly",
  "zfs.replica.keepSummary.yearly",
];

export function keepCounts(keep: ZFSReplicaKeep): ZFSReplicaKeepCounts {
  return keep.preset === "own" ? keep.own : KEEP_PRESETS[keep.preset];
}

/** keepSummary words a rule as "7 daily, 3 weekly", leaving out the zeros. All
 *  zeros keep every snapshot, which a target that grows without limit has to say. */
export function keepSummary(t: Translate, keep: ZFSReplicaKeep): string {
  const parts = keepCounts(keep)
    .map((n, i) => (n > 0 ? t(KEEP_SUMMARY_KEYS[i], n) : ""))
    .filter(Boolean);
  return parts.length > 0 ? parts.join(", ") : t("zfs.replica.keepSummary.all");
}

/** keepCount reads a typed count as a whole number of snapshots. */
export function keepCount(raw: string): number {
  return Math.max(0, Math.floor(Number(raw)) || 0);
}

/** withOwnCount sets one of the five numbers, clamped to a whole count. */
export function withOwnCount(counts: ZFSReplicaKeepCounts, index: number, raw: string): ZFSReplicaKeepCounts {
  const value = keepCount(raw);
  return counts.map((n, i) => (i === index ? value : n)) as ZFSReplicaKeepCounts;
}

export function replicaProgressKey(itemId: string): string {
  return `zfs-replica:${itemId}`;
}

/** replicaRestoreKey is the progress key a bring back reports on, apart from
 *  the item's replica runs. */
export function replicaRestoreKey(itemId: string): string {
  return `zfs-replica-restore:${itemId}`;
}

/** targetRoot is the root above a copy's server folder. A copy lives at
 *  <root>/<server>/<source dataset>, so the path minus the dataset and the
 *  server folder is the root. */
export function targetRoot(targetPath: string, dataset: string): string {
  const serverFolder = targetPath.endsWith("/" + dataset) ? targetPath.slice(0, -dataset.length - 1) : targetPath;
  const cut = serverFolder.lastIndexOf("/");
  return cut < 0 ? serverFolder : serverFolder.slice(0, cut);
}

/** The commands the snapshot sheet hands out for the target server. */
export function cloneCommand(targetPath: string, dataset: string, snapshot: string): string {
  const leaf = dataset.slice(dataset.lastIndexOf("/") + 1);
  return `zfs clone ${targetPath}@${snapshot} ${targetRoot(targetPath, dataset)}/clone-${leaf}`;
}

export function takeoverCommand(targetPath: string): string {
  return `zfs inherit -r readonly ${targetPath} && zfs list -rH -o name -t filesystem ${targetPath} | xargs zfs set canmount=on && zfs mount -a`;
}

/** restorePreview is the dataset a bring back creates, as the question names
 *  it before the time stamp is known. It follows zfsrepl.RestoreName: beside
 *  the item, or inside the pool for a pool's top dataset. */
export function restorePreview(dataset: string): string {
  return dataset.includes("/") ? `${dataset}-bombvault-restore-…` : `${dataset}/bombvault-restore-…`;
}

/** testFailure words a failed connection test. A check of the host, user or
 *  port answers with the generic code, and its own text says more. */
export function testFailure(t: Translate, result: { code: string; error?: string }): string {
  if ((result.code === "" || result.code === "zfs-error") && result.error) return result.error;
  return zfsCodeSentence(t, result.code);
}

/** The delegation a user other than root needs on the receiving pool. */
export function allowLine(user: string): string {
  return `zfs allow ${user} receive,create,mount,rollback,destroy,userprop,readonly,canmount <pool>`;
}

/** An example path below a root, for the hint beside the root field. */
export function examplePath(root: string, serverName: string, dataset = "tank/appdata"): string {
  return `${root}/${serverName}/${dataset}`;
}

/** The root a pool offers before anyone types one. */
export function defaultRoot(pool: string): string {
  return pool ? `${pool}/bombvault-replica` : "";
}

/** A pool as a picker shows it, with its free space once it is known. */
export function poolLabel(t: Translate, pool: ZFSReplicaPool): string {
  return pool.sizeBytes
    ? t("zfs.replica.add.pool").replace("{pool}", () => pool.name).replace("{free}", () => humanBytes(pool.freeBytes))
    : pool.name;
}

/** The name a target goes by on screen: the server's name, or the paired
 *  instance's, falling back to its id while the group is not loaded. */
export function targetName(
  replica: ZFSReplica,
  servers: readonly ZFSReplicaServer[],
  members: readonly GroupMember[],
): string {
  const { kind, id } = replica.target;
  if (kind === "server") return servers.find((s) => s.id === id)?.name ?? id;
  if (kind === "peer") return members.find((m) => m.id === id)?.name || id;
  return "";
}

/** The member a sheet and the clone command speak about: the item's root. */
export function rootMember(replica: ZFSReplica, dataset: string) {
  return replica.members.find((m) => m.dataset === dataset) ?? replica.members[0];
}

/** peerHolds is true while a paired instance has not allowed the replica, or
 *  has taken the permission back, so nothing can be sent there. */
export function peerHolds(replica: ZFSReplica): boolean {
  return replica.target.kind === "peer" && replica.peerState !== "allowed";
}

/** waitingCode is why a replica in state "waiting" does not run. The view
 *  names it; without a code it is the switched-off server, or else the ZFS
 *  domain. */
export function waitingCode(replica: ZFSReplica, servers: readonly ZFSReplicaServer[]): string {
  if (replica.code) return replica.code;
  const { kind, id } = replica.target;
  const server = kind === "server" ? servers.find((s) => s.id === id) : undefined;
  return server && !server.enabled ? "server-disabled" : "domain-off";
}

export function isRunning(state: ZFSReplicaState, progressActive: boolean): boolean {
  return state === "running" || progressActive;
}

export function unixOf(rfc3339: string): number {
  return rfc3339 ? Math.floor(Date.parse(rfc3339) / 1000) : 0;
}

export function serverFree(t: Translate, server: ZFSReplicaServer): string {
  return t("zfs.replica.servers.free")
    .replace("{free}", () => humanBytes(server.freeBytes))
    .replace("{size}", () => humanBytes(server.sizeBytes));
}

/** canReplicate is true when a run can be started from a button: the item has
 *  a target, a paired instance has allowed it, and the replica is not parked
 *  behind a switched-off server or module. */
export function canReplicate(replica: ZFSReplica): boolean {
  return replica.target.kind !== "none" && !peerHolds(replica) && replica.state !== "waiting";
}
