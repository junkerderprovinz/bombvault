// Two computers next to the server nodes of nodes.ts: a Windows laptop that
// waits on battery and a Linux desktop that is up to date, each with the
// folders of its owner's profile. A computer added from the window joins with
// the phrase as nodes.ts stages it.
import type { Page, Route } from "@playwright/test";

import { addStagedNodes } from "./nodes";

const NOW = Math.floor(Date.now() / 1000);
const HOUR = 3600;
const DAY = 86400;
const iso = (at: number) => new Date(at * 1000).toISOString();

export const LAPTOP = {
  id: "c0a1b2c3d4e5f60718293a4b5c6d7e8f",
  name: "Arbeitslaptop",
  kind: "computer",
  planned: true,
  os: "Windows 11",
  waiting: "battery",
  createdAt: NOW - 20 * DAY,
  adoptedAt: NOW - 20 * DAY + 120,
  placement: "receiver",
  placementTarget: "https://backup.tower.example.org",
  online: true,
  version: "v10.8.0",
  containersCadence: "",
  filesCadence: "daily 12:30",
  lastBackup: NOW - 26 * HOUR,
  failures: 0,
  anomalies: 0,
};

export const DESKTOP = {
  id: "d1e2f3a4b5c6d7e8f9a0b1c2d3e4f5a6",
  name: "Werkstatt",
  kind: "computer",
  planned: true,
  os: "Ubuntu 24.04",
  createdAt: NOW - 45 * DAY,
  adoptedAt: NOW - 45 * DAY + 300,
  placement: "receiver",
  placementTarget: "https://backup.tower.example.org",
  online: true,
  version: "v10.8.0",
  containersCadence: "",
  filesCadence: "daily 19:00",
  lastBackup: NOW - 3 * HOUR,
  failures: 0,
  anomalies: 0,
};

export const COMPUTERS = [LAPTOP, DESKTOP];

/** The profile folders each computer backs up, as its folder sets. */
const SETS: Record<string, { id: string; name: string; path: string }[]> = {
  [LAPTOP.id]: [
    { id: "f1d0c5a0f1d0c5a0f1d0c5a0f1d0c5a0", name: "Documents", path: "C/Users/anna/Documents" },
    { id: "f1910700f1910700f1910700f1910700", name: "Pictures", path: "C/Users/anna/Pictures" },
    { id: "f1de5700f1de5700f1de5700f1de5700", name: "Desktop", path: "C/Users/anna/Desktop" },
  ],
  [DESKTOP.id]: [
    { id: "f2d0c5a0f2d0c5a0f2d0c5a0f2d0c5a0", name: "Documents", path: "Documents" },
    { id: "f2910700f2910700f2910700f2910700", name: "Pictures", path: "Pictures" },
    { id: "f2de5700f2de5700f2de5700f2de5700", name: "Desktop", path: "Desktop" },
  ],
};

/** Where each computer's folder picker starts and what it finds there. */
const ROOTS: Record<string, { root: string; dirs: Record<string, string[]> }> = {
  [LAPTOP.id]: {
    root: "/",
    dirs: { "": ["C", "D"], C: ["Users"], "C/Users": ["anna"], "C/Users/anna": ["Desktop", "Documents", "Downloads", "Pictures"] },
  },
  [DESKTOP.id]: { root: "/home/jonas", dirs: { "": ["Desktop", "Documents", "Downloads", "Pictures", "Projekte"] } },
};

const fileSet = (computer: typeof LAPTOP | typeof DESKTOP, set: { id: string; name: string; path: string }) => ({
  ...set,
  excludes: [],
  enabled: true,
  lastBackup: computer.lastBackup,
  pathExists: true,
  effectiveSchedule: { kind: "domain", spec: computer.filesCadence },
});

const SNAPSHOTS = (hostname: string) =>
  Array.from({ length: 5 }, (_, i) => ({
    id: `${(0x3c7d91a0 + i * 1543).toString(16)}e4f6a8b0c2d4e6f8a0b2c4d6e8f0a2`,
    time: iso(NOW - (3 + 24 * i) * HOUR),
    paths: [hostname === LAPTOP.name ? "/C/Users/anna/Documents" : "/home/jonas/Documents"],
    tags: [],
    hostname,
  }));

const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, json: body });

/** What the staged computers received, for a spec to check. */
export interface ComputerCalls {
  restored: { path: string; body: unknown }[];
  scheduled: { id: string; body: unknown }[];
}

/** stageComputers adds the two computers to the nodes stageNodes answers and
 *  answers their own routes. It goes after stageNodes, whose routes it covers.
 *  laptop changes what the laptop reports, its waiting reason for one. */
export async function stageComputers(page: Page, laptop: Partial<typeof LAPTOP> = {}): Promise<ComputerCalls> {
  const calls: ComputerCalls = { restored: [], scheduled: [] };
  addStagedNodes(page, () => [{ ...LAPTOP, ...laptop }, DESKTOP]);

  const computerIds = new Set(COMPUTERS.map((c) => c.id));
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/schedule$/.test(url.pathname) && computerIds.has(url.pathname.split("/")[3]),
    (route) => {
      calls.scheduled.push({ id: new URL(route.request().url()).pathname.split("/")[3], body: route.request().postDataJSON() });
      return json(route, { ok: true });
    },
  );

  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/api\//.test(url.pathname) && computerIds.has(url.pathname.split("/")[3]),
    (route) => {
      const url = new URL(route.request().url());
      const id = url.pathname.split("/")[3];
      const computer = id === LAPTOP.id ? LAPTOP : DESKTOP;
      const path = "/api/" + url.pathname.split("/api/")[2];
      const method = route.request().method();
      if (method === "POST" && path.endsWith("/restore")) {
        calls.restored.push({ path, body: route.request().postDataJSON() });
        return json(route, { ok: true, started: true, target: "" });
      }
      if (method === "POST") return json(route, { ok: true, started: true });
      if (path === "/api/files") return json(route, { ok: true, fileSets: SETS[id].map((s) => fileSet(computer, s)) });
      if (path.endsWith("/snapshots")) return json(route, { ok: true, snapshots: SNAPSHOTS(computer.name) });
      if (path === "/api/browse") {
        const at = url.searchParams.get("path") ?? "";
        const { root, dirs } = ROOTS[id];
        return json(route, { ok: true, root, path: at, dirs: (dirs[at] ?? []).map((name) => ({ name, path: at ? `${at}/${name}` : name })), status: "ok", truncated: false });
      }
      if (path === "/api/containers") return json(route, { ok: true, containers: [] });
      return json(route, { ok: false, error: "not found" }, 404);
    },
  );
  return calls;
}
