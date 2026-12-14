// Whole disks as images: the disks of this computer, the image sets that back
// them up, a restore onto a disk, the rescue stick and what the stick finds.
// The service answers these routes; a restore is planned first and written
// only after the person confirmed it with a second click.
import { withinBase } from "./base";
import type { KeepCounts, KeepPreset } from "./keepPlan";

/** What a partition is for, which decides its colour in the bar and how a
 *  restore treats it. */
export type PartitionRole = "esp" | "msr" | "windows" | "recovery" | "data" | "linux-root" | "linux-boot" | "swap";

export interface DiskPartition {
  id: string;
  role: PartitionRole;
  /** The file system, such as NTFS, FAT32 or ext4; empty when it has none. */
  fs: string;
  /** The drive letter or mount point, such as C: or /home. */
  mount?: string;
  /** The volume's own name, such as Windows or Daten. */
  label?: string;
  bytes: number;
  /** Bytes in use, absent where the file system cannot tell. */
  usedBytes?: number;
  /** The volume is encrypted with BitLocker. */
  bitlocker?: boolean;
  /** The partition sits inside an LVM volume group. */
  lvm?: boolean;
}

export interface Disk {
  id: string;
  model: string;
  serial: string;
  bytes: number;
  bus: "NVMe" | "SATA" | "USB";
  /** The running system starts from this disk, so nothing is written to it. */
  system?: boolean;
  removable?: boolean;
  /** The system on it, for the Windows and Linux options. */
  os?: "windows" | "linux";
  partitions: DiskPartition[];
}

/** How a disk with Linux is imaged: its layout with the files of each file
 *  system, or every used block, which needs LVM for a consistent read. */
export type LinuxMode = "files" | "block";

export interface DiskDrill {
  /** Unix seconds of the last check, 0 for never. */
  at: number;
  ok: boolean;
  /** The server that ran a start test. */
  server?: string;
  /** What a passed check of an image read. */
  found?: DrillFound;
  /** What a failed check of an image found wrong, and where. */
  problem?: string;
  subject?: string;
  /** How a start test went, why it failed, and whether its last screen is kept. */
  outcome?: "started" | "loops" | "failed";
  reason?: string;
  shot?: boolean;
}

export interface DrillFound {
  /** Segments that matched their checksum. */
  sample: number;
  fileTables?: number;
  registry?: boolean;
  boot?: boolean;
  /** fstab entries of a Linux that name a file system of the image. */
  mounts?: number;
  kernel?: string;
  /** File systems kept as files that were listed, and files read back from them. */
  fileSets?: number;
  files?: number;
}

/** How the start test of a set stands: whether one runs, the last one on
 *  record, and why a test cannot run in this setup. */
export interface DiskBootState {
  running: boolean;
  drill: DiskDrill;
  why?: string;
  where?: "here" | "server";
}

export interface DiskSet {
  id: string;
  name: string;
  /** The disks it images, by their id. */
  disks: string[];
  linuxMode: LinuxMode;
  /** The schedule in the cadence grammar, such as "weekly Sun 13:00". */
  schedule: string;
  /** How many images it keeps, by the buckets of a storage location's rule. */
  keep: KeepCounts;
  /** The storage location it writes to. */
  target: string;
  /** Prepare a Windows restore to boot on a computer without TPM 2.0. */
  noTpm: boolean;
  /** Unix seconds of the newest image, 0 before the first. */
  lastImage: number;
  lastOk: boolean;
  /** What every image together takes at the storage location. */
  storedBytes: number;
  imageCount: number;
  drills: { image: DiskDrill; boot: DiskDrill };
}

/** One image of a set: the state of its disks at one moment. */
export interface DiskImage {
  id: string;
  setId: string;
  at: number;
  /** What this image added at the storage location. */
  addedBytes: number;
  disks: Disk[];
  /** The Windows it holds, such as "Windows 11 Pro 24H2". */
  system?: string;
  /** Its disks hold one Linux system between them, so they come back together. */
  together?: boolean;
}

/** What a restore does with one partition of the image. */
export interface PlanStep {
  partition: DiskPartition;
  /** Where it starts on the target, in bytes. */
  start: number;
  /** Its size on the target; bigger than the partition's own when it grows. */
  bytes: number;
  action: "write" | "grow" | "move";
  /** Bytes written to the target for it. */
  writeBytes: number;
}

