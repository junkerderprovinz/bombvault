// What single pictures of the manual need on top of the demo server: the
// sign-in, the keys, the shared repository, the pools of the host and the
// like. Each helper is called by the pictures that show its part, so the
// other pages keep the demo server as it is.
import type { Page } from "@playwright/test";

import { FILES_DOCS, FILES_PHOTOS, ZFS_APPDATA, night } from "./demo";
import { container, fileSet, vm } from "./entries";

type Json = Record<string, unknown>;

const NOW = Math.floor(Date.now() / 1000);
const MIN = 60;
const HOUR = 3600;
const DAY = 86400;
const MB = 1024 ** 2;
const GB = 1024 ** 3;
const iso = (at: number) => new Date(at * 1000).toISOString();

async function answer(page: Page, answers: Record<string, unknown>): Promise<void> {
  for (const [path, json] of Object.entries(answers)) {
    await page.route(
      (url) => url.pathname === path,
      (route) => route.fulfill({ json }),
    );
  }
}

/** The owner is signed in with a password, a second factor and a passkey, and
 *  the backups are encrypted. */
export async function stageSignIn(page: Page): Promise<void> {
  await answer(page, {
    "/api/signin/v1/me": { role: "admin", via: "password", owner: true, password: true, twoFactor: true, recoveryLeft: 8, fresh: true, askPassword: true },
    "/api/signin/v1/options": { open: false, owner: true, minPassword: 12, signedIn: true, passkeys: true, services: [] },
    "/api/signin/v1/settings": { askPassword: true, signIn: true },
    "/api/signin/v1/me/passkeys": {
      passkeys: [{ id: "pk1", name: "Phone", created: iso(NOW - 60 * DAY), used: iso(NOW - 5 * HOUR), rpID: "127.0.0.1", synced: true, here: true }],
    },
    "/api/signin/v1/me/sessions": {
      sessions: [{ id: "s1", via: "password", created: iso(NOW - 2 * DAY), seen: iso(NOW), from: "192.168.1.52", agent: "Firefox", current: true }],
    },
    "/api/signin/v1/me/identities": { identities: [] },
    "/api/signin/v1/methods/oidc": { services: [] },
    "/api/signin/v1/accounts": { accounts: [] },
    "/api/encryption": { ok: true, offered: true, recoverable: true, encrypted: true, readable: false, codes: 5, exportLocked: true, passwordWaits: [] },
    "/api/address": { ok: true, address: "https://backup.home.arpa:3443" },
  });
}

const key = (over: Json) => ({
  viaOAuth: false,
  client: "",
  canStartBackups: false,
  canRequestRestores: false,
  createdAt: NOW - 21 * DAY,
  rotatedAt: 0,
  lastUsedAt: NOW - 12 * MIN,
  lastUsedFrom: "192.168.1.52",
  revokedAt: 0,
  revokedReason: "",
  inUse: false,
  unusable: "",
  callsToday: 9,
  ...over,
});

/** An access key for an assistant with what it did, and two API tokens. */
export async function stageAccessKeys(page: Page): Promise<void> {
  const limits = { limit: 20, authEnabled: true, startsPerHour: 12, cooldownMinutes: 15, itemStartsPerDay: 4 };
  await answer(page, {
    "/api/mcp/keys": {
      ok: true,
      ...limits,
      endpointPath: "/mcp",
      certificate: null,
      keys: [
        key({ id: "k1", label: "Desk", client: "claude-code", hint: "7f3c", canStartBackups: true }),
        key({ id: "k2", label: "Laptop", client: "vscode", hint: "b81e", lastUsedAt: NOW - 2 * DAY, lastUsedFrom: "192.168.1.61", callsToday: 0 }),
      ],
      revoked: [],
      oauth: { enabled: false, issuer: "", active: false, grantLimit: 20, connectorPath: "/mcp" },
    },
    "/api/mcp/keys/k1/activity": {
      ok: true,
      events: [
        { at: NOW - 12 * MIN, tool: "list_runs", outcome: "ok", runId: "" },
        { at: NOW - 13 * MIN, tool: "start_backup", outcome: "ok", runId: "mcp-1" },
        { at: NOW - 14 * MIN, tool: "get_status", outcome: "ok", runId: "" },
      ],
      runs: [
        {
          id: "mcp-1",
          targetId: "tg-paperless-ngx",
          target: "paperless-ngx",
          domain: "container",
          kind: "backup",
          status: "success",
          startedAt: NOW - 13 * MIN,
          finishedAt: NOW - 11 * MIN,
          snapshotId: "s",
          bytes: 6.3 * GB,
          error: "",
          acknowledged: false,
          groupId: "",
        },
      ],
    },
    "/api/tokens": {
      ok: true,
      ...limits,
      basePath: "/api/v1/",
      openapiPath: "/api/v1/openapi.json",
      tokens: [
        key({ id: "t1", label: "Home Assistant", hint: "2c9a", lastUsedAt: NOW - 2 * MIN, lastUsedFrom: "192.168.1.40", callsToday: 288 }),
        key({ id: "t2", label: "Update script", hint: "e047", canStartBackups: true, lastUsedAt: NOW - DAY, callsToday: 0 }),
      ],
      revoked: [],
    },
  });
}

