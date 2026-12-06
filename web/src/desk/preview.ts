// A stand-in for the BombVault service, so `npm run dev` can show the tray
// window in a browser. It answers the tray's requests in place of the service:
// it joins with any twelve words and shows the laptop waiting on battery.
// ?mode= picks how the laptop runs: first (the first start), alone, member or
// planned (a member its server plans). ?state= picks the situation: ok,
// running, failed, never, battery, metered, paused or unreachable. Both and a
// pause stay in localStorage, where a preview of the app can read them too.
import type { FileEntry, Snapshot } from "../lib/api";
import type { DeskState, PauseFor } from "./api";

const MODE = "bv-desk-preview-mode";
const SITUATION = "bv-desk-preview-state";
const PAUSE = "bv-desk-preview-pause";
const MIN = 60;
const HOUR = 3600;
const DAY = 86400;

const FOLDERS = [
  { id: "d0c5", name: "Documents", path: "C:\\Users\\anna\\Documents", dir: "/C/Users/anna/Documents" },
  { id: "9107", name: "Pictures", path: "C:\\Users\\anna\\Pictures", dir: "/C/Users/anna/Pictures" },
  { id: "de57", name: "Desktop", path: "C:\\Users\\anna\\Desktop", dir: "/C/Users/anna/Desktop" },
];

const FILES: Record<string, string[]> = {
  d0c5: [
    "Steuer/2025/Belege.pdf",
    "Steuer/2025/Erklaerung.pdf",
    "Steuer/2024/Bescheid.pdf",
    "Vertraege/Mietvertrag.pdf",
    "Vertraege/Stromvertrag.pdf",
    "Bewerbung/Lebenslauf.docx",
    "Bewerbung/Anschreiben.docx",
    "Haushaltsbuch.xlsx",
    "Rezepte/Apfelstrudel.txt",
  ],
  9107: ["2026/Urlaub Gardasee/IMG_2041.jpg", "2026/Urlaub Gardasee/IMG_2042.jpg", "2026/Geburtstag Oma/IMG_1873.jpg", "2025/Weihnachten/IMG_0912.jpg", "Scans/Pass.png"],
  de57: ["Notizen.txt", "Praesentation Q4.pptx", "Screenshot 2026-12-01.png"],
};

// The folders of this computer for the folder picker, by path from its root.
const DIRS: Record<string, string[]> = {
  "": ["C", "D"],
  C: ["Users"],
  "C/Users": ["anna", "Public"],
  "C/Users/anna": ["Desktop", "Documents", "Downloads", "Pictures"],
  "C/Users/anna/Downloads": ["Wiederhergestellt"],
  D: ["Archiv"],
};

function situation(): string {
  const asked = new URLSearchParams(location.search).get("state");
  if (asked) {
    localStorage.setItem(SITUATION, asked);
    if (asked === "paused") localStorage.setItem(PAUSE, JSON.stringify({ until: Math.floor(Date.now() / 1000) + 45 * MIN }));
    else localStorage.removeItem(PAUSE);
  }
  return localStorage.getItem(SITUATION) ?? "battery";
}

function storedPause(): { until: number } | null {
  try {
    return JSON.parse(localStorage.getItem(PAUSE) ?? "null") as { until: number } | null;
  } catch {
    return null;
  }
}

export type PreviewMode = "first" | "alone" | "member" | "planned";

/** previewMode is how the previewed laptop runs, from ?mode= or as stored. */
export function previewMode(): PreviewMode {
  try {
    const url = new URL(location.href);
    const asked = url.searchParams.get("mode");
    if (asked) {
      localStorage.setItem(MODE, asked);
      // The setup and the join change the mode, which the address would undo.
      url.searchParams.delete("mode");
      history.replaceState(history.state, "", url);
    }
    return (localStorage.getItem(MODE) as PreviewMode | null) ?? "first";
  } catch {
    return "first";
  }
}

function setMode(mode: PreviewMode) {
  localStorage.setItem(MODE, mode);
}

function snapshots(): Snapshot[] {
  const now = Date.now();
  return Array.from({ length: 6 }, (_, i) => ({
    id: `${(0x7e2a91c0 + i * 4099).toString(16)}b3d5f7a9c1e3f5a7b9d1e3f5a7b9c1d3`,
    time: new Date(now - (2 * HOUR + i * DAY) * 1000).toISOString(),
    paths: ["/C/Users/anna"],
    tags: [],
    hostname: "Arbeitslaptop",
  }));
}

function files(id: string): FileEntry[] {
  const folder = FOLDERS.find((f) => f.id === id);
  if (!folder) return [];
  const out: FileEntry[] = [];
  const dirs = new Set<string>();
  for (const rel of FILES[id] ?? []) {
    const parts = rel.split("/");
    for (let i = 1; i < parts.length; i++) dirs.add(parts.slice(0, i).join("/"));
    out.push({ path: `${folder.dir}/${rel}`, type: "file", size: 120_000 + rel.length * 7_919 });
  }
  for (const d of dirs) out.push({ path: `${folder.dir}/${d}`, type: "dir", size: 0 });
  return out;
}

