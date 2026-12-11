// Anna's laptop as the desktop app sees its disks: the Windows disk it starts
// from, a data disk and a second SSD with Linux on LVM. Two image sets back
// up the Windows and the Linux disk. The same staging answers the rescue
// stick, which finds them again with tower's twelve words and the recovery
// code, from the kit file, a local disk, the NAS, a rest-server or S3.
import type { Page, Route } from "@playwright/test";

import { PHRASE } from "./nodes";

const NOW = Math.floor(Date.now() / 1000);

/** Drill is a check of a set on record, with how a start test went. */
type Drill = { at: number; ok: boolean; server?: string; outcome?: string; shot?: boolean };

/** SCREEN is the last screen of a start test: a small dark picture. */
const SCREEN = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAoCAIAAADBrGu+AAAAKElEQVR4nO3PQQ0AAAgEoOufzFi+LeCcgwYkADDUCoHHAQAAAAAArmuh3e8RAi7NfAAAAABJRU5ErkJggg==",
  "base64",
);
const HOUR = 3600;
const DAY = 86400;
const MB = 1024 ** 2;
const GB = 1024 ** 3;
const TB = 1000 ** 4;

export const RECOVERY_CODE = "R4TW8-KQ2MX-7HNPD-V9CJL";
export const SYSTEM_DISK = "nvme-S6Z1NJ0W123456";
export const DATA_DISK = "nvme-23184X800123";
export const LINUX_DISK = "nvme-2238E6C1A0F7";
export const NEW_DISK = "nvme-S7KHNJ0X998877";
export const STICK = "usb-0408A1B2C3";
export const SYSTEM_SET = "s1a7e0b5e7c0de01";
export const LINUX_SET = "11e0b5e7c0de0002";

const SYSTEM = {
  id: SYSTEM_DISK,
  model: "Samsung SSD 990 PRO 1TB",
  serial: "S6Z1NJ0W123456",
  bytes: 1 * TB,
  bus: "NVMe",
  system: true,
  os: "windows",
  partitions: [
    { id: "p1", role: "esp", fs: "FAT32", label: "EFI", bytes: 260 * MB, usedBytes: 34 * MB },
    { id: "p2", role: "msr", fs: "", bytes: 16 * MB },
    { id: "p3", role: "windows", fs: "NTFS", mount: "C:", label: "Windows", bytes: 1 * TB - 1.3 * GB, usedBytes: 312 * GB, bitlocker: true },
    { id: "p4", role: "recovery", fs: "NTFS", label: "Recovery", bytes: 1 * GB, usedBytes: 610 * MB },
  ],
};

const DATA = {
  id: DATA_DISK,
  model: "WD Blue SN580 2TB",
  serial: "23184X800123",
  bytes: 2 * TB,
  bus: "NVMe",
  partitions: [
    { id: "p1", role: "msr", fs: "", bytes: 16 * MB },
    { id: "p2", role: "data", fs: "NTFS", mount: "D:", label: "Daten", bytes: 2 * TB - 16 * MB, usedBytes: 640 * GB },
  ],
};

const LINUX = {
  id: LINUX_DISK,
  model: "Crucial P3 500GB",
  serial: "2238E6C1A0F7",
  bytes: 500 * 1000 ** 3,
  bus: "NVMe",
  os: "linux",
  partitions: [
    { id: "p1", role: "esp", fs: "FAT32", label: "EFI", bytes: 512 * MB, usedBytes: 61 * MB },
    { id: "p2", role: "linux-boot", fs: "ext4", mount: "/boot", bytes: 1 * GB, usedBytes: 280 * MB },
    { id: "p3", role: "linux-root", fs: "ext4", mount: "/", label: "Fedora", bytes: 457 * GB, usedBytes: 96 * GB, lvm: true },
    { id: "p4", role: "swap", fs: "swap", bytes: 8 * GB, lvm: true },
  ],
};

// A new, empty and bigger SSD in a USB case, the usual target when the old
// disk is to be replaced.
const NEW = { id: NEW_DISK, model: "Samsung SSD 990 EVO Plus 2TB", serial: "S7KHNJ0X998877", bytes: 2 * TB, bus: "USB", partitions: [] };

