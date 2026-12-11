// @vitest-environment jsdom
// The stick can only make the pools of an image while the ZFS module loads,
// which it won't with Secure Boot on.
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
    { id: "p2", role: "linux-root", fs: "ZFS", bytes: 63 * GB },
  ],
};

const DATA: Disk = { id: "nvme-data", model: "WD Blue SN580 2TB", serial: "2318", bytes: 2000 * GB, bus: "NVMe", partitions: [] };

const SET = { id: "set1", name: "Debian", noTpm: false, imageCount: 1 } as DiskSet;
const IMAGE: DiskImage = { id: "img1", setId: "set1", at: 1_700_000_000, addedBytes: 0, disks: [LINUX], system: "Debian GNU/Linux 13" };

const next = () => fireEvent.click(screen.getByRole("button", { name: en["disks.next"] }));

function serve(reason: string, error: string) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (new URL(url, "http://x").pathname === "/api/disks/restore/plan") return Response.json({ ok: false, reason, error });
      return Response.json({ ok: false });
    }),
  );
}

async function toLayout() {
  render(<RestoreWizard place="stick" sets={[SET]} loadImages={async () => [IMAGE]} disks={[DATA]} nextHue={() => 0} onFinish={() => undefined} />);
  await screen.findByRole("radio", { name: new RegExp(en["disks.partition.wholeDisk"]) });
  next();
  fireEvent.click(screen.getByRole("radio", { name: new RegExp(DATA.model) }));
  next();
}

it("says why an image with a ZFS pool can't come back while the module doesn't load", async () => {
  serve("zfs", "the ZFS kernel module doesn't load here, so the pools of this image can't be made: Key was rejected by service");
  await toLayout();
  expect(await screen.findByText(en["disks.refuse.zfs"])).toBeTruthy();
  expect(screen.getByRole<HTMLButtonElement>("button", { name: en["disks.next"] }).disabled).toBe(true);
});

it("shows the reason of any other refused plan", async () => {
  serve("other", "this image covers 2 disks");
  await toLayout();
  await waitFor(() => expect(screen.getByText(en["disks.planRefused.other"].replace("{error}", "this image covers 2 disks"))).toBeTruthy());
});
