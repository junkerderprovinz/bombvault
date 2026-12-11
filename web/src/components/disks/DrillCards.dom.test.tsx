// @vitest-environment jsdom
// A check of an image says what it read when it passes and what it found
// wrong when it fails, so the card is worth more than a green dot.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { DiskDrill, DiskSet } from "../../lib/disks";
import { DrillCards } from "./DrillCards";

vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: () => undefined }) }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const never: DiskDrill = { at: 0, ok: false };

function set(image: DiskDrill): DiskSet {
  return { id: "s1", name: "system", lastImage: 1, drills: { image, boot: never } } as DiskSet;
}

it("lists what a passed check read", () => {
  render(<DrillCards set={set({ at: 1, ok: true, found: { sample: 32, fileTables: 1, registry: true, boot: true } })} onChanged={() => undefined} nextHue={() => 0} />);
  screen.getByText("32 blocks match their checksums");
  screen.getByText("The file table of 1 NTFS volume reads fine");
  screen.getByText("Windows: the registry opens");
  screen.getByText("Windows: the start partition holds the boot manager");
});

it("names what a failed check found wrong", () => {
  render(<DrillCards set={set({ at: 1, ok: false, problem: "fstab", subject: "UUID=0b7e" })} onChanged={() => undefined} nextHue={() => 0} />);
  screen.getByText("At startup Linux looks for UUID=0b7e, and no file system in the image has it.");
});

it("shows what a check just read", async () => {
  const drill: DiskDrill = { at: 2, ok: true, found: { sample: 4, mounts: 3, kernel: "6.1.0" } };
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ ok: true, drill }))));
  let changed: DiskSet | undefined;
  render(<DrillCards set={set(never)} onChanged={(next) => (changed = next)} nextHue={() => 0} />);
  fireEvent.click(screen.getAllByRole("button")[0]);
  await vi.waitFor(() => expect(changed?.drills.image).toEqual(drill));
});