const STICK_DISK = { id: STICK, model: "SanDisk Ultra Fit 32GB", serial: "0408A1B2C3", bytes: 32 * 1000 ** 3, bus: "USB", removable: true, partitions: [] };

export const DISKS = [SYSTEM, DATA, LINUX];

const KEEP = [0, 0, 4, 6, 0];

const SETS = [
  {
    id: SYSTEM_SET,
    name: "Windows",
    disks: [SYSTEM_DISK],
    linuxMode: "files",
    schedule: "weekly Sun 13:00",
    keep: KEEP,
    target: "path:e0b4c1d2a3f49586",
    noTpm: true,
    lastImage: NOW - 2 * DAY - 3 * HOUR,
    lastOk: true,
    storedBytes: 341 * GB,
    imageCount: 9,
    drills: { image: { at: NOW - 2 * DAY, ok: true }, boot: { at: NOW - 9 * DAY, ok: true, server: "tower", outcome: "started", shot: true } as Drill },
  },
  {
    id: LINUX_SET,
    name: "Fedora",
    disks: [LINUX_DISK],
    linuxMode: "files",
    schedule: "weekly Wed 19:00",
    keep: KEEP,
    target: "target:t-nas-files",
    noTpm: false,
    lastImage: NOW - 4 * DAY,
    lastOk: true,
    storedBytes: 88 * GB,
    imageCount: 5,
    drills: { image: { at: 0, ok: false }, boot: { at: 0, ok: false } },
  },
];

function images(set: (typeof SETS)[number]) {
  const disk = set.id === SYSTEM_SET ? SYSTEM : LINUX;
  const ages = set.id === SYSTEM_SET ? [2, 9, 16, 23, 30, 61, 92, 122, 153] : [4, 11, 18, 25, 32];
  return ages.map((d, i) => ({
    id: `${set.id.slice(0, 8)}${String(i).padStart(8, "0")}`,
    setId: set.id,
    at: NOW - d * DAY - 3 * HOUR,
    addedBytes: i === ages.length - 1 ? set.storedBytes * 0.8 : (3.1 + (i % 3) * 1.7) * GB,
    disks: [disk],
    system: set.id === SYSTEM_SET ? "Windows 11 Pro 24H2" : "Fedora 43",
  }));
}

const FILES = [
  "C: Windows/Users/anna/Documents/Steuer/2025/Belege.pdf",
  "C: Windows/Users/anna/Documents/Steuer/2025/Erklaerung.pdf",
  "C: Windows/Users/anna/Documents/Vertraege/Mietvertrag.pdf",
  "C: Windows/Users/anna/Desktop/Notizen.txt",
  "C: Windows/Users/anna/Pictures/2026/Urlaub Gardasee/IMG_2041.jpg",
  "C: Windows/Users/anna/Pictures/2026/Urlaub Gardasee/IMG_2042.jpg",
  "C: Windows/Users/anna/AppData/Roaming/Thunderbird/profiles.ini",
  "C: Windows/Program Files/Steuerprogramm/Steuer.exe",
  "C: Windows/Windows/System32/drivers/etc/hosts",
  "Recovery/Recovery/WindowsRE/Winre.wim",
  "EFI/EFI/Microsoft/Boot/bootmgfw.efi",
  "EFI/EFI/Microsoft/Boot/BCD",
];

// FILES_PAGE is small so the folders of the mock image come in pages too.
const FILES_PAGE = 3;

function fileList() {
  const out: { path: string; type: "dir" | "file"; size?: number }[] = [];
  const dirs = new Set<string>();
  for (const f of FILES) {
    const parts = f.split("/");
    for (let i = 1; i < parts.length; i++) {
      const d = "/" + parts.slice(0, i).join("/");
      if (!dirs.has(d)) {
        dirs.add(d);
        out.push({ path: d, type: "dir" });
      }
    }
    out.push({ path: "/" + f, type: "file", size: 240_000 + f.length * 1000 });
  }
  return out;
}

function step(partition: Record<string, unknown>, start: number, bytes: number, action: string) {
  const used = (partition.usedBytes as number | undefined) ?? (partition.bytes as number);
  return { partition, start, bytes, action, writeBytes: used };
}

