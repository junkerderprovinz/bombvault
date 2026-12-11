// @vitest-environment jsdom
// An image that keeps its Linux system encrypted comes back only with the
// passphrase of each encrypted volume, which the check step asks for.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { Disk, DiskImage, DiskSet } from "../../lib/disks";
import { en } from "../../lib/i18n";
import { RestoreWizard } from "./RestoreWizard";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const GB = 1024 ** 3;

const LINUX: Disk = {
  id: "sata-QM01",
  model: "QEMU HARDDISK",
  serial: "QM01",
  bytes: 64 * GB,
  bus: "SATA",
  os: "linux",
  partitions: [
    { id: "p1", role: "esp", fs: "FAT32", label: "EFI", bytes: 0.25 * GB },
    { id: "p2", role: "linux-root", fs: "LUKS", bytes: 63 * GB },
  ],
};

const DATA: Disk = { id: "nvme-data", model: "WD Blue SN580 2TB", serial: "2318", bytes: 2000 * GB, bus: "NVMe", partitions: [] };

const SET = { id: "set1", name: "Debian", noTpm: false, imageCount: 1 } as DiskSet;
const IMAGE: DiskImage = { id: "img1", setId: "set1", at: 1_700_000_000, addedBytes: 0, disks: [LINUX], system: "Debian GNU/Linux 13" };

function serve() {
  const starts: Record<string, unknown>[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const body = init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {};
      const path = new URL(url, "http://x").pathname;
      if (path === "/api/disks/restore/plan") {
        return Response.json({
          ok: true,
          plan: {
            image: IMAGE,
            source: LINUX,
            target: DATA,
            steps: LINUX.partitions.map((p) => ({ partition: p, start: 0, bytes: p.bytes, action: "write", writeBytes: GB })),
            writeBytes: 2 * GB,
            minutes: 1,
            secrets: [
              { kind: "luks", id: "c7a1", name: "/" },
              { kind: "zfs", id: "rpool/home", name: "rpool/home" },
            ],
          },
        });
      }
      if (path === "/api/disks/restore") {
        starts.push(body);
        if (starts.length === 1) return Response.json({ ok: false, reason: "passphrase", error: "the passphrase given for the encrypted volume that holds / doesn't open it" });
        return Response.json({ ok: true, job: { id: "j1", phase: "write", done: 0, writtenBytes: 0, totalBytes: 2 * GB, leftSeconds: 0, bitlocker: false, noTpm: false } });
      }
      if (path === "/api/disks/restore/j1") {
        return Response.json({ ok: true, job: { id: "j1", phase: "write", done: 0.5, writtenBytes: GB, totalBytes: 2 * GB, leftSeconds: 10, bitlocker: false, noTpm: false } });
      }
      return Response.json({ ok: false });
    }),
  );
  return starts;
}

const next = () => fireEvent.click(screen.getByRole("button", { name: en["disks.next"] }));

it("asks for the passphrase of every encrypted volume and sends them with the start", async () => {
  const starts = serve();
  render(<RestoreWizard place="stick" sets={[SET]} loadImages={async () => [IMAGE]} disks={[DATA]} nextHue={() => 0} onFinish={() => undefined} />);
  await screen.findByRole("radio", { name: new RegExp(en["disks.partition.wholeDisk"]) });
  next();
  fireEvent.click(screen.getByRole("radio", { name: new RegExp(DATA.model) }));
  next();
  await waitFor(() => expect(screen.getByRole<HTMLButtonElement>("button", { name: en["disks.next"] }).disabled).toBe(false));
  next();

  const luks = await screen.findByLabelText(en["disks.secret.luks"].replace("{name}", "/"));
  const zfs = screen.getByLabelText(en["disks.secret.zfs"].replace("{name}", "rpool/home"));
  expect(luks.getAttribute("type")).toBe("password");
  fireEvent.change(screen.getByLabelText(en["disks.typeName"], { exact: false }), { target: { value: DATA.model } });
  const start = screen.getByRole<HTMLButtonElement>("button", { name: en["disks.startRestore"] });
  expect(start.disabled).toBe(true);
  fireEvent.change(luks, { target: { value: "nope" } });
  fireEvent.change(zfs, { target: { value: "home-pw" } });
  expect(start.disabled).toBe(false);

  fireEvent.click(start);
  expect(await screen.findByText(en["disks.startRefused.passphrase"])).toBeTruthy();
  fireEvent.change(luks, { target: { value: "pw" } });
  fireEvent.click(start);
  await waitFor(() => expect(starts).toHaveLength(2));
  expect(starts[1].keys).toEqual({ c7a1: "pw", "rpool/home": "home-pw" });
});