const SETUP = {
  folders: [
    { name: "Documents", path: "C:\\Users\\anna\\Documents", picked: true },
    { name: "Pictures", path: "C:\\Users\\anna\\Pictures", picked: true },
    { name: "Desktop", path: "C:\\Users\\anna\\Desktop", picked: true },
    { name: "Music", path: "C:\\Users\\anna\\Music", picked: false },
    { name: "Videos", path: "C:\\Users\\anna\\Videos", picked: false },
  ],
  targets: [
    { id: "disk-e", kind: "disk", name: "Backup-Platte (E:)", detail: "E:\\ · 1,8 TB frei" },
    { id: "share-nas", kind: "share", name: "NAS im Netzwerk", detail: "\\\\nas\\backup" },
  ],
  time: "12:30",
};

/** openApp shows the app's main window, which in a browser is the app in
 *  its desktop look in a tab of its own. */
function openApp() {
  localStorage.setItem("bv-preview-view", "desktop");
  window.open("/backups", "bombvault-app");
}

export function installPreview() {
  const now = () => Math.floor(Date.now() / 1000);
  const which = situation();
  let pause = storedPause();

  function state(): DeskState {
    const at = now();
    const mode = previewMode();
    const computer = { name: "Arbeitslaptop", os: "Windows 11" };
    if (mode === "first") return { computer, nextAt: 0, folders: [] };
    const reach = which !== "unreachable";
    const s: DeskState = {
      computer,
      mode: mode === "alone" ? "alone" : "member",
      nextAt: at + 5 * HOUR,
      folders: FOLDERS.map(({ id, name, path }, i) => ({ id, name, path, lastBackup: which === "never" ? 0 : at - 26 * HOUR - i * 40 })),
      lastBackup: which === "never" ? undefined : { at: at - 26 * HOUR, ok: which !== "failed" },
    };
    if (mode === "alone") s.target = { name: "Backup-Platte (E:)", online: reach };
    else s.home = { name: "tower", online: reach, plans: mode === "planned" };
    if (mode === "member") s.target = { name: "Backup-Platte (E:)", online: reach };
    if (pause) return { ...s, waiting: "paused", pausedUntil: pause.until };
    if (which === "ok") return { ...s, lastBackup: { at: at - 2 * HOUR, ok: true }, folders: s.folders.map((f) => ({ ...f, lastBackup: at - 2 * HOUR })) };
    if (which === "running") return { ...s, running: { startedAt: at - 4 * MIN, done: 0.42 } };
    if (which === "battery" || which === "metered" || which === "unreachable") return { ...s, waiting: which, nextAt: at - 20 * MIN };
    return s;
  }

  const answer = (body: unknown, status = 200) =>
    Promise.resolve(new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));

  const later = (reply: () => Promise<Response>) => new Promise<Response>((resolve) => window.setTimeout(() => resolve(reply()), 900));

  const real = window.fetch.bind(window);
  window.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(typeof input === "string" || input instanceof URL ? input : input.url, location.href);
    const method = (init?.method ?? "GET").toUpperCase();
    const path = url.pathname.replace(/^.*?\/api\//, "/api/");
    const body = () => JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;

    if (path === "/api/desk/state") return answer(state());
    if (path === "/api/desk/setup") return answer(SETUP);
    if (path === "/api/desk/alone") {
      setMode("alone");
      return later(() => answer({ ok: true, state: state() }));
    }
    if (path === "/api/desk/join") {
      setMode("member");
      return later(() => answer({ ok: true, state: state() }));
    }
    if (path === "/api/desk/open") {
      openApp();
      return answer({ ok: true });
    }
    if (path === "/api/desk/pause") {
      const how = body().pause as PauseFor;
      const tomorrow = new Date();
      tomorrow.setDate(tomorrow.getDate() + 1);
      tomorrow.setHours(7, 0, 0, 0);
      pause = how === "off" ? null : { until: how === "hour" ? now() + HOUR : how === "tomorrow" ? Math.floor(tomorrow.getTime() / 1000) : 0 };
      if (pause) localStorage.setItem(PAUSE, JSON.stringify(pause));
      else localStorage.removeItem(PAUSE);
      return answer({ ok: true, state: state() });
    }
    const set = path.match(/^\/api\/files\/sets\/([^/]+)\/(snapshots|files|restore|restore-files)$/);
    if (set) {
      const [, id, what] = set;
      if (what === "snapshots") return answer({ ok: true, snapshots: snapshots() });
      if (what === "files") return answer({ ok: true, files: files(id), root: FOLDERS.find((f) => f.id === id)?.dir ?? "" });
      if (method === "POST") return answer({ ok: true, started: true, target: "" });
    }
    if (path === "/api/browse") {
      const at = url.searchParams.get("path") ?? "";
      const names = DIRS[at] ?? [];
      return answer({ ok: true, root: "/", path: at, dirs: names.map((name) => ({ name, path: at ? `${at}/${name}` : name })), status: "ok", truncated: false });
    }
    if (path === "/api/browse/mkdir") return answer({ ok: true });
    return real(input, init);
  };
}
