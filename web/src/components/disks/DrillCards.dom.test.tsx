// @vitest-environment jsdom
// The start test runs for minutes in a virtual machine, so the card starts it,
// shows it running, and picks up the result: a started system with its screen,
// a start that loops, or one that failed and why. Where the setup cannot run
// it, the card says why before anyone presses the button. A check of the
// image lists what it read, or names what it found wrong.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { DiskBootState, DiskDrill, DiskSet } from "../../lib/disks";
import { en } from "../../lib/i18n";
import { DrillCards } from "./DrillCards";

const toasts = vi.hoisted(() => [] as string[]);
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: (text: string) => toasts.push(text) }) }));

const set: DiskSet = {
  id: "s1",
  name: "System",
  disks: ["d1"],
  linuxMode: "files",
  schedule: "weekly Sun 13:00",
  keep: [0, 0, 4, 6, 0] as never,
  target: "",
  noTpm: false,
  lastImage: 1_700_000_000,
  lastOk: true,
  storedBytes: 1,
  imageCount: 1,
  drills: { image: { at: 0, ok: false }, boot: { at: 0, ok: false } },
};

const never = { at: 0, ok: false };

/** serve answers the card's calls: states in turn for each look at the start
 *  test, and the answer to starting one. */
function serve(states: DiskBootState[], start: object = { ok: true, running: true }) {
  const asked: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      asked.push(`${init?.method ?? "GET"} ${url}`);
      if (init?.method === "POST") return new Response(JSON.stringify(start));
      const state = states.length > 1 ? states.shift()! : states[0];
      return new Response(JSON.stringify({ ok: true, boot: state }));
    }),
  );
  return asked;
}

/** poll lets the card's next look at a running start test happen. */
async function poll() {
  await act(() => vi.advanceTimersByTimeAsync(3500));
}

function bootCard() {
  return document.querySelector('[data-drill="boot"]') as HTMLElement;
}

function bootButton() {
  return screen.getByRole("button", { name: en["disks.drill.bootRun"] });
}

beforeEach(() => vi.useFakeTimers({ shouldAdvanceTime: true }));

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  toasts.length = 0;
});

it("says why the setup cannot start the image and keeps the button off", async () => {
  serve([{ running: false, drill: never, why: "no-server" }]);
  render(<DrillCards set={set} onChanged={() => {}} nextHue={() => 0} />);
  expect(await screen.findByText(en["disks.drill.whyNoServer"])).toBeTruthy();
  expect(bootButton()).toHaveProperty("disabled", true);
});

it("names the server's missing piece", async () => {
  serve([{ running: false, drill: never, why: "server-no-firmware" }]);
  render(<DrillCards set={set} onChanged={() => {}} nextHue={() => 0} />);
  expect(await screen.findByText(en["disks.drill.whyServerFirmware"])).toBeTruthy();
});

it("runs the start test and shows the screen of the started system", async () => {
  const started = { at: 1_700_000_100, ok: true, server: "tower", outcome: "started" as const, shot: true };
  const asked = serve([{ running: false, drill: never, where: "server" }, { running: true, drill: never }, { running: false, drill: started }]);
  const changed: DiskSet[] = [];
  render(<DrillCards set={set} onChanged={(next) => changed.push(next)} nextHue={() => 0} />);
  await vi.waitFor(() => expect(bootButton()).toHaveProperty("disabled", false));

  fireEvent.click(bootButton());
  expect(await screen.findByText(en["disks.drill.bootRunning"])).toBeTruthy();
  expect(asked).toContain("POST /api/disks/sets/s1/drill");

  await poll();
  expect(screen.getByText(en["disks.drill.bootRunning"])).toBeTruthy();
  await poll();
  const img = await screen.findByRole("img", { name: en["disks.drill.bootScreenAlt"] });
  expect(img.getAttribute("src")).toBe("/api/disks/sets/s1/drill/boot/screen?at=1700000100");
  expect(bootCard().textContent).toContain("tower");
  expect(screen.queryByText(en["disks.drill.bootRunning"])).toBeNull();
  expect(toasts).toEqual([en["disks.drill.bootDone"]]);
  expect(changed.at(-1)?.drills.boot).toEqual(started);
});

