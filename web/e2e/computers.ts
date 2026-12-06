// Two computers next to the server nodes of nodes.ts: a Windows laptop that
// waits on battery and a Linux desktop that is up to date, each with the
// folders of its owner's profile. A computer added from the window gets a
// pairing code and pairs on the second look. The tray window of the laptop
// is staged here as well, from the built desk.html with its service answered.
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Page, Route } from "@playwright/test";

import { NODES } from "./nodes";

const NOW = Math.floor(Date.now() / 1000);
const MIN = 60;
const HOUR = 3600;
const DAY = 86400;
const iso = (at: number) => new Date(at * 1000).toISOString();

export const LAPTOP = {
  id: "c0a1b2c3d4e5f60718293a4b5c6d7e8f",
  name: "Arbeitslaptop",
  kind: "computer",
  os: "Windows 11",
  battery: true,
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
  os: "Ubuntu 24.04",
  battery: false,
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

export const PAIRING = "bvnode1.eyJob21lIjoidG93ZXIiLCJuYW1lIjoiQXJiZWl0c2xhcHRvcCIsInNhbXBsZSI6ImEgcGFpcmluZyBjb2RlIG9mIHRoZSBwcmV2aWV3In0";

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
  added: unknown[];
  restored: { path: string; body: unknown }[];
  scheduled: { id: string; body: unknown }[];
}

/** stageComputers adds the two computers to the nodes stageNodes answers and
 *  answers their own routes. It goes after stageNodes, whose routes it covers.
 *  laptop changes what the laptop reports, its waiting reason for one. */
