// Three nodes for the specs of the node pages: one online that backs up to the
// receiving server, one away at a storage location, and one that has not
// answered yet. Once a spec has the phrase shown, an instance of the kind the
// window asked for joins the group on the second look, and once the window
// adopts it, it is listed as a node that plans itself.
import type { Page, Route } from "@playwright/test";

const NOW = Math.floor(Date.now() / 1000);
const HOUR = 3600;
const DAY = 86400;
const iso = (at: number) => new Date(at * 1000).toISOString();

export interface StagedNode {
  id: string;
  name: string;
  kind?: string;
  planned?: boolean;
  createdAt: number;
  adoptedAt: number;
  placement?: string;
  placementTarget?: string;
  online: boolean;
  lastSeen?: number;
  version?: string;
  os?: string;
  containersCadence: string;
  filesCadence: string;
  lastBackup?: number;
  failures: number;
  anomalies: number;
}

export const ROUTES = [
  "GET /api/status",
  "GET /api/progress",
  "GET /api/runs",
  "GET /api/anomalies/summary",
  "GET /api/containers",
  "GET /api/containers/{name}",
  "GET /api/containers/{name}/mounts",
  "GET /api/containers/{name}/snapshots",
  "PATCH /api/containers/{name}",
  "POST /api/containers/{name}/backup",
  "POST /api/containers/{name}/restore",
  "GET /api/files",
  "GET /api/files/sets/{id}/snapshots",
  "POST /api/files/sets",
  "PATCH /api/files/sets/{id}",
  "POST /api/files/sets/{id}/backup",
  "POST /api/files/sets/{id}/restore",
  "POST /api/backup/cancel",
  "GET /api/browse",
];

export const NODES: StagedNode[] = [
  {
    id: "7c1f0e2a9b3d4c5e6f708192a3b4c5d6",
    name: "vps-falkenstein",
    createdAt: NOW - 30 * DAY,
    adoptedAt: NOW - 30 * DAY + 300,
    placement: "receiver",
    placementTarget: "https://backup.tower.example.org",
    online: true,
    version: "v10.5.0",
    os: "Debian 12",
    containersCadence: "daily 02:00",
    filesCadence: "weekly sun 04:00",
    lastBackup: NOW - 7 * HOUR,
    failures: 0,
    anomalies: 1,
  },
  {
    id: "2b4d6f8a0c1e3a5b7c9d0e1f2a3b4c5d",
    name: "Hetzner Nürnberg Nextcloud Produktivsystem",
    createdAt: NOW - 12 * DAY,
    adoptedAt: NOW - 12 * DAY + 600,
    placement: "location",
    placementTarget: "Wasabi Frankfurt",
    online: false,
    lastSeen: NOW - 5 * HOUR,
    version: "v10.4.2",
    os: "Ubuntu 22.04",
    containersCadence: "daily 03:00",
    filesCadence: "off",
    lastBackup: NOW - 29 * HOUR,
    failures: 2,
    anomalies: 0,
  },
  {
    id: "9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b",
    name: "pi-garage",
    createdAt: NOW - HOUR,
    adoptedAt: 0,
    online: false,
    containersCadence: "",
    filesCadence: "",
    failures: 0,
    anomalies: 0,
  },
];

export const NODE = NODES[0];

/** The phrase of the staged server, which every new instance joins with. */
export const PHRASE = "orbit velvet canyon timber lemon harvest river embark pilot meadow copper anchor";

/** The instance that joins with the phrase, by the kind the window asked for. */
export const JOINER: Record<string, StagedNode> = {
  server: {
    id: "4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d",
    name: "vps-helsinki",
    kind: "server",
    planned: false,
    createdAt: NOW,
    adoptedAt: NOW,
    online: true,
    version: "v10.8.0",
    os: "Debian 12",
    containersCadence: "daily 03:00",
    filesCadence: "daily 03:00",
    failures: 0,
    anomalies: 0,
  },
  computer: {
    id: "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0",
    name: "Familien-PC",
    kind: "computer",
    planned: false,
    createdAt: NOW,
    adoptedAt: NOW,
    online: true,
    version: "v10.8.0",
    os: "Windows 11",
    containersCadence: "",
    filesCadence: "daily 12:30",
    failures: 0,
    anomalies: 0,
  },
};

// The nodes other staging adds to the list, such as the computers of
// computers.ts, per page.
const extra = new WeakMap<Page, () => StagedNode[]>();

/** addStagedNodes puts more nodes into the list stageNodes answers. */
export function addStagedNodes(page: Page, nodes: () => StagedNode[]): void {
  extra.set(page, nodes);
}

const container = (name: string, image: string, lastBackup: number | null, over: { stack?: string; includeInSchedule?: boolean; self?: boolean } = {}) => ({
  name,
  image,
  state: "running",
  status: "Up 3 days",
  ip: "172.18.0.4",
  installed: true,
  includeInSchedule: true,
  lastBackup,
  stack: "",
  self: false,
  ...over,
});