export interface RestorePlan {
  image: DiskImage;
  source: Disk;
  target: Disk;
  steps: PlanStep[];
  writeBytes: number;
  /** Bytes a quick return writes, absent when the target is another disk. */
  quickBytes?: number;
  /** Minutes the restore takes, roughly. */
  minutes: number;
  /** The disk the image was taken from is connected too. */
  sourceAttached?: boolean;
  /** The passphrases an image that keeps its Linux volumes encrypted asks for. */
  secrets?: RestoreSecret[];
  /** The further disks of an image whose disks come back together. */
  others?: OtherDiskPlan[];
}

export interface OtherDiskPlan {
  source: Disk;
  target: Disk;
  steps: PlanStep[];
  writeBytes: number;
}

/** A passphrase a restore asks for: of a LUKS volume by its UUID, named by
 *  the folder it holds, or of an encrypted ZFS dataset by its name. */
export interface RestoreSecret {
  kind: "luks" | "zfs";
  id: string;
  name: string;
}

/** The choices a restore is planned from. */
export interface RestoreAsk {
  image: string;
  /** The disk of the image to restore, by its id. */
  source: string;
  target: string;
  /** Let the system partition fill a bigger disk. */
  grow: boolean;
  /** Write only the blocks that differ from the image. */
  quick: boolean;
  noTpm: boolean;
  /** Give the copy disk and partition IDs of its own, so it can stay next to its original. */
  newIds: boolean;
  /** The passphrase of each secret the plan asks for, by its id. */
  keys?: Record<string, string>;
  /** Where each further disk of the image goes, by disk id. */
  others?: DiskPair[];
}

export interface DiskPair {
  source: string;
  target: string;
}

/** The choices a restore of one partition of an image onto a partition of a
 *  disk is planned from. Partitions go by their ids, such as p2. */
export interface PartitionAsk {
  image: string;
  source: string;
  partition: string;
  target: string;
  onto: string;
}

/** Why a partition cannot take the partition of the image. */
export type PartitionRefusal = "partition-too-small" | "partition-system" | "partition-in-use";

/** A disk with whether each of its partitions can take the partition of the image. */
export interface PartitionTarget {
  disk: string;
  partitions: { id: string; refusal?: PartitionRefusal }[];
}

/** A restore plan with the one step of the partition and the partition of
 *  the target it goes onto. */
export interface PartitionPlan extends RestorePlan {
  onto: DiskPartition;
}

export type RestorePhase = "write" | "boot" | "backup" | "done" | "failed" | "cancelled";

export interface RestoreJob {
  id: string;
  phase: RestorePhase;
  /** How far the phase got, 0 to 1. */
  done: number;
  writtenBytes: number;
  totalBytes: number;
  /** Seconds the phase still needs, 0 when unknown. */
  leftSeconds: number;
  /** The Windows volume, C: on its next start, was encrypted with BitLocker and comes back without it. */
  bitlocker: boolean;
  noTpm: boolean;
  /** How readying Windows for its start went, absent where nothing readied it. */
  boot?: "prepared" | "original-attached" | "no-windows" | "failed";
  error?: string;
  /** The partitions the restore made bigger whose file system kept its old size. */
  unfilled?: { name: string; why: "not-here" | "unsafe" | "failed" }[];
  /** What to know about the restored system, by code, with the text in English for a code this version has no words for. */
  notes?: { code: string; text: string; args?: Record<string, string> }[];
}

export interface RescueStick {
  id: string;
  model: string;
  bytes: number;
  /** The drive letter or device, such as F: or /dev/sdc. */
  where: string;
  /** The rescue version already on it, absent for any other stick. */
  version?: string;
}

export interface RescueMedia {
  /** The rescue version this app needs, which is its own. */
  version: string;
  isoBytes: number;
  /** The ISO is downloaded and its signature and checksum matched. */
  downloaded: boolean;
  sha256: string;
  sticks: RescueStick[];
}

export interface RescueJob {
  phase: "download" | "check" | "write" | "verify" | "done" | "failed";
  done: number;
  error?: string;
  code?: "needsRoot";
}

/** A way the rescue stick reaches the backups. */
export type FindWay = "phrase" | "kit" | "local" | "smb" | "rest" | "s3";

export interface RescueNetwork {
  connected: boolean;
  /** "cable" or the name of the wireless network. */
  via: string;
  address: string;
  wifi: { ssid: string; strength: number; locked: boolean }[];
}

/** A computer whose images the stick found. */
export interface FoundComputer {
  id: string;
  name: string;
  os: string;
  sets: DiskSet[];
  images: DiskImage[];
  /** The twelve words found it, and its recovery code still has to open the
   *  key that member keeps. */
  locked?: boolean;
  member?: string;
}

