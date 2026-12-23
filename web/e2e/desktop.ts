// The desktop app on Anna's Windows laptop: BombVault as an instance of its
// own that backs up three folders of her profile to a disk, the NAS and B2.
// It starts for the first time, runs alone, as a member of tower, or as a
// member tower plans, and joins or leaves tower with tower's twelve words.
import type { Page, Route } from "@playwright/test";

import { DESKTOP_DOMAINS, DESKTOP_LOCATIONS, FILES_DOCS, FILES_PHOTOS, NOTIFY, placementOptions, stageDemo } from "./demo";
import { fileSet, item } from "./entries";
import { PHRASE } from "./nodes";

const NOW = Math.floor(Date.now() / 1000);
const HOUR = 3600;
const GB = 1024 ** 3;

/** How the laptop runs: before its first start, on its own, joined to
 *  tower, or planned by tower. */
export type DesktopMode = "first" | "alone" | "member" | "planned";

export const FILES_DESKTOP = "de5c70de5c70de5c70de5c70de5c70de";

const FOLDERS = [
  { id: FILES_DOCS, name: "Documents", path: "C/Users/anna/Documents", bytes: 12.7 * GB },
  { id: FILES_PHOTOS, name: "Pictures", path: "C/Users/anna/Pictures", bytes: 84 * GB },
  { id: FILES_DESKTOP, name: "Desktop", path: "C/Users/anna/Desktop", bytes: 1.3 * GB },
];

const SCHEDULE = { kind: "domain", spec: "daily 12:30" };
const LAST = NOW - 2 * HOUR;

const ITEMS = FOLDERS.map((f) => item({ kind: "files", key: f.id, name: f.name, effectiveSchedule: SCHEDULE, lastBackup: LAST, sourceBytes: f.bytes, state: undefined, installed: undefined }));
const FILE_SETS = FOLDERS.map((f) => fileSet({ id: f.id, name: f.name, path: f.path, lastBackup: LAST, effectiveSchedule: SCHEDULE }));

const SETTINGS = {
  containersEnabled: false,
  vmsEnabled: false,
  flashEnabled: false,
  zfsEnabled: false,
  configEnabled: false,
  filesEnabled: true,
  anomalyEnabled: false,
  instanceName: "Arbeitslaptop",
  receiverEnabled: false,
  fleetEnabled: false,
  pullEnabled: false,
  everythingSchedule: "off",
  filesSchedule: "daily 12:30",
  restoreFolder: "C/Users/anna/Restored",
  copiesOn: true,
  copiesEveryDays: 1,
  copiesAt: "03:00",
  copiesKeep: 7,
  copiesFolder: "",
};

const TOWER = { id: "m-tower", name: "tower", version: "v10.4.2", os: "Unraid 7.2", direct: true, relay: true, address: "https://tower.home.arpa:3443" };

function group(mode: DesktopMode) {
  const alone = mode === "alone" || mode === "first";
  return {
    ok: true,
    active: !alone,
    instanceId: "self",
    name: "Arbeitslaptop",
    passwordSet: true,
    waiting: [],
    ownAddresses: [],
    members: alone ? [] : [TOWER],
    away: [],
    settling: false,
    relay: { mode: "project", url: "", projectUrl: "", connected: !alone, serve: false, fortress: false, serveClients: 0 },
    joinedAgo: alone ? 0 : 3 * 86400,
    memberSeen: !alone,
    createdHere: false,
    ...(mode === "planned" ? { plannedBy: "tower" } : {}),
  };
}

/** What the staged laptop received, for a spec to check. */
export interface DesktopCalls {
  joined: string[];
  left: number;
  /** How often the first start was put behind the laptop. */
  started: number;
}

const json = (route: Route, body: unknown) => route.fulfill({ json: body });

/** stageDesktop answers the app on the laptop in the mode given. */
export async function stageDesktop(page: Page, mode: DesktopMode = "alone", { theme = "dark", lang = "en" }: { theme?: "dark" | "light"; lang?: string } = {}): Promise<DesktopCalls> {
  const calls: DesktopCalls = { joined: [], left: 0, started: 0 };
  let now: DesktopMode = mode;
  await stageDemo(page, { theme, lang, items: ITEMS, locations: DESKTOP_LOCATIONS, settings: SETTINGS, domains: DESKTOP_DOMAINS, findings: [], runs: [] });

  await page.route(
    (url) => url.pathname === "/api/files",
    (route) => (route.request().method() === "GET" ? json(route, { ok: true, fileSets: FILE_SETS }) : route.fallback()),
  );
  await page.route("**/api/health", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ json: { ...(await res.json()), version: "v10.4.2", os: "Windows 11" } });
  });
  await page.route("**/api/settings", async (route) => {
    if (route.request().method() !== "GET") return route.fulfill({ json: { ok: true } });
    const res = await route.fetch();
    const body = await res.json();
    await route.fulfill({ json: { ...body, platform: "desktop", hostMountRoot: "", hostSourceRoot: "", settings: { ...body.settings, ...SETTINGS } } });
  });
  await page.route(
    (url) => url.pathname.startsWith("/api/files/"),
    (route) => (route.request().method() === "PATCH" ? json(route, { ok: true }) : route.fallback()),
  );
  // A computer has no Unraid to tell.
  await page.route(
    (url) => url.pathname === "/api/notify",
    (route) =>
      route.request().method() === "GET"
        ? json(route, { ok: true, notify: { ...NOTIFY, channels: NOTIFY.channels.filter((c) => c.kind !== "unraid") } })
        : route.fallback(),
  );
  // The folders' own home is the backup disk, where a server keeps its share.
  await page.route(
    (url) => url.pathname === "/api/placement/options",
    (route) => {
      const options = placementOptions(new URL(route.request().url()).searchParams.get("domain") ?? "");
      const homes = options.homes.map((home) => ({ ...home, location: home.location.replace("/mnt/user/backups/bombvault", "E:/BombVault") }));
      return json(route, { ok: true, options: { ...options, homes } });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/group",
    (route) => {
      if (route.request().method() === "DELETE") {
        calls.left++;
        now = "alone";
      }
      return json(route, group(now));
    },
  );
  await page.route(
    (url) => url.pathname === "/api/desktop/start",
    (route) => {
      if (route.request().method() === "POST") {
        calls.started++;
        if (now === "first") now = "alone";
        return json(route, { ok: true });
      }
      return json(route, { ok: true, done: now !== "first" });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/group/join",
    (route) => {
      const phrase = (route.request().postDataJSON() as { phrase: string }).phrase;
      calls.joined.push(phrase);
      if (phrase !== PHRASE) return json(route, { ok: false, reason: "checksum" });
      now = "member";
      // The server is a member only once the two let each other in.
      return json(route, { ...group(now), members: [] });
    },
  );
  return calls;
}