export async function stageComputers(page: Page, laptop: Partial<typeof LAPTOP> = {}): Promise<ComputerCalls> {
  const calls: ComputerCalls = { added: [], restored: [], scheduled: [] };
  let added: Record<string, unknown> | null = null;
  let looks = 0;

  await page.route(
    (url) => url.pathname === "/api/nodes",
    (route) => {
      if (route.request().method() === "POST") {
        const body = route.request().postDataJSON() as { name: string; kind?: string };
        calls.added.push(body);
        added = {
          id: "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0",
          name: body.name,
          kind: body.kind ?? "server",
          createdAt: NOW,
          adoptedAt: 0,
          online: false,
          containersCadence: "daily 03:00",
          filesCadence: "daily 03:00",
          failures: 0,
          anomalies: 0,
        };
        const compose = { MODE: "node", APP_KEY: "9".repeat(64), NODE_HOME: "bvhome1.eyJpZCI6IjVhOWYyYzRlIn0", NODE_NAME: body.name };
        return json(route, { ok: true, node: added, compose, ...(body.kind === "computer" ? { pairing: PAIRING } : {}) });
      }
      const nodes: unknown[] = [...NODES, { ...LAPTOP, ...laptop }, DESKTOP];
      if (added) {
        looks++;
        nodes.push(looks > 1 ? { ...added, adoptedAt: NOW, online: true, version: "v10.8.0", os: "Windows 11" } : added);
      }
      return json(route, { ok: true, nodes });
    },
  );

  const computerIds = new Set(COMPUTERS.map((c) => c.id));
  await page.route(
    (url) => /^\/api\/nodes\/[^/]+\/(compose|schedule)$/.test(url.pathname) && computerIds.has(url.pathname.split("/")[3]),
    (route) => {
      const [, , , id, what] = new URL(route.request().url()).pathname.split("/");
      if (what === "schedule") {
        calls.scheduled.push({ id, body: route.request().postDataJSON() });
        return json(route, { ok: true });
      }
      return json(route, { ok: true, compose: { MODE: "node", APP_KEY: "9".repeat(64), NODE_HOME: "bvhome1.x", NODE_NAME: "" }, pairing: PAIRING });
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


/** The situations the tray shows, after the laptop's own. */
export type DeskSituation = "unpaired" | "battery" | "ok" | "paused";

/** What the staged service received from the tray. */
export interface DeskCalls {
  paired: string[];
  paused: string[];
  restored: { path: string; body: unknown }[];
}

const DESK_DIST = fileURLToPath(new URL("../dist-desk/", import.meta.url));
const DESK_FOLDERS = SETS[LAPTOP.id].map((s, i) => ({ id: s.id, name: s.name, path: `C:\\${s.path.slice(2).replaceAll("/", "\\")}`, lastBackup: NOW - 26 * HOUR - i * 40 }));

const DESK_FILES = [
  "Steuer/2025/Belege.pdf",
  "Steuer/2025/Erklaerung.pdf",
  "Vertraege/Mietvertrag.pdf",
  "Bewerbung/Lebenslauf.docx",
  "Haushaltsbuch.xlsx",
].flatMap((rel) => {
  const parts = rel.split("/");
  const dirs = parts.slice(0, -1).map((_, i) => ({ path: `/C/Users/anna/Documents/${parts.slice(0, i + 1).join("/")}`, type: "dir", size: 0 }));
  return [...dirs, { path: `/C/Users/anna/Documents/${rel}`, type: "file", size: 84_211 }];
});

/**
 * stageDesk serves the built tray window at /desk.html and answers the node
 * service behind it for the laptop. The situation it starts in is one of
 * DeskSituation; a pairing moves an unpaired laptop to its battery wait.
 */
export async function stageDesk(page: Page, situation: DeskSituation): Promise<DeskCalls> {
  const calls: DeskCalls = { paired: [], paused: [], restored: [] };
  let now: DeskSituation = situation;

  const state = () => {
    const base = { computer: { name: LAPTOP.name, os: LAPTOP.os }, nextAt: NOW + 5 * HOUR, folders: DESK_FOLDERS };
    if (now === "unpaired") return base;
    const paired = { ...base, home: { name: "tower", online: true }, lastBackup: { at: NOW - 26 * HOUR, ok: true } };
    if (now === "battery") return { ...paired, waiting: "battery", nextAt: NOW - 20 * MIN };
    if (now === "paused") return { ...paired, waiting: "paused", pausedUntil: 0 };
    return { ...paired, lastBackup: { at: NOW - 2 * HOUR, ok: true } };
  };

  // The tray's own build: the page, its script and style, its locales and fonts.
  await page.route(
    (url) => url.pathname === "/desk.html" || (url.pathname.startsWith("/assets/") && existsSync(DESK_DIST + url.pathname.slice(1))),
    (route) => {
      const file = new URL(route.request().url()).pathname.slice(1);
      const type = file.endsWith(".js") ? "text/javascript" : file.endsWith(".css") ? "text/css" : file.endsWith(".woff2") ? "font/woff2" : "text/html";
      return route.fulfill({ status: 200, contentType: type, body: readFileSync(DESK_DIST + file) });
    },
  );
  await page.route(
    (url) => url.pathname.startsWith("/api/desk/"),
    (route) => {
      const what = new URL(route.request().url()).pathname.slice("/api/desk/".length);
      if (what === "pair") {
        calls.paired.push((route.request().postDataJSON() as { code: string }).code);
        now = "battery";
        return json(route, { ok: true, state: state() });
      }
      if (what === "pause") {
        const how = (route.request().postDataJSON() as { pause: string }).pause;
        calls.paused.push(how);
        now = how === "off" ? "battery" : "paused";
        return json(route, { ok: true, state: state() });
      }
      return json(route, state());
    },
  );
  await page.route(
    (url) => /^\/api\/files\/sets\/[^/]+\/(snapshots|files|restore|restore-files)$/.test(url.pathname),
    (route) => {
      const path = new URL(route.request().url()).pathname;
      if (route.request().method() === "POST") {
        calls.restored.push({ path, body: route.request().postDataJSON() });
        return json(route, { ok: true, started: true, target: "" });
      }
      if (path.endsWith("/snapshots")) return json(route, { ok: true, snapshots: SNAPSHOTS(LAPTOP.name) });
      return json(route, { ok: true, files: DESK_FILES, root: "/C/Users/anna/Documents" });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/browse",
    (route) => {
      const at = new URL(route.request().url()).searchParams.get("path") ?? "";
      const { root, dirs } = ROOTS[LAPTOP.id];
      return json(route, { ok: true, root, path: at, dirs: (dirs[at] ?? []).map((name) => ({ name, path: at ? `${at}/${name}` : name })), status: "ok", truncated: false });
    },
  );
  return calls;
}