export interface RescueFound {
  ok: boolean;
  /** Why nothing opened, such as "code" for a wrong recovery code. */
  reason?: string;
  computers: FoundComputer[];
}

/** An entry of an image's file tree. */
export interface ImageFile {
  path: string;
  type: "dir" | "file";
  size?: number;
}

/** IMAGE_KEEP_PRESETS are the counts behind Short, Balanced and Long for an
 *  image set. Images run weekly at most, so the rules start at weeks. */
export const IMAGE_KEEP_PRESETS: Readonly<Record<KeepPreset, KeepCounts>> = {
  short: [0, 0, 4, 0, 0],
  balanced: [0, 0, 4, 6, 0],
  long: [0, 0, 8, 12, 2],
};

/** roleOrder puts the partitions a person cares about first in a legend. */
export const ROLE_ORDER: PartitionRole[] = ["windows", "linux-root", "data", "linux-boot", "esp", "msr", "recovery", "swap"];

export function hasBitLocker(disk: Disk): boolean {
  return disk.partitions.some((p) => p.bitlocker);
}

export function hasLinux(disk: Disk): boolean {
  return disk.os === "linux" || disk.partitions.some((p) => p.role === "linux-root");
}

export function hasLvm(disk: Disk): boolean {
  return disk.partitions.some((p) => p.lvm);
}

/** fitsOn is whether every partition of the source fits on the target as it
 *  lies. A smaller disk needs a restore file by file instead. */
export function fitsOn(source: Disk, target: Disk): boolean {
  return target.bytes >= source.bytes;
}

/** nameToType is the name the service compares a restore with: the target's
 *  model, which names the disk the way its label and the firmware do. The
 *  wizard sends it itself once the person has confirmed with a second click. */
export function nameToType(disk: Disk): string {
  return disk.model;
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(withinBase(path), { ...init, headers: { "Content-Type": "application/json" } });
  const body = (await res.json().catch(() => null)) as T | null;
  if (body === null) throw new Error(`${res.status} ${res.statusText}`);
  return body;
}

const post = <T>(path: string, body: unknown) => call<T>(path, { method: "POST", body: JSON.stringify(body) });

/** GET /api/disks */
export const listDisks = () => call<{ ok: boolean; disks: Disk[]; reason?: string }>("/api/disks");

/** ImagerState is how the helper stands that reads whole disks with
 *  administrator rights: set up, missing, missing while this account is no
 *  administrator, or not needed on this system. */
export type ImagerState = "ready" | "missing" | "admins-only" | "unsupported";

/** GET /api/disks/imager */
export const getImager = () => call<{ ok: boolean; state: ImagerState; os: string }>("/api/disks/imager");

/** POST /api/disks/imager/install sets the helper up after the system's
 *  administrator prompt. reason is "refused", "failed" or "admins-only". */
export const installImager = () =>
  post<{ ok: boolean; state?: ImagerState; reason?: "refused" | "failed" | "admins-only"; error?: string }>("/api/disks/imager/install", {});

/** GET /api/disks/sets */
export const listDiskSets = () => call<{ ok: boolean; sets: DiskSet[] }>("/api/disks/sets");

/** POST /api/disks/sets creates a set, PUT /api/disks/sets/{id} changes one. */
export function saveDiskSet(set: DiskSet) {
  return set.id
    ? call<{ ok: boolean; set: DiskSet }>(`/api/disks/sets/${encodeURIComponent(set.id)}`, { method: "PUT", body: JSON.stringify(set) })
    : post<{ ok: boolean; set: DiskSet }>("/api/disks/sets", set);
}

/** POST /api/disks/sets/{id}/backup */
export const backUpDiskSet = (id: string) => post<{ ok: boolean }>(`/api/disks/sets/${encodeURIComponent(id)}/backup`, {});

/** POST /api/disks/sets/{id}/drill runs "image", the check of the newest image,
 *  or starts "boot", the start test in a virtual machine, which answers with
 *  running and ends later. */
export const drillDiskSet = (id: string, kind: "image" | "boot") =>
  post<{ ok: boolean; drill?: DiskDrill; running?: boolean; reason?: string }>(`/api/disks/sets/${encodeURIComponent(id)}/drill`, { kind });

/** GET /api/disks/sets/{id}/drill/boot */
export const getDiskBootDrill = (id: string) =>
  call<{ ok: boolean; boot?: DiskBootState; reason?: string }>(`/api/disks/sets/${encodeURIComponent(id)}/drill/boot`);

