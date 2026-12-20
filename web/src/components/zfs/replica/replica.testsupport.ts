import type { GroupState, ZFSReceiveRequest, ZFSReplica, ZFSReplicaServer } from "../../../lib/api";

export function replica(overrides: Partial<ZFSReplica> = {}): ZFSReplica {
  return {
    target: { kind: "server", id: "nas" },
    afterBackup: true,
    cadence: "",
    keep: { preset: "own", own: [0, 7, 3, 0, 0] },
    keepOnSource: 0,
    state: "ok",
    code: "",
    lastRun: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
    lastBytes: 118 * 1024 * 1024,
    lastSeconds: 42,
    snapshots: [
      { name: "bombvault-replica-20261006014100", created: "2026-10-06T01:41:00Z" },
      { name: "bombvault-replica-20261005014000", created: "2026-10-05T01:40:00Z" },
    ],
    members: [
      {
        dataset: "cache/appdata",
        volume: false,
        targetPath: "backup/bombvault-replica/tower/cache/appdata",
        state: "ok",
        code: "",
        lastBytes: 31 * 1024 * 1024,
        mount: "",
      },
      {
        dataset: "cache/appdata/vm-disk",
        volume: true,
        targetPath: "backup/bombvault-replica/tower/cache/appdata/vm-disk",
        state: "ok",
        code: "",
        lastBytes: 0,
        mount: "",
      },
    ],
    peerState: "",
    ...overrides,
  };
}

export function server(overrides: Partial<ZFSReplicaServer> = {}): ZFSReplicaServer {
  return {
    id: "nas",
    name: "Backup-NAS",
    host: "192.168.1.30",
    user: "root",
    port: 22,
    pool: "backup",
    root: "backup/bombvault-replica",
    enabled: true,
    mountReadOnly: false,
    freeBytes: 3.1 * 1024 ** 4,
    sizeBytes: 8 * 1024 ** 4,
    usedBy: [],
    folder: "tower",
    reachable: true,
    ...overrides,
  };
}

export function group(): GroupState {
  return {
    ok: true,
    active: true,
    instanceId: "self",
    name: "tower",
    passwordSet: true,
    members: [{ id: "peer-1", name: "tower-2", version: "9.9.1", direct: true, relay: false, address: "" }],
    relay: { mode: "project", url: "", projectUrl: "", connected: false, fortress: false, serve: false, serveUrl: "", canServe: true, serveClients: 0 },
    joinedAgo: 0,
    memberSeen: true,
    createdHere: false,
    waiting: [],
    selfAddress: "",
  };
}

export function receiveRequest(overrides: Partial<ZFSReceiveRequest> = {}): ZFSReceiveRequest {
  return {
    id: "rq1",
    peer: "peer-1",
    peerName: "tower-2",
    sourceServer: "tower-2",
    item: "cache/appdata",
    members: ["cache/appdata", "cache/appdata/vm-disk"],
    proposedKeep: { preset: "own", own: [0, 14, 8, 0, 0] },
    state: "asked",
    pool: "",
    root: "",
    keep: { preset: "own", own: [0, 7, 3, 0, 0] },
    askedAt: new Date(Date.now() - 3600 * 1000).toISOString(),
    decidedAt: "",
    lastReceived: "",
    bytes: 0,
    ...overrides,
  };
}