export const NODE_CONTAINERS = [
  container("nextcloud", "nextcloud:29-apache", NOW - 7 * HOUR, { stack: "cloud" }),
  container("nextcloud-db", "postgres:16", NOW - 7 * HOUR, { stack: "cloud" }),
  container("caddy", "caddy:2", NOW - 31 * HOUR),
  container("uptime-kuma", "louislam/uptime-kuma:1", null, { includeInSchedule: false }),
  container("bombvault-node", "junkerderprovinz/bombvault:latest", null, { self: true }),
];

export const NODE_FILE_SETS = [
  {
    id: "f0e1d2c3b4a5968778695a4b3c2d1e0f",
    name: "Website uploads",
    path: "srv/www/uploads",
    excludes: [],
    enabled: true,
    lastBackup: NOW - 8 * HOUR,
    pathExists: true,
    effectiveSchedule: { kind: "domain", spec: "" },
  },
];

// The folders under the node's mount, for its folder picker.
const NODE_FOLDERS: Record<string, string[]> = {
  "": ["bombvault-node", "srv"],
  srv: ["appdata", "photos", "www"],
  "srv/www": ["uploads"],
};

const SNAPSHOTS = Array.from({ length: 5 }, (_, i) => ({
  id: `${(0x5a3c91e0 + i * 977).toString(16)}d2b4f6a8c0e1f3a5b7c9d0e2f4a6b8`,
  time: iso(NOW - (7 + 24 * i) * HOUR),
  paths: ["/host/user/appdata/nextcloud"],
  tags: [],
  hostname: "bombvault-node",
}));

const LOCATIONS = [
  {
    id: "loc-wasabi",
    name: "Wasabi Frankfurt",
    provider: "wasabi",
    repo: "s3:https://s3.eu-central-2.wasabisys.com/tower-offsite",
    credsRef: "cred-main",
    storageClass: "",
    connections: 0,
    immutable: false,
    createdAt: NOW - 90 * DAY,
    domains: ["containers"],
    retention: {},
    compression: "auto",
    limitUpload: 0,
    limitDownload: 0,
    enabled: true,
    offPremises: true,
  },
];

const SIGN_INS = [
  { id: "cred-main", name: "Wasabi tower", s3KeyId: "AKIA1", s3Region: "eu-central-2", restUser: "", s3StorageClass: "", s3SecretSet: true, restPasswordSet: false, default: true },
  { id: "cred-node", name: "Wasabi nodes (no delete)", s3KeyId: "AKIA2", s3Region: "eu-central-2", restUser: "", s3StorageClass: "", s3SecretSet: true, restPasswordSet: false },
];

const RECEIVER = {
  containerName: "bombvault-rest-server",
  folder: "user/restic",
  hostPath: "/mnt/user/restic",
  port: 8000,
  user: "tower",
  host: "",
  url: "http://tower.home.arpa:8000",
  createdAt: NOW - 40 * DAY,
  present: true,
  check: "protected",
  checkDetail: "",
  checkedAt: NOW - HOUR,
  logins: [],
};

/** What the staged node calls received, for a spec to check. */
export interface NodeCalls {
  /** The kind each phrase request named, "" for one from the Pairing page. */
  shown: string[];
  /** The members of the group the page adopted as nodes. */
  adopted: string[];
  /** The nodes the page had a member of the group replace, set up anew. */
  replaced: { id: string; memberId: string }[];
  planned: { id: string; planned: boolean }[];
  restored: { path: string; body: unknown }[];
  placed: { id: string; body: unknown }[];
  addresses: unknown[];
  scheduled: { id: string; body: unknown }[];
  sets: { method: string; path: string; body: unknown }[];
}

const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, json: body });

/** memberOf is the id a staged node goes by in the group. */
const memberOf = (node: StagedNode) => `member-${node.id}`;