/** The last screen of a set's start test. at keeps a browser from showing an
 *  older screen it still holds. */
export const diskBootScreenUrl = (id: string, at: number) => withinBase(`/api/disks/sets/${encodeURIComponent(id)}/drill/boot/screen?at=${at}`);

/** GET /api/disks/images?set= */
export const listDiskImages = (set: string) => call<{ ok: boolean; images: DiskImage[]; error?: string }>(`/api/disks/images?set=${encodeURIComponent(set)}`);

/** GET /api/disks/images/{id}/files lists one folder of an image, or its
 *  volumes without a path. A big folder comes in pages: next names the entry
 *  the following page starts after. */
export function listImageFiles(id: string, path = "", after = "") {
  const q = new URLSearchParams();
  if (path) q.set("path", path);
  if (after) q.set("after", after);
  const query = q.size > 0 ? `?${q}` : "";
  return call<{ ok: boolean; files: ImageFile[]; next?: string }>(`/api/disks/images/${encodeURIComponent(id)}/files${query}`);
}

/** POST /api/disks/images/{id}/extract */
export const extractImageFiles = (id: string, paths: string[], target: string) =>
  post<{ ok: boolean; count: number; code?: string; error?: string; at?: string; suggest?: string }>(`/api/disks/images/${encodeURIComponent(id)}/extract`, { paths, target });

/** POST /api/disks/restore/plan */
export const planRestore = (ask: RestoreAsk) => post<{ ok: boolean; plan?: RestorePlan; reason?: string; error?: string }>("/api/disks/restore/plan", ask);

/** POST /api/disks/restore starts a planned restore once the name matches. */
export const startRestore = (ask: RestoreAsk, typed: string) => post<{ ok: boolean; job?: RestoreJob; reason?: string; error?: string }>("/api/disks/restore", { ...ask, typed });

/** POST /api/disks/restore/partition/targets */
export const partitionTargets = (ask: Pick<PartitionAsk, "image" | "source" | "partition">) =>
  post<{ ok: boolean; targets?: PartitionTarget[]; reason?: string }>("/api/disks/restore/partition/targets", ask);

/** POST /api/disks/restore/partition/plan */
export const planPartitionRestore = (ask: PartitionAsk) => post<{ ok: boolean; plan?: PartitionPlan; reason?: string }>("/api/disks/restore/partition/plan", ask);

/** POST /api/disks/restore/partition starts a planned partition restore once the name matches. */
export const startPartitionRestore = (ask: PartitionAsk, typed: string) =>
  post<{ ok: boolean; job?: RestoreJob; reason?: string; error?: string }>("/api/disks/restore/partition", { ...ask, typed });

/** GET /api/disks/restore/{id} */
export const restoreJob = (id: string) => call<{ ok: boolean; job: RestoreJob }>(`/api/disks/restore/${encodeURIComponent(id)}`);

/** A disk copied straight onto another, with no image in between. */
export interface CloneAsk {
  source: string;
  target: string;
  /** Let the system partition fill the room of a bigger target. */
  grow: boolean;
}

export interface ClonePlan {
  source: Disk;
  target: Disk;
  steps: PlanStep[];
  writeBytes: number;
  minutes: number;
}

/** POST /api/disks/clone/plan */
export const planClone = (ask: CloneAsk) => post<{ ok: boolean; plan?: ClonePlan; reason?: string; error?: string }>("/api/disks/clone/plan", ask);

/** POST /api/disks/clone: the target is erased, so call it only once the person confirmed. */
export const startClone = (ask: CloneAsk) => post<{ ok: boolean; job?: RestoreJob; reason?: string; error?: string }>("/api/disks/clone", ask);

/** GET /api/disks/clone/{id} */
export const cloneJob = (id: string) => call<{ ok: boolean; job: RestoreJob }>(`/api/disks/clone/${encodeURIComponent(id)}`);

/** POST /api/disks/clone/{id}/cancel */
export const cancelClone = (id: string) => post<{ ok: boolean }>(`/api/disks/clone/${encodeURIComponent(id)}/cancel`, {});

/** GET /api/disks/rescue-media */
export const rescueMedia = () => call<{ ok: boolean; media: RescueMedia }>("/api/disks/rescue-media");

/** POST /api/disks/rescue-media/download */
export const downloadRescue = () => post<{ ok: boolean; job: RescueJob }>("/api/disks/rescue-media/download", {});

/** POST /api/disks/rescue-media/write writes the stick, starting with the
 *  keyboard layout given. */