/** The repository this server holds for the group, with one member and one
 *  instance that asks to join. */
export async function stageSharedRepo(page: Page): Promise<void> {
  await answer(page, {
    "/api/shared-repo": {
      ok: true,
      defaultPort: 8001,
      memberships: [],
      holdings: [],
      server: {
        containerName: "rest-server-shared",
        folder: "user/shared-repo",
        hostPath: "/mnt/user/shared-repo",
        port: 8001,
        user: "tower",
        repo: "shared",
        url: "http://tower.home.arpa:8001",
        needsHost: false,
        createdAt: NOW - 20 * DAY,
        present: true,
        check: "protected",
        checkDetail: "",
        checkedAt: NOW - HOUR,
        copiesIn: true,
        id: "shared-1",
        former: [],
        members: [
          { memberId: "self", name: "tower", host: "bv-tower", keys: ["k1"], lastSnapshotAt: night(0, 50), self: true },
          { memberId: "m-office", name: "office", host: "bv-office", keys: ["k2"], lastSnapshotAt: night(0, 40) },
        ],
        joins: [{ memberId: "m-lab", name: "lab", host: "bv-lab", state: "asked", askedAt: NOW - 25 * MIN }],
      },
    },
    "/api/shared-repos/upkeep": {
      ok: true,
      repos: [
        {
          id: "shared-1",
          location: "",
          role: "owner",
          members: [
            { host: "bv-tower", name: "tower" },
            { host: "bv-office", name: "office" },
          ],
          space: {
            at: NOW - 2 * DAY,
            total: 412 * GB,
            hosts: [
              { host: "bv-tower", name: "tower", bytes: 386 * GB },
              { host: "bv-office", name: "office", bytes: 171 * GB },
            ],
          },
          running: false,
        },
      ],
    },
  });
}

/** own is what a dataset holds without the ones below it. */
const pool = (dataset: string, used: number, { own = used, ...over }: Json & { own?: number } = {}) => ({
  dataset,
  type: "filesystem",
  hostMountpoint: `/mnt/${dataset}`,
  referenced: own * GB,
  used: used * GB,
  usedByDataset: own * GB,
  mounted: true,
  encrypted: false,
  keyLoaded: true,
  visible: true,
  writable: true,
  memberCode: "",
  managedId: "",
  coveredBy: "",
  vmDisk: false,
  system: false,
  vmVolume: false,
  blockers: [],
  ...over,
});

