// @vitest-environment jsdom
// One partition of an image can go back onto one partition of a disk. The
// wizard asks which partition of the image, then the disk and its partition,
// and says for every partition of that disk whether it can take it.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { Disk, DiskImage, DiskSet } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { en } from "../../lib/i18n";
import { RestoreWizard } from "./RestoreWizard";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const GB = 1024 ** 3;

const SYSTEM: Disk = {
  id: "nvme-sys",
  model: "Samsung SSD 990 PRO 1TB",
  serial: "S6Z1",
  bytes: 1000 * GB,
  bus: "NVMe",
  system: true,
  os: "windows",
  partitions: [
    { id: "p1", role: "esp", fs: "FAT32", label: "EFI", bytes: 0.25 * GB },
    { id: "p3", role: "windows", fs: "NTFS", mount: "C:", label: "Windows", bytes: 400 * GB, usedBytes: 120 * GB },
    { id: "p4", role: "recovery", fs: "NTFS", label: "Recovery", bytes: 1 * GB },
  ],
};

const DATA: Disk = {
  id: "nvme-data",
  model: "WD Blue SN580 2TB",
  serial: "2318",
  bytes: 2000 * GB,
  bus: "NVMe",
  partitions: [
    { id: "p1", role: "msr", fs: "", bytes: 0.016 * GB },
    { id: "p2", role: "data", fs: "NTFS", mount: "D:", label: "Daten", bytes: 1999 * GB },
  ],
};

const SET = { id: "set1", name: "Windows", noTpm: false, imageCount: 1 } as DiskSet;
const IMAGE: DiskImage = { id: "img1", setId: "set1", at: 1_700_000_000, addedBytes: 0, disks: [SYSTEM], system: "Windows 11" };

const TARGETS = [
  {
    disk: SYSTEM.id,
    partitions: [
      { id: "p1", refusal: "partition-in-use" },
      { id: "p3", refusal: "partition-system" },
      { id: "p4", refusal: "partition-too-small" },
    ],
  },
  { disk: DATA.id, partitions: [{ id: "p1", refusal: "partition-too-small" }, { id: "p2" }] },
];

function serve(start?: object) {
  const posts: Record<string, unknown>[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const body = init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {};
      const path = new URL(url, "http://x").pathname;
      if (path === "/api/disks/restore/partition/targets") return Response.json({ ok: true, targets: TARGETS });
      if (path === "/api/disks/restore/partition/plan") {
        const onto = DATA.partitions[1];
        const part = SYSTEM.partitions[1];
        return Response.json({
          ok: true,
          plan: {
            image: IMAGE,
            source: SYSTEM,
            target: DATA,
            onto,
            steps: [{ partition: part, start: 0, bytes: onto.bytes, action: "grow", writeBytes: 120 * GB }],
            writeBytes: 120 * GB,
            minutes: 14,
          },
        });
      }
      if (path === "/api/disks/restore/partition") {
        posts.push(body);
        if (start) return Response.json(start);
        return Response.json({ ok: true, job: { id: "j1", phase: "write", done: 0, writtenBytes: 0, totalBytes: 120 * GB, leftSeconds: 0, bitlocker: false, noTpm: false } });
      }
      if (path === "/api/disks/restore/j1") {
        return Response.json({
          ok: true,
          job: {
            id: "j1", phase: "done", done: 1, writtenBytes: 120 * GB, totalBytes: 120 * GB, leftSeconds: 0, bitlocker: false, noTpm: false,
            unfilled: [{ name: "C: Windows", why: "not-here" }],
            notes: [
              { code: "firmware-fallback", text: "Booted through the fallback path." },
              { code: "subvolumes-left-out", text: "Left out in English.", args: { device: "/dev/sdb2", subvolumes: "/@/.snapshots/1/snapshot" } },
              { code: "group-renamed", text: "Group renamed in English.", args: { from: "vg0", to: "vg0_restored" } },
              { code: "pool-renamed", text: "Pool renamed in English.", args: { from: "rpool", to: "rpool_restored" } },
              { code: "some-later-note", text: "A note this screen has no words of its own for." },
            ],
          },
        });
      }
      return Response.json({ ok: false });
    }),
  );
  return posts;
}

function wizard(place: "app" | "stick" = "app", disks = [SYSTEM, DATA]) {
  render(<RestoreWizard place={place} sets={[SET]} loadImages={async () => [IMAGE]} disks={disks} nextHue={() => 0} onFinish={() => undefined} />);
}

const radio = (name: RegExp) => screen.getByRole<HTMLButtonElement>("radio", { name });
const findRadio = (start: string) => screen.findByRole<HTMLButtonElement>("radio", { name: (n) => n.startsWith(start) });

const next = () => fireEvent.click(screen.getByRole("button", { name: en["disks.next"] }));

async function toPartitionsOf(disk: string) {
  fireEvent.click(await screen.findByRole("radio", { name: new RegExp(en["disks.partition.one"]) }));
  fireEvent.click(screen.getByRole("radio", { name: /C: Windows/ }));
  next();
  fireEvent.click(screen.getByRole("radio", { name: disk }));
  next();
}