function plan(ask: { image: string; source: string; target: string; grow: boolean; quick: boolean }) {
  const set = SETS.find((s) => images(s).some((i) => i.id === ask.image)) ?? SETS[0];
  const image = images(set).find((i) => i.id === ask.image) ?? images(set)[0];
  const source = image.disks[0];
  const target = [...DISKS, NEW].find((d) => d.id === ask.target) ?? NEW;
  const extra = ask.grow ? target.bytes - source.bytes : 0;
  const system = source.partitions.findIndex((q) => q.role === "windows" || q.role === "linux-root");
  let at = 1 * MB;
  const steps = source.partitions.map((p, i) => {
    const grows = extra > 0 && i === system;
    const moves = extra > 0 && i > system;
    const s = step(p, at, p.bytes + (grows ? extra : 0), grows ? "grow" : moves ? "move" : "write");
    at += s.bytes;
    return s;
  });
  const writeBytes = steps.reduce((n, s) => n + s.writeBytes, 0);
  const same = target.id === source.id;
  const quickBytes = same ? 6.4 * GB : undefined;
  const written = quickBytes !== undefined && ask.quick ? quickBytes : writeBytes;
  return { image, source, target, steps, writeBytes, quickBytes, minutes: Math.max(2, Math.round(written / (420 * MB) / 60)) };
}

type Part = { id: string; role: string; mount?: string; label?: string; bytes: number; usedBytes?: number; bitlocker?: boolean };

// The service refuses the partition the running system starts from and
// every other partition of the disk the system runs from.
function partitionRefusal(disk: { id: string; system?: boolean }, p: Part, need: number): string | undefined {
  if (p.mount === "/" || p.mount === "C:" || (disk.system && (p.role === "windows" || p.role === "linux-root"))) return "partition-system";
  if (disk.system) return "partition-in-use";
  if (p.bytes < need) return "partition-too-small";
  return undefined;
}

function imagePartition(ask: { image: string; partition: string }) {
  const set = SETS.find((s) => images(s).some((i) => i.id === ask.image)) ?? SETS[0];
  const image = images(set).find((i) => i.id === ask.image) ?? images(set)[0];
  const source = image.disks[0];
  return { image, source, part: (source.partitions as Part[]).find((p) => p.id === ask.partition) ?? source.partitions[0] };
}

function partitionPlan(ask: { image: string; partition: string; target: string; onto: string }) {
  const { image, source, part } = imagePartition(ask);
  const target = [...DISKS, NEW].find((d) => d.id === ask.target) ?? DATA;
  const onto = (target.partitions as Part[]).find((p) => p.id === ask.onto) ?? target.partitions[0];
  const s = step(part, 0, onto.bytes, onto.bytes > part.bytes ? "grow" : "write");
  return { image, source, target, onto, steps: [s], writeBytes: s.writeBytes, minutes: Math.max(2, Math.round(s.writeBytes / (420 * MB) / 60)) };
}

/** What the staged laptop received, for a spec to check. */
export interface DiskCalls {
  saved: Record<string, unknown>[];
  started: { typed: string; target: string; quick: boolean; noTpm: boolean }[];
  partitions: { typed: string; partition: string; target: string; onto: string }[];
  drills: string[];
  extracted: { paths: string[]; target: string }[];
  written: string[];
  found: { way: string; fields: Record<string, string> }[];
  imagerInstalls: number;
  opened: { computer: string; ask: boolean }[];
  power: boolean[];
}

const json = (route: Route, body: unknown) => route.fulfill({ json: body });
const posted = (route: Route) => (route.request().postDataJSON() ?? {}) as Record<string, string>;

/**
 * stageDisks answers the disk routes of the desktop app and of the rescue
 * stick. Each poll of a running job moves it on by `pace`, so a spec can
 * watch a restore end in a few polls and a preview in about half a minute.
 */