/** The pools of the host: appdata is an entry already, the media pool is not. */
export async function stagePools(page: Page): Promise<void> {
  const covered = { coveredBy: "cache/appdata" };
  await answer(page, {
    "/api/zfs/connection": { ok: true, code: "ok", target: "root@192.168.1.10", uriTarget: "", version: "zfs-2.3.4", detail: "", zfsBinary: "/usr/sbin/zfs", propagation: "", unpropagated: [] },
    "/api/zfs/host": {
      ok: true,
      available: true,
      code: "ok",
      target: "root@192.168.1.10",
      datasets: [
        pool("cache", 212, { own: 0.2, blockers: ["overlaps-item"] }),
        pool("cache/appdata", 96, { managedId: ZFS_APPDATA, own: 2.4 }),
        pool("cache/appdata/immich", 38.6, covered),
        pool("cache/appdata/nextcloud", 36.6, covered),
        pool("cache/appdata/plex", 18.4, covered),
        pool("tank", 240, { own: 0.1 }),
        pool("tank/documents", 12.7),
        pool("tank/music", 143),
        pool("tank/projects", 84, { own: 6 }),
        pool("tank/projects/drafts", 9),
        pool("tank/projects/renders", 43),
        pool("tank/projects/video", 26),
      ],
      hiddenLegacy: 0,
      unusedZvols: 0,
      notInItem: 0,
      truncated: false,
      maxNameLength: 200,
    },
  });
}

/** What a search for a policy finds: two files of the Documents entry. */
export async function stageFileSearch(page: Page): Promise<void> {
  // Each backup with the size of the file in it and how many days ago the
  // file had last changed.
  const file = (path: string, backups: { night: number; size: number; changed: number }[]) => ({
    domain: "files",
    key: FILES_DOCS,
    path,
    type: "file",
    versions: backups.map((b) => ({
      at: 0,
      row: `${FILES_DOCS}-${b.night}`,
      time: iso(night(b.night, 34)),
      place: "local",
      snapshot: `s${b.night}`,
      size: b.size,
      modified: iso(night(b.changed)),
    })),
  });
  await answer(page, {
    "/api/search/files": {
      ok: true,
      files: [
        file("/documents/insurance/home-policy.pdf", [
          { night: 0, size: 1.8 * MB, changed: 2 },
          { night: 1, size: 1.8 * MB, changed: 2 },
          { night: 2, size: 1.7 * MB, changed: 40 },
        ]),
        file("/documents/insurance/car-policy.pdf", [
          { night: 0, size: 0.9 * MB, changed: 5 },
          { night: 7, size: 0.8 * MB, changed: 200 },
        ]),
      ],
      places: [
        { label: "", domain: "files", remote: false, state: "searched", backups: 30 },
        { label: "Backblaze B2", domain: "files", remote: true, state: "notAsked", backups: 0 },
      ],
      more: false,
    },
  });
}

/** What an export of the newest plex backup would write, locked with the
 *  password of the sign-in. */
export async function stageExport(page: Page): Promise<void> {
  const stem = `plex-${iso(night(0, 2)).slice(0, 19).replace(/[-:]/g, "").replace("T", "-")}`;
  await page.route(
    (url) => url.pathname.endsWith("/export/preview"),
    (route) =>
      route.fulfill({
        json: {
          ok: true,
          export: { folder: "/mnt/user/backups/bombvault/export", files: [`${stem}.tar.gz.age`], replaces: [], bytes: 18.4 * GB, encryption: "signin", key: "export:containers" },
        },
      }),
  );
}

/** Plex with two folders and every .tmp file left out of its backup. */
export async function stageExcludes(page: Page): Promise<void> {
  const folder = "/config/Library/Application Support/Plex Media Server";
  const excludes = [`${folder}/Cache`, `${folder}/Logs`, "*.tmp"];
  await answer(page, {
    "/api/containers": {
      ok: true,
      containers: [container({ name: "plex", image: "lscr.io/linuxserver/plex:latest", excludes })],
    },
    "/api/containers/plex/excludes/preview": {
      ok: true,
      preview: excludes.map((raw) => ({ raw, resolved: raw, status: raw.startsWith("/") ? "translated" : "basename", matches: true })),
    },
  });
}

/** The dumps BombVault made of MariaDB in the last nights. */
export async function stageDumps(page: Page): Promise<void> {
  await answer(page, {
    "/api/containers/mariadb/dbdumps": {
      ok: true,
      dumps: ["9e41c07b", "52d8f3a6", "c7106be4"].map((id, day) => ({
        id,
        time: iso(night(day, 18)),
        engine: "mariadb",
        image: "lscr.io/linuxserver/mariadb:latest",
        version: "11.4.8",
        databases: ["nextcloud"],
        bytes: (212 - day * 3) * MB,
        damaged: false,
        pairedSnapshotId: `s${day}`,
      })),
    },
  });
}

