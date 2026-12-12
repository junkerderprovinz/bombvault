// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { nameToType, type Disk, type DiskImage, type DiskSet, type RestorePlan } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { en } from "../../lib/i18n";
import { RestoreWizard } from "./RestoreWizard";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const GB = 1024 ** 3;

const SYSTEM: Disk = {
  id: "sata-QM01",
  model: "QEMU HARDDISK",
  serial: "QM01",
  bytes: 64 * GB,
  bus: "SATA",
  os: "linux",
  partitions: [
    { id: "p1", role: "esp", fs: "FAT32", label: "EFI", bytes: 0.25 * GB },
    { id: "p2", role: "data", fs: "LVM", bytes: 63 * GB },
  ],
};
const SECOND: Disk = { id: "sata-QM02", model: "QEMU HARDDISK 2", serial: "QM02", bytes: 32 * GB, bus: "SATA", partitions: [{ id: "p1", role: "data", fs: "LVM", bytes: 32 * GB }] };

const BIG: Disk = { id: "nvme-big", model: "WD Blue SN580 2TB", serial: "2318", bytes: 2000 * GB, bus: "NVMe", partitions: [] };
const SMALL: Disk = { id: "nvme-small", model: "Crucial P3 500GB", serial: "9921", bytes: 500 * GB, bus: "NVMe", partitions: [] };

const SET = { id: "set1", name: "Debian", noTpm: false, imageCount: 1 } as DiskSet;
const IMAGE: DiskImage = { id: "img1", setId: "set1", at: 1_700_000_000, addedBytes: 0, disks: [SYSTEM, SECOND], system: "Debian GNU/Linux 13", together: true };

const PLAN: RestorePlan = {
  image: IMAGE,
  source: SYSTEM,
  target: BIG,
  steps: [
    { partition: SYSTEM.partitions[0], start: 1 << 20, bytes: SYSTEM.partitions[0].bytes, action: "write", writeBytes: 1 << 20 },
    { partition: SYSTEM.partitions[1], start: 2 << 20, bytes: SYSTEM.partitions[1].bytes, action: "write", writeBytes: 1 << 20 },
  ],
  writeBytes: 4 << 20,
  minutes: 1,
  others: [{ source: SECOND, target: SMALL, steps: [{ partition: SECOND.partitions[0], start: 1 << 20, bytes: SECOND.partitions[0].bytes, action: "write", writeBytes: 1 << 20 }], writeBytes: 1 << 20 }],
};

const next = () => fireEvent.click(screen.getByRole("button", { name: en["disks.next"] }));
const nextDisabled = () => screen.getByRole<HTMLButtonElement>("button", { name: en["disks.next"] }).disabled;
const groupFor = (d: Disk) => screen.getByRole("radiogroup", { name: en["disks.diskFor"].replace("{model}", d.model).replace("{size}", humanBytes(d.bytes)) });

it("puts each disk of an image that keeps a Linux system across disks onto a disk of its own", async () => {
  const asked: { path: string; body: Record<string, unknown> }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const path = new URL(url, "http://x").pathname;
      asked.push({ path, body: init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {} });
      if (path === "/api/disks/restore/plan") return Response.json({ ok: true, plan: PLAN });
      if (path === "/api/disks/restore") return Response.json({ ok: true, job: { id: "j1", phase: "write", done: 0, writtenBytes: 0, totalBytes: 1, leftSeconds: 0, bitlocker: false, noTpm: false } });
      return Response.json({ ok: false });
    }),
  );
  render(<RestoreWizard place="stick" sets={[SET]} loadImages={async () => [IMAGE]} disks={[BIG, SMALL]} nextHue={() => 0} onFinish={() => undefined} />);
  expect(await screen.findByText(en["disks.together"].replace("{n}", "2"))).toBeTruthy();
  expect(screen.queryByRole("radio", { name: new RegExp(en["disks.partition.one"]) })).toBeNull();
  next();

  fireEvent.click(within(groupFor(SYSTEM)).getByRole("radio", { name: new RegExp(BIG.model) }));
  expect(nextDisabled()).toBe(true);
  expect(within(groupFor(SECOND)).getByText(en["disks.refuse.taken"].replace("{model}", SYSTEM.model))).toBeTruthy();
  fireEvent.click(within(groupFor(SECOND)).getByRole("radio", { name: new RegExp(SMALL.model) }));
  expect(nextDisabled()).toBe(false);
  next();

  await waitFor(() => expect(asked.some((a) => a.path === "/api/disks/restore/plan")).toBe(true));
  const plan = asked.find((a) => a.path === "/api/disks/restore/plan");
  expect(plan?.body.others).toEqual([{ source: SECOND.id, target: SMALL.id }]);
  expect(await screen.findByText(en["disks.inImage"].replace("{model}", SECOND.model))).toBeTruthy();
  next();

  expect(screen.getByText(en["disks.plan.other"].replace("{source}", SECOND.model).replace("{target}", SMALL.model))).toBeTruthy();
  expect(screen.getByText(en["disks.plan.overwrite"].replace("{target}", SMALL.model))).toBeTruthy();
  fireEvent.change(screen.getByLabelText(new RegExp(en["disks.typeName"])), { target: { value: nameToType(BIG) } });
  fireEvent.click(screen.getByRole("button", { name: en["disks.startRestore"] }));
  await waitFor(() => expect(asked.some((a) => a.path === "/api/disks/restore")).toBe(true));
  expect(asked.find((a) => a.path === "/api/disks/restore")?.body.others).toEqual([{ source: SECOND.id, target: SMALL.id }]);
});