/** stageNodes answers every node route, on top of whatever else the page has staged. */
export async function stageNodes(page: Page, receiverNodeUrl = ""): Promise<NodeCalls> {
  const calls: NodeCalls = { shown: [], adopted: [], replaced: [], planned: [], restored: [], placed: [], addresses: [], scheduled: [], sets: [] };
  let joining: StagedNode | null = null;
  let looks = 0;
  const planned = new Map<string, boolean>();

  await page.route(
    (url) => url.pathname === "/api/group/phrase/show" || url.pathname === "/api/fortress/phrase/show",
    (route) => {
      const kind = (route.request().postDataJSON() as { for?: string } | null)?.for ?? "";
      calls.shown.push(kind);
      if (kind && !joining) joining = JOINER[kind];
      return json(route, { ok: true, phrase: PHRASE });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/nodes/candidates",
    (route) => {
      if (!joining || ++looks < 2) return json(route, { ok: true, candidates: [] });
      const memberId = memberOf(joining);
      const candidate = {
        memberId,
        name: joining.name,
        deployment: joining.kind === "computer" ? "desktop" : "container",
        state: calls.adopted.includes(memberId) ? "yours" : "open",
      };
      return json(route, { ok: true, candidates: [candidate] });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/nodes",
    (route) => {
      if (route.request().method() === "POST") {
        const { memberId } = route.request().postDataJSON() as { memberId: string };
        calls.adopted.push(memberId);
        return json(route, { ok: true, node: joining });
      }
      const nodes = [...NODES, ...(extra.get(page)?.() ?? [])];
      if (joining && calls.adopted.includes(memberOf(joining))) nodes.push(joining);
      return json(route, { ok: true, nodes: nodes.map((n) => (planned.has(n.id) ? { ...n, planned: planned.get(n.id) } : n)) });
    },
  );
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/replace$/.test(url.pathname),
    (route) => {
      const id = new URL(route.request().url()).pathname.split("/")[3];
      const { memberId } = route.request().postDataJSON() as { memberId: string };
      calls.replaced.push({ id, memberId });
      return json(route, { ok: true });
    },
  );
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/planned$/.test(url.pathname),
    (route) => {
      const id = new URL(route.request().url()).pathname.split("/")[3];
      const on = (route.request().postDataJSON() as { planned: boolean }).planned;
      calls.planned.push({ id, planned: on });
      planned.set(id, on);
      return json(route, { ok: true });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/nodes/routes",
    (route) => json(route, { ok: true, routes: ROUTES }),
  );
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/(placement|schedule)$/.test(url.pathname),
    (route) => {
      const [, , , id, what] = new URL(route.request().url()).pathname.split("/");
      if (what === "schedule") {
        calls.scheduled.push({ id, body: route.request().postDataJSON() });
        return json(route, { ok: true });
      }
      calls.placed.push({ id, body: route.request().postDataJSON() });
      return json(route, { ok: true, reach: [{ domain: "containers", reached: true }, { domain: "files", reached: true }], warning: "" });
    },
  );
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+$/.test(url.pathname) && url.pathname !== "/api/nodes/routes" && url.pathname !== "/api/nodes/candidates",
    (route) => json(route, { ok: true, told: true }),
  );
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/api\//.test(url.pathname),
    (route) => {
      const path = "/api/" + new URL(route.request().url()).pathname.split("/api/")[2];
      const method = route.request().method();
      if (method === "POST" && path.endsWith("/restore")) {
        calls.restored.push({ path, body: route.request().postDataJSON() });
        return json(route, { ok: true, started: true });
      }
      if (path.startsWith("/api/files/sets") && !path.endsWith("/backup")) {
        calls.sets.push({ method, path, body: route.request().postDataJSON() });
        return json(route, { ok: true, id: "c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9" });
      }
      if (method === "POST") return json(route, { ok: true, started: true });
      if (path === "/api/browse") {
        const at = new URL(route.request().url()).searchParams.get("path") ?? "";
        const names = NODE_FOLDERS[at] ?? [];
        return json(route, { ok: true, root: "/host/user", path: at, dirs: names.map((name) => ({ name, path: at ? `${at}/${name}` : name })), status: "ok", truncated: false });
      }
      if (path === "/api/containers") return json(route, { ok: true, containers: NODE_CONTAINERS });
      if (path === "/api/files") return json(route, { ok: true, fileSets: NODE_FILE_SETS });
      if (path.endsWith("/snapshots")) return json(route, { ok: true, snapshots: SNAPSHOTS });
      const name = decodeURIComponent(path.split("/")[3] ?? "");
      const found = NODE_CONTAINERS.find((c) => c.name === name);
      return found ? json(route, { ok: true, container: found, hostAnswered: true }) : json(route, { ok: false, error: "not found" }, 404);
    },
  );
  await page.route(
    (url) => url.pathname === "/api/receiver/node-address",
    (route) => {
      calls.addresses.push(route.request().postDataJSON());
      return json(route, { ok: true, nodeUrl: (route.request().postDataJSON() as { url: string }).url });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/receiver/server",
    (route) => json(route, { ok: true, server: { ...RECEIVER, nodeUrl: receiverNodeUrl, nodeCa: false }, defaultPort: 8000, hostMountRoot: "/host/user" }),
  );
  await page.route(
    (url) => url.pathname === "/api/offsite/destinations",
    (route) => json(route, { ok: true, destinations: LOCATIONS }),
  );
  await page.route(
    (url) => url.pathname === "/api/cloud/creds-sets",
    (route) => json(route, { ok: true, sets: SIGN_INS }),
  );
  return calls;
}