/** A Duplicati job the import can take over. */
export async function stageToolImport(page: Page): Promise<void> {
  await answer(page, {
    "/api/import/tools/preview": {
      ok: true,
      jobs: [
        {
          key: "0",
          tool: "duplicati",
          name: "Family photos",
          enabled: true,
          schedule: "daily 02:30",
          sets: [{ key: "0", name: "Family photos", source: "/source/family-photos", path: "family-photos", excludes: ["*.tmp", ".Trash*"] }],
          dest: { kind: "s3", location: "s3:https://s3.example.com/photos", signIn: "carried" },
          notes: [{ code: "retention" }],
        },
      ],
    },
  });
}

/** A snapshot schedule for a dataset and one for a VM. */
export async function stageSnapshotPlans(page: Page): Promise<void> {
  const plan = (over: Json) => ({
    fs: "",
    cadence: "daily 01:00",
    keep: 7,
    recursive: false,
    skipAsleep: true,
    enabled: true,
    createdAt: NOW - 30 * DAY,
    lastRunAt: night(0, -120),
    lastCode: "ok",
    lastDetail: "1",
    ...over,
  });
  await answer(page, {
    "/api/host-snapshots/plans": {
      ok: true,
      plans: [
        plan({ id: "p1", kind: "zfs", source: "tank/projects", recursive: true, cadence: "daily 12:00", keep: 14, lastRunAt: night(1, 540) }),
        plan({ id: "p2", kind: "vm", source: "homeassistant", keep: 3, skipAsleep: false }),
      ],
    },
  });
}

/** The host answers over SSH, libvirt included. */
export async function stageHostSSH(page: Page): Promise<void> {
  await answer(page, {
    "/api/vm/ssh": { ok: true, host: "192.168.1.10", publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDemoHostKeyOfTheTowerServer bombvault" },
    "/api/vm/ssh/test": { ok: true, libvirt: true },
  });
}

/** A week of automatic copies of the settings. */
export async function stageSettingsCopies(page: Page): Promise<void> {
  await answer(page, {
    "/api/settings/copies": {
      ok: true,
      folder: "/config/settings-copies",
      files: [0, 1, 2, 3, 4, 5, 6].map((day) => {
        const made = iso(night(day, 0));
        return { name: `bombvault-auto-${made.slice(0, 19).replace(/[-:]/g, "").replace("T", "-")}.json`, made };
      }),
    },
    "/api/encryption": { ok: true, offered: true, recoverable: true, encrypted: true, readable: false, codes: 5, exportLocked: true, passwordWaits: [] },
  });
}

/** A new server that found the backups of the old one: nothing is installed
 *  yet, so everything starts switched on. */
export async function stageLostServer(page: Page): Promise<void> {
  const lastBackup = night(0, 5);
  await stageHostSSH(page);
  await answer(page, {
    "/api/discover": { ok: true, discovered: 5 },
    "/api/vms/discover": { ok: true, discovered: 1 },
    "/api/files/discover": { ok: true, discovered: 2 },
    "/api/zfs/discover": { ok: true, discovered: 0 },
    "/api/emergency/offsite-entries": {
      ok: true,
      entries: { containers: {}, vms: {}, fileSets: {}, from: { containers: {}, vms: {}, fileSets: {} } },
    },
    "/api/containers": {
      ok: true,
      containers: ["immich", "nextcloud", "paperless-ngx", "plex", "vaultwarden"].map((name) =>
        container({ name, state: "not-installed", status: "", installed: false, lastBackup }),
      ),
    },
    "/api/vms": { ok: true, vms: [vm({ name: "homeassistant", libvirtName: "homeassistant", state: "not-installed", lastBackup })] },
    "/api/files": {
      ok: true,
      fileSets: [
        fileSet({ id: FILES_DOCS, name: "Documents", path: "documents", lastBackup }),
        fileSet({ id: FILES_PHOTOS, name: "Photos", path: "photos", lastBackup }),
      ],
    },
    "/api/zfs": { ok: true, datasets: [] },
  });
}
