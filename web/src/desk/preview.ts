// A stand-in for the node service, so `npm run dev` can show the tray window
// in a browser. It answers the tray's requests in place of the service: it
// pairs with any code that looks whole and shows the laptop waiting on battery.
// ?state= picks another situation: ok, running, failed, never, battery,
// metered, paused or unreachable. The pairing, the situation and a pause stay
// in localStorage, where a preview of home can read them too.
import type { FileEntry, Snapshot } from "../lib/api";
import type { DeskState, PauseFor } from "./api";

const PAIRED = "bv-desk-preview-paired";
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

function paired(): boolean {
  try {
    return localStorage.getItem(PAIRED) === "1";
  } catch {
    return false;
  }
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

export function installPreview() {
  const now = () => Math.floor(Date.now() / 1000);
  const which = situation();
  let pause = storedPause();

  function state(): DeskState {
    const at = now();
    const base: DeskState = {
      computer: { name: "Arbeitslaptop", os: "Windows 11" },
      nextAt: at + 5 * HOUR,
      folders: FOLDERS.map(({ id, name, path }, i) => ({ id, name, path, lastBackup: which === "never" ? 0 : at - 26 * HOUR - i * 40 })),
    };
    if (!paired()) return base;
    const home = { name: "tower", online: which !== "unreachable" };
    const last = { at: at - 26 * HOUR, ok: which !== "failed" };
    const s: DeskState = { ...base, home, lastBackup: which === "never" ? undefined : last };
    if (pause) return { ...s, waiting: "paused", pausedUntil: pause.until };
    if (which === "ok") return { ...s, lastBackup: { at: at - 2 * HOUR, ok: true }, folders: s.folders.map((f) => ({ ...f, lastBackup: at - 2 * HOUR })) };
    if (which === "running") return { ...s, running: { startedAt: at - 4 * MIN, done: 0.42 } };
    if (which === "battery" || which === "metered" || which === "unreachable") return { ...s, waiting: which, nextAt: at - 20 * MIN };
    return s;
  }

  const answer = (body: unknown, status = 200) =>
    Promise.resolve(new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));

  const real = window.fetch.bind(window);
  window.fetch = (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(typeof input === "string" || input instanceof URL ? input : input.url, location.href);
    const method = (init?.method ?? "GET").toUpperCase();
    const path = url.pathname.replace(/^.*?\/api\//, "/api/");
    const body = () => JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;

    if (path === "/api/desk/state") return answer(state());
    if (path === "/api/desk/pair") {
      const code = String(body().code ?? "");
      if (code.includes("used")) return answer({ ok: false, code: "pair-code-used" });
      return new Promise<Response>((resolve) =>
        window.setTimeout(() => {
          localStorage.setItem(PAIRED, "1");
          resolve(answer({ ok: true, state: state() }));
        }, 900),
      );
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