export async function stageDisks(
  page: Page,
  { pace = 0.04, oldStick = true, bootWhy, imager = "ready", installs = [] }: { pace?: number; oldStick?: boolean; bootWhy?: string; imager?: string; installs?: object[] } = {},
): Promise<DiskCalls> {
  const calls: DiskCalls = { saved: [], started: [], partitions: [], drills: [], extracted: [], written: [], found: [], imagerInstalls: 0, opened: [], power: [] };
  const sets = SETS.map((s) => ({ ...s }));
  let job: { id: string; phase: string; done: number; totalBytes: number; bitlocker: boolean; noTpm: boolean; unfilled?: { name: string; why: string }[]; partition?: string } | null = null;
  let media = { downloaded: false };
  let rescue: { phase: string; done: number } | null = null;
  let grown = false;
  // A start test runs for one look at it, then it is over.
  const booting = new Set<string>();
  let network = { connected: true, via: "cable", address: "192.168.10.57", wifi: [{ ssid: "Zuhause", strength: 0.9, locked: true }, { ssid: "Nachbar-5G", strength: 0.4, locked: true }] };

  const at = (path: string) => (url: URL) => url.pathname === path;
  const under = (path: string) => (url: URL) => url.pathname.startsWith(path);

  // The helper setup answers with installs in turn, then sets the helper up.
  await page.route(at("/api/disks/imager"), (route) => json(route, { ok: true, state: imager, os: "windows" }));
  await page.route(at("/api/disks/imager/install"), (route) => {
    calls.imagerInstalls++;
    const answer = installs.shift() ?? { ok: true, state: "ready" };
    if ((answer as { ok?: boolean }).ok) imager = "ready";
    return json(route, answer);
  });
  await page.route(at("/api/disks"), (route) => json(route, { ok: true, disks: [...DISKS, NEW] }));
  await page.route(at("/api/rescue/disks"), (route) => json(route, { ok: true, disks: [{ ...SYSTEM, system: false }, DATA, LINUX, { ...STICK_DISK, system: true }] }));
  await page.route(at("/api/disks/sets"), (route) => {
    if (route.request().method() === "POST") {
      const body = { ...posted(route), id: `s${sets.length + 1}`.padEnd(16, "0"), lastImage: 0, lastOk: false, storedBytes: 0, imageCount: 0, drills: { image: { at: 0, ok: false }, boot: { at: 0, ok: false } } };
      calls.saved.push(body);
      sets.push(body as never);
      return json(route, { ok: true, set: body });
    }
    return json(route, { ok: true, sets });
  });
  await page.route(under("/api/disks/sets/"), (route) => {
    const url = new URL(route.request().url());
    const [, , , , id, verb] = url.pathname.split("/");
    const set = sets.find((s) => s.id === id);
    if (!set) return json(route, { ok: false, reason: "unknown" });
    if (verb === "drill" && route.request().method() === "GET") {
      if (url.pathname.endsWith("/screen")) return route.fulfill({ contentType: "image/png", body: SCREEN });
      const running = booting.delete(set.id);
      if (!running && calls.drills.includes("boot")) set.drills = { ...set.drills, boot: { at: NOW, ok: true, server: "tower", outcome: "started", shot: true } };
      return json(route, { ok: true, boot: { running, drill: set.drills.boot, ...(bootWhy ? { why: bootWhy } : { where: "server" }) } });
    }
    if (verb === "drill") {
      const kind = posted(route).kind;
      if (kind === "boot") {
        calls.drills.push(kind);
        booting.add(set.id);
        return json(route, { ok: true, running: true });
      }
      calls.drills.push(kind);
      const drill = kind === "boot" ? { at: NOW, ok: true, server: "tower" } : { at: NOW, ok: true, found: { sample: 32, fileTables: 1, registry: true, boot: true } };
      set.drills = { ...set.drills, [kind]: drill };
      return json(route, { ok: true, drill });
    }
    if (verb === "backup") return json(route, { ok: true });
    const body = posted(route);
    calls.saved.push(body);
    Object.assign(set, body);
    return json(route, { ok: true, set });
  });
  await page.route(at("/api/disks/images"), (route) => {
    const set = sets.find((s) => s.id === new URL(route.request().url()).searchParams.get("set"));
    return json(route, { ok: true, images: set ? images(set) : [] });
  });
  await page.route(under("/api/disks/images/"), (route) => {
    if (route.request().url().endsWith("/extract")) {
      const body = route.request().postDataJSON() as { paths: string[]; target: string };
      calls.extracted.push(body);
      return json(route, { ok: true, count: body.paths.length });
    }
    const q = new URL(route.request().url()).searchParams;
    const folder = q.get("path") ?? "";
    const inFolder = fileList().filter((f) => f.path.slice(0, f.path.lastIndexOf("/")) === folder);
    const from = inFolder.findIndex((f) => f.path.endsWith("/" + (q.get("after") ?? "")));
    const page = inFolder.slice(q.get("after") ? from + 1 : 0).slice(0, FILES_PAGE);
    const more = inFolder.length > (q.get("after") ? from + 1 : 0) + page.length;
    return json(route, { ok: true, files: page, next: more ? page[page.length - 1].path.split("/").pop() : "" });
  });
  await page.route(at("/api/disks/restore/plan"), (route) => json(route, { ok: true, plan: plan(route.request().postDataJSON()) }));
  await page.route(at("/api/disks/restore"), (route) => {
    const ask = route.request().postDataJSON() as { typed: string; image: string; source: string; target: string; grow: boolean; quick: boolean; noTpm: boolean };
    calls.started.push({ typed: ask.typed, target: ask.target, quick: ask.quick, noTpm: ask.noTpm });
    const p = plan(ask);
    if (ask.typed.trim() !== p.target.model) return json(route, { ok: false, reason: "name" });
    const total = ask.quick && p.quickBytes ? p.quickBytes : p.writeBytes;
    grown = ask.grow && p.steps.some((x) => x.action === "grow");
    job = { id: "r1", phase: "write", done: 0, totalBytes: total, bitlocker: p.source.partitions.some((x) => "bitlocker" in x && x.bitlocker), noTpm: ask.noTpm };
    return json(route, { ok: true, job: { ...job, writtenBytes: 0, leftSeconds: 0 } });
  });
  await page.route(at("/api/disks/restore/partition/targets"), (route) => {
    const { part } = imagePartition(route.request().postDataJSON());
    const targets = [...DISKS, NEW].map((d) => ({
      disk: d.id,
      partitions: (d.partitions as Part[]).map((p) => ({ id: p.id, refusal: partitionRefusal(d, p, part.bytes) })),
    }));
    return json(route, { ok: true, targets });
  });
  await page.route(at("/api/disks/restore/partition/plan"), (route) => json(route, { ok: true, plan: partitionPlan(route.request().postDataJSON()) }));
  await page.route(at("/api/disks/restore/partition"), (route) => {
    const ask = route.request().postDataJSON() as { typed: string; image: string; source: string; partition: string; target: string; onto: string };
    calls.partitions.push({ typed: ask.typed, partition: ask.partition, target: ask.target, onto: ask.onto });
    const p = partitionPlan(ask);
    if (ask.typed.trim() !== p.target.model) return json(route, { ok: false, reason: "typed-name" });
    const [s] = p.steps;
    grown = s.action === "grow";
    const part = s.partition as Part;
    job = { id: "r1", phase: "write", done: 0, totalBytes: p.writeBytes, bitlocker: !!part.bitlocker, noTpm: false, partition: [part.mount, part.label].filter(Boolean).join(" ") };
    return json(route, { ok: true, job: { ...job, writtenBytes: 0, leftSeconds: 0 } });
  });
  await page.route(under("/api/disks/restore/r"), (route) => {
    if (!job) return json(route, { ok: false });
    if (job.phase === "write") {
      job.done = Math.min(1, job.done + pace);
      // A partition restore leaves the start of the disk alone, so it has no boot phase.
      if (job.done >= 1 && job.partition) job = { ...job, phase: "done", done: 1, unfilled: grown ? [{ name: job.partition, why: "not-here" }] : undefined };
      else if (job.done >= 1) job = { ...job, phase: "boot", done: 0 };
    } else if (job.phase === "boot") {
      job.done = Math.min(1, job.done + pace * 4);
      if (job.done >= 1) job = { ...job, phase: "done", done: 1, unfilled: grown ? [{ name: "C: Windows", why: "not-here" }] : undefined };
    }
    const written = job.phase === "write" ? job.totalBytes * job.done : job.totalBytes;
    return json(route, { ok: true, job: { ...job, writtenBytes: written, leftSeconds: job.phase === "write" ? Math.round((1 - job.done) / pace) * 25 : 0 } });
  });

  await page.route(at("/api/disks/rescue-media"), (route) =>
    json(route, {
      ok: true,
      media: {
        version: "10.8.0",
        isoBytes: 846 * MB,
        downloaded: media.downloaded,
        sha256: "9f2c4e7a1b0d3c58e6f7a9b2c4d1e0f3a5b7c9d2e4f6a8b0c1d3e5f7a9b2c4d6",
        sticks: [{ id: STICK, model: STICK_DISK.model, bytes: STICK_DISK.bytes, where: "F:", ...(oldStick ? { version: "10.7.15" } : {}) }],
      },
    }),
  );
  await page.route(at("/api/disks/rescue-media/download"), (route) => {
    rescue = { phase: "download", done: 0 };
    return json(route, { ok: true, job: rescue });
  });
  await page.route(at("/api/disks/rescue-media/write"), (route) => {
    calls.written.push(posted(route).stick);
    rescue = { phase: "write", done: 0 };
    return json(route, { ok: true, job: rescue });
  });
  await page.route(at("/api/disks/rescue-media/save"), (route) => json(route, { ok: true, path: String.raw`C:\Users\anna\Downloads\bombvault-rescue-10.8.0-amd64.iso` }));
  await page.route(at("/api/disks/rescue-media/job"), (route) => {
    if (rescue) {
      rescue.done = Math.min(1, rescue.done + pace * 2);
      if (rescue.done >= 1) {
        const next: Record<string, string> = { download: "check", check: "done", write: "verify", verify: "done" };
        rescue = { phase: next[rescue.phase] ?? "done", done: next[rescue.phase] === "done" ? 1 : 0 };
        if (rescue.phase === "done") media = { downloaded: true };
      }
    }
    return json(route, { ok: true, job: rescue });
  });

  await page.route(at("/api/rescue/network"), (route) => json(route, { ok: true, network }));
  await page.route(at("/api/rescue/wifi"), (route) => {
    network = { ...network, connected: true, via: posted(route).ssid };
    return json(route, { ok: true, network });
  });
  await page.route(at("/api/rescue/lan"), (route) => json(route, { ok: true, address: "https://192.168.10.57:3443", pin: "482913" }));
  await page.route(at("/api/rescue/status"), (route) => json(route, { ok: true, version: "10.8.0", lan: false }));
  await page.route(at("/api/rescue/pin"), (route) => json(route, { ok: posted(route).pin === "482913" }));
  await page.route(at("/api/rescue/power"), (route) => {
    calls.power.push((route.request().postDataJSON() as { reboot: boolean }).reboot);
    return json(route, { ok: true });
  });
  const laptop = { id: "c-laptop", name: "Arbeitslaptop", os: "Windows 11", sets, images: sets.flatMap(images) };
  // The member that keeps the laptop's key allows the request on the second
  // question after it was asked.
  let asked = 0;
  await page.route(at("/api/rescue/find"), (route) => {
    const { way, ...fields } = posted(route);
    calls.found.push({ way, fields });
    if (way === "phrase" && fields.phrase !== PHRASE) return json(route, { ok: false, reason: "phrase", computers: [] });
    if (way === "phrase") {
      return json(route, {
        ok: true,
        computers: [
          { id: "c-laptop", name: "Arbeitslaptop", os: "", sets: [], images: [], locked: true, member: "Unraid im Keller" },
          { id: "c-tower", name: "Wohnzimmer-PC", os: "", sets: [], images: [], locked: true, member: "Unraid im Keller" },
        ],
      });
    }
    return json(route, { ok: true, computers: [laptop] });
  });
  await page.route(at("/api/rescue/open"), (route) => {
    const { computer, code, ask } = route.request().postDataJSON() as { computer: string; code: string; ask: boolean };
    calls.opened.push({ computer, ask });
    if (code.replace(/[^A-Z0-9]/gi, "").toUpperCase() !== RECOVERY_CODE.replaceAll("-", "")) {
      return json(route, { ok: false, reason: "code", release: "" });
    }
    if (ask) asked = 0;
    asked++;
    if (asked < 3) return json(route, { ok: true, release: "asked" });
    return json(route, { ok: true, release: "allowed", computer: laptop });
  });
  return calls;
}
