// @vitest-environment jsdom
// A disk copied straight onto another shows the target's model, size and
// serial number first, and erases it only on the second click.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { Disk } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { en } from "../../lib/i18n";
import { CloneWizard } from "./CloneWizard";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const GB = 1024 ** 3;

const OLD: Disk = {
  id: "nvme-OLD",
  model: "Samsung SSD 970",
  serial: "S4EV",
  bytes: 500 * GB,
  bus: "NVMe",
  system: true,
  os: "windows",
  partitions: [
    { id: "p1", role: "esp", fs: "FAT32", bytes: 0.25 * GB },
    { id: "p2", role: "windows", fs: "NTFS", mount: "C:", label: "Windows", bytes: 499 * GB },
  ],
};

const NEW: Disk = { id: "nvme-NEW", model: "WD Black SN850X 2TB", serial: "23A1B2", bytes: 2000 * GB, bus: "NVMe", partitions: [] };
const TINY: Disk = { id: "usb-TINY", model: "Stick", serial: "T1", bytes: 8 * GB, bus: "USB", removable: true, partitions: [] };

const PLAN = {
  ok: true,
  plan: {
    source: OLD,
    target: NEW,
    steps: [
      { partition: OLD.partitions[0], start: 0, bytes: 0.25 * GB, action: "write", writeBytes: 0.1 * GB },
      { partition: OLD.partitions[1], start: 0, bytes: 1999 * GB, action: "grow", writeBytes: 120 * GB },
    ],
    writeBytes: 120 * GB,
    minutes: 14,
  },
};

function serve(job: object = { id: "j1", phase: "write", done: 0.2, writtenBytes: 24 * GB, totalBytes: 120 * GB, leftSeconds: 600, bitlocker: false, noTpm: false }) {
  const calls: { path: string; body: Record<string, unknown> }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const path = new URL(url, "http://x").pathname;
      calls.push({ path, body: init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {} });
      if (path === "/api/disks/clone/plan") return Response.json(PLAN);
      if (path === "/api/disks/clone") return Response.json({ ok: true, job });
      if (path === "/api/disks/clone/j1/cancel") return Response.json({ ok: true });
      if (path === "/api/disks/clone/j1") return Response.json({ ok: true, job: { ...job, phase: "cancelled" } });
      return Response.json({ ok: false });
    }),
  );
  return calls;
}

function wizard(place: "app" | "stick" = "app", disks = [OLD, NEW, TINY]) {
  render(<CloneWizard place={place} disks={disks} nextHue={() => 0} onFinish={() => undefined} />);
}

const next = () => fireEvent.click(screen.getByRole("button", { name: en["disks.next"] }));
const pick = (model: string) => fireEvent.click(screen.getByRole("radio", { name: (n) => n.startsWith(model) }));

async function toCheck() {
  pick(OLD.model);
  next();
  pick(NEW.model);
  next();
  await waitFor(() => expect(screen.getByRole<HTMLButtonElement>("button", { name: en["disks.clone.start"] }).disabled).toBe(false));
}

it("refuses the source, the running system and a smaller disk as the target", () => {
  serve();
  wizard();
  pick(OLD.model);
  next();
  expect(screen.getByRole<HTMLButtonElement>("radio", { name: (n) => n.startsWith(OLD.model) }).textContent).toContain(en["disks.clone.refuse.same"]);
  expect(screen.getByRole<HTMLButtonElement>("radio", { name: (n) => n.startsWith(TINY.model) }).textContent).toContain(en["disks.clone.refuse.small"].replace("{size}", humanBytes(OLD.bytes)));
  pick(TINY.model);
  expect(screen.getByRole<HTMLButtonElement>("button", { name: en["disks.next"] }).disabled).toBe(true);
});

it("shows the model, size and serial number of the target before it asks", async () => {
  serve();
  wizard();
  await toCheck();
  const facts = document.querySelector('[data-spot="clone-target-facts"]')!.textContent ?? "";
  expect(facts).toContain(NEW.model);
  expect(facts).toContain("23A1B2");
  expect(facts).toContain(humanBytes(NEW.bytes));
  expect(screen.getByText(en["disks.clone.erase"].replace("{target}", NEW.model))).toBeTruthy();
});

it("starts the copy only on the second click and asks for no typed name", async () => {
  const calls = serve();
  wizard();
  await toCheck();
  expect(screen.queryByRole("textbox")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: en["disks.clone.start"] }));
  expect(calls.some((c) => c.path === "/api/disks/clone")).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: en["confirmButton.wipe"] }));
  await screen.findByRole("button", { name: en["disks.clone.cancel"] });
  expect(calls.find((c) => c.path === "/api/disks/clone")?.body).toEqual({ source: OLD.id, target: NEW.id, grow: true });
});

it("shows the progress, offers a cancel and says what a cancelled copy left", async () => {
  const calls = serve();
  wizard();
  await toCheck();
  fireEvent.click(screen.getByRole("button", { name: en["disks.clone.start"] }));
  fireEvent.click(screen.getByRole("button", { name: en["confirmButton.wipe"] }));
  await screen.findByRole("progressbar");
  fireEvent.click(await screen.findByRole("button", { name: en["disks.clone.cancel"] }));
  await waitFor(() => expect(calls.some((c) => c.path === "/api/disks/clone/j1/cancel")).toBe(true));
  await screen.findByText(en["disks.clone.cancelled"].replace("{target}", NEW.model), {}, { timeout: 4000 });
});

it("says why a refused start did not begin", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      const path = new URL(url, "http://x").pathname;
      return Response.json(path === "/api/disks/clone/plan" ? PLAN : { ok: false, reason: "target-system" });
    }),
  );
  wizard();
  await toCheck();
  fireEvent.click(screen.getByRole("button", { name: en["disks.clone.start"] }));
  fireEvent.click(screen.getByRole("button", { name: en["confirmButton.wipe"] }));
  await screen.findByText(en["disks.clone.refused.system"]);
});