export const writeRescue = (stick: string, keyboard: string) => post<{ ok: boolean; job: RescueJob }>("/api/disks/rescue-media/write", { stick, keyboard });

/** GET /api/disks/rescue-media/job */
export const rescueJob = () => call<{ ok: boolean; job: RescueJob | null }>("/api/disks/rescue-media/job");

/** POST /api/disks/rescue-media/save opens the system's save dialog and
 *  copies the ISO where the person points it. */
export const saveRescueIso = () => post<{ ok: boolean; path: string }>("/api/disks/rescue-media/save", {});

/** GET /api/rescue/network */
export const rescueNetwork = () => call<{ ok: boolean; network: RescueNetwork }>("/api/rescue/network");

/** POST /api/rescue/wifi */
export const joinWifi = (ssid: string, password: string) => post<{ ok: boolean; network: RescueNetwork }>("/api/rescue/wifi", { ssid, password });

/** POST /api/rescue/find opens the backups one way. */
export const findBackups = (way: FindWay, fields: Record<string, string>) => post<RescueFound>("/api/rescue/find", { way, ...fields });

/** GET /api/rescue/disks lists the disks of the computer the stick started. */
export const rescueDisks = () => call<{ ok: boolean; disks: Disk[] }>("/api/rescue/disks");

/** GET /api/rescue/status names the version of the stick. */
export const rescueStatus = () => call<{ ok: boolean; version?: string; reason?: string; lan?: boolean }>("/api/rescue/status");

/** GET /api/rescue/keyboard is the layout the stick's screen runs with. */
export const rescueKeyboard = () => call<{ ok: boolean; layout: string; layouts: string[] }>("/api/rescue/keyboard");

/** POST /api/rescue/keyboard starts the stick's screen again with layout. */
export const setRescueKeyboard = (layout: string) => post<{ ok: boolean }>("/api/rescue/keyboard", { layout });

/** POST /api/rescue/open asks the member that keeps the key of a computer the
 *  twelve words found for it, and opens it with the recovery code once a
 *  person there allows it. Without ask it reads where the request stands. */
export const openDeposit = (computer: string, code: string, ask: boolean) =>
  post<{ ok: boolean; release: string; computer?: FoundComputer; reason?: string }>("/api/rescue/open", { computer, code, ask });

/** POST /api/rescue/backup backs up a disk of this computer, read unmounted,
 *  into the repository of the found image. Its job reads like a restore's. */
export const startRescueBackup = (image: string, disk: string) =>
  post<{ ok: boolean; job?: RestoreJob; reason?: string; error?: string }>("/api/rescue/backup", { image, disk });

/** POST /api/rescue/power switches the computer off, or with reboot starts it
 *  again. */
export const rescuePower = (reboot: boolean) => post<{ ok: boolean }>("/api/rescue/power", { reboot });

/** POST /api/rescue/pin lets in the device whose PIN matches the console's. */
export const rescuePin = (pin: string) => post<{ ok: boolean; reason?: string }>("/api/rescue/pin", { pin });

/** GET /api/rescue/lan is the address and PIN the console shows when the
 *  stick's own screen does not start. */
export const rescueLan = () => call<{ ok: boolean; address: string; pin: string }>("/api/rescue/lan");

/** The URL that saves one file of an image through the browser. */
export const imageDownloadURL = (id: string, path: string) => withinBase(`/api/disks/images/${encodeURIComponent(id)}/download?path=${encodeURIComponent(path)}`);

/** GET .../download?check=1 asks whether the file would download, without
 *  sending it. */
export const checkImageDownload = (id: string, path: string) =>
  call<{ ok: boolean; error?: string }>(`/api/disks/images/${encodeURIComponent(id)}/download?check=1&path=${encodeURIComponent(path)}`);

export interface ImageMount {
  image: string;
  point: string;
}

/** GET /api/disks/mounts tells whether this computer can mount images at all,
 *  whether it can right now and what is missing when not, and which images are mounted. */
export const getImageMounts = () => call<{ ok: boolean; supported: boolean; available: boolean; reason: string; mounts: ImageMount[] }>("/api/disks/mounts");

/** POST /api/disks/images/{id}/mount */
export const mountImage = (id: string) => post<{ ok: boolean; point?: string; error?: string }>(`/api/disks/images/${encodeURIComponent(id)}/mount`, {});

/** DELETE /api/disks/mounts/{id} */
export const unmountImage = (id: string) => call<{ ok: boolean; error?: string }>(`/api/disks/mounts/${encodeURIComponent(id)}`, { method: "DELETE" });