it("calls a start that keeps restarting a loop", async () => {
  const loops = { at: 1_700_000_100, ok: false, server: "tower", outcome: "loops" as const, shot: true };
  serve([{ running: false, drill: never, where: "here" }, { running: false, drill: loops }]);
  render(<DrillCards set={set} onChanged={() => {}} nextHue={() => 0} />);
  await vi.waitFor(() => expect(bootButton()).toHaveProperty("disabled", false));
  fireEvent.click(bootButton());
  await screen.findByText(en["disks.drill.bootRunning"]);
  await poll();
  expect(await screen.findByText(/Kept restarting on tower/)).toBeTruthy();
  expect(toasts).toEqual([en["disks.drill.bootLoopsNow"]]);
});

it("says why a start failed", async () => {
  const failed = { at: 1_700_000_100, ok: false, server: "tower", outcome: "failed" as const, reason: "dark" };
  serve([{ running: false, drill: failed, where: "server" }]);
  render(<DrillCards set={set} onChanged={() => {}} nextHue={() => 0} />);
  expect(await screen.findByText(en["disks.drill.reasonDark"])).toBeTruthy();
  expect(bootCard().textContent).toContain("start on tower");
  expect(screen.queryByRole("img", { name: en["disks.drill.bootScreenAlt"] })).toBeNull();
});

it("shows a refusal to start with the reason the page knows", async () => {
  serve([{ running: false, drill: never, where: "server" }], { ok: false, reason: "busy" });
  render(<DrillCards set={set} onChanged={() => {}} nextHue={() => 0} />);
  await vi.waitFor(() => expect(bootButton()).toHaveProperty("disabled", false));
  fireEvent.click(bootButton());
  await vi.waitFor(() => expect(toasts).toEqual([en["disks.drill.whyBusy"]]));
});

it("says why the start test leaves an image that keeps a Linux system as files alone", async () => {
  serve([{ running: false, drill: never, where: "here" }], { ok: false, reason: "files" });
  render(<DrillCards set={set} onChanged={() => {}} nextHue={() => 0} />);
  await vi.waitFor(() => expect(bootButton()).toHaveProperty("disabled", false));
  fireEvent.click(bootButton());
  await vi.waitFor(() => expect(toasts).toEqual([en["disks.drill.whyFiles"]]));
});

const withImage = (image: DiskDrill): DiskSet => ({ ...set, drills: { image, boot: never } });

it("lists what a passed check of the image read", () => {
  serve([{ running: false, drill: never }]);
  render(<DrillCards set={withImage({ at: 1, ok: true, found: { sample: 32, fileTables: 1, registry: true, boot: true } })} onChanged={() => {}} nextHue={() => 0} />);
  screen.getByText("32 blocks match their checksums");
  screen.getByText("The file table of 1 NTFS volume reads fine");
  screen.getByText("Windows: the registry opens");
  screen.getByText("Windows: the start partition holds the boot manager");
});

it("names what a failed check of the image found wrong", () => {
  serve([{ running: false, drill: never }]);
  render(<DrillCards set={withImage({ at: 1, ok: false, problem: "fstab", subject: "UUID=0b7e" })} onChanged={() => {}} nextHue={() => 0} />);
  screen.getByText("At startup Linux looks for UUID=0b7e, and no file system in the image has it.");
});

it("lists the file systems a check read back from the files of the image", () => {
  serve([{ running: false, drill: never }]);
  render(<DrillCards set={withImage({ at: 1, ok: true, found: { sample: 8, mounts: 2, kernel: "6.1.0", fileSets: 2, files: 64 } })} onChanged={() => {}} nextHue={() => 0} />);
  screen.getByText(en["disks.drill.found.fileSets"].split("|")[1].replace("other=", "").replace("{n}", "2"));
});

it("names a file system whose files a check couldn't read back", () => {
  serve([{ running: false, drill: never }]);
  render(<DrillCards set={withImage({ at: 1, ok: false, problem: "file-set", subject: "/home" })} onChanged={() => {}} nextHue={() => 0} />);
  screen.getByText(en["disks.drill.problem.file-set"].replace("{subject}", "/home"));
});

it("shows what a check of the image just found", async () => {
  const drill: DiskDrill = { at: 2, ok: false, problem: "kernel", subject: "6.1.0" };
  serve([{ running: false, drill: never }], { ok: false, drill, reason: "damaged" });
  const changed: DiskSet[] = [];
  render(<DrillCards set={set} onChanged={(next) => changed.push(next)} nextHue={() => 0} />);
  fireEvent.click(screen.getByRole("button", { name: en["disks.drill.imageRun"] }));
  await vi.waitFor(() => expect(changed.at(-1)?.drills.image).toEqual(drill));
});