it("writes one partition of the image onto the partition picked on another disk", async () => {
  const posts = serve();
  wizard();
  await toPartitionsOf(DATA.model);

  const msr = await findRadio(en["disks.role.msr"]);
  expect(msr.disabled).toBe(true);
  expect(msr.textContent).toContain(en["disks.partition.refuse.small"].replace("{size}", humanBytes(400 * GB)));
  const daten = radio(/D: Daten/);
  expect(daten.textContent).toContain(en["disks.partition.fits"]);
  fireEvent.click(daten);
  await waitFor(() => expect(screen.getByRole<HTMLButtonElement>("button", { name: en["disks.next"] }).disabled).toBe(false));
  next();

  await screen.findByText(en["disks.partition.plan.overwrite"].replace("{onto}", "D: Daten").replace("{target}", DATA.model));
  expect(screen.getByText(en["disks.partition.plan.grow"].replace("{onto}", "D: Daten"))).toBeTruthy();
  const start = screen.getByRole<HTMLButtonElement>("button", { name: en["disks.partition.start"] });
  expect(start.disabled).toBe(true);
  fireEvent.change(screen.getByLabelText(en["disks.typeName"], { exact: false }), { target: { value: DATA.model } });
  fireEvent.click(start);

  await waitFor(() => expect(posts).toEqual([{ image: IMAGE.id, source: SYSTEM.id, partition: "p3", target: DATA.id, onto: "p2", typed: DATA.model }]));
  const done = en["disks.partition.done"].replace("{onto}", "D: Daten").replace("{target}", DATA.model);
  expect(await screen.findByText(done, {}, { timeout: 3000 })).toBeTruthy();
  expect(screen.getByText(en["disks.unfilled.notHere"].replace("{name}", "C: Windows"))).toBeTruthy();
  expect(screen.getByText(en["disks.note.firmwareFallback"])).toBeTruthy();
  expect(screen.getByText(en["disks.note.subvolumesLeftOut"].replace("{device}", "/dev/sdb2").replace("{subvolumes}", "/@/.snapshots/1/snapshot"))).toBeTruthy();
  expect(screen.getByText(en["disks.note.groupRenamed"].replace("{from}", "vg0").replace("{to}", "vg0_restored"))).toBeTruthy();
  expect(screen.getByText(en["disks.note.poolRenamed"].replace("{from}", "rpool").replace("{to}", "rpool_restored"))).toBeTruthy();
  expect(screen.getByText("A note this screen has no words of its own for.")).toBeTruthy();
  expect(screen.queryByText("Booted through the fallback path.")).toBeNull();
  expect(screen.queryByText(en["disks.phase.boot"])).toBeNull();
});

it("says why each partition of the running disk is refused and points to the rescue stick", async () => {
  serve();
  wizard();
  await toPartitionsOf(SYSTEM.model);

  const esp = await findRadio("EFI");
  expect(esp.disabled).toBe(true);
  expect(esp.textContent).toContain(en["disks.partition.refuse.inUse"]);
  const windows = radio(/C: Windows/);
  expect(windows.disabled).toBe(true);
  expect(windows.textContent).toContain(en["disks.partition.refuse.system"]);
  expect(radio(/Recovery/).disabled).toBe(true);
});

it("on the rescue stick names the stick as what holds a refused partition", async () => {
  serve();
  // The stick starts the computer, so the Windows disk is not running.
  wizard("stick", [{ ...SYSTEM, system: false }, DATA]);
  await toPartitionsOf(SYSTEM.model);

  const esp = await findRadio("EFI");
  expect(esp.textContent).toContain(en["disks.partition.refuse.stick"]);
});

it.each([
  ["typed-name", en["disks.startRefused.name"]],
  ["partition-too-small", en["disks.startRefused.partitionSmall"]],
  ["partition-system", en["disks.partition.refuse.system"]],
  ["partition-in-use", en["disks.partition.refuse.inUse"]],
  ["not-found", en["disks.startRefused.notFound"]],
  ["needs-rescue", en["disks.startRefused.needsRescue"]],
  ["admins-only", en["disks.refuse.adminsOnly"]],
])("says in words why writing a partition back did not start (%s)", async (reason, text) => {
  serve({ ok: false, reason, error: "a refusal in the server's words" });
  wizard();
  await toPartitionsOf(DATA.model);
  fireEvent.click(await findRadio("D: Daten"));
  await waitFor(() => expect(screen.getByRole<HTMLButtonElement>("button", { name: en["disks.next"] }).disabled).toBe(false));
  next();
  await screen.findByRole("button", { name: en["disks.partition.start"] });
  fireEvent.change(screen.getByLabelText(en["disks.typeName"], { exact: false }), { target: { value: DATA.model } });
  fireEvent.click(screen.getByRole("button", { name: en["disks.partition.start"] }));
  expect(await screen.findByText(text)).toBeTruthy();
  expect(screen.queryByText(/a refusal in the server's words/)).toBeNull();
});
