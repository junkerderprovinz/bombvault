// @vitest-environment jsdom
// Whole-disk images need a helper with administrator rights. Until it is set
// up, the card says why and sets it up after the system's own prompt. A
// turned down prompt, a failed setup and an account that is no administrator
// each get their own words, and once the helper runs the card steps aside.
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en } from "../../lib/i18n";
import { ImagerCard } from "./ImagerCard";

const toasts = vi.hoisted(() => [] as string[]);
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: (text: string) => toasts.push(text) }) }));

function serve(state: object, install: object = { ok: true, state: "ready" }) {
  const asked: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      asked.push(`${init?.method ?? "GET"} ${url}`);
      return new Response(JSON.stringify(init?.method === "POST" ? install : { ok: true, ...state }));
    }),
  );
  return asked;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  toasts.length = 0;
});

it("explains the helper and sets it up after the prompt", async () => {
  const asked = serve({ state: "missing", os: "windows" });
  const ready = vi.fn();
  render(<ImagerCard onReady={ready} />);
  expect(await screen.findByText(en["disks.imager.why"])).toBeTruthy();
  expect(screen.getByText(en["disks.imager.promptWindows"])).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: en["disks.imager.install"] }));
  await waitFor(() => expect(ready).toHaveBeenCalled());
  expect(asked).toContain("POST /api/disks/imager/install");
  expect(toasts).toEqual([en["disks.imager.ready"]]);
  expect(screen.queryByText(en["disks.imager.why"])).toBeNull();
});

it("names the password prompt on Linux", async () => {
  serve({ state: "missing", os: "linux" });
  render(<ImagerCard />);
  expect(await screen.findByText(en["disks.imager.promptLinux"])).toBeTruthy();
});

it("keeps the offer open after the prompt was turned down", async () => {
  serve({ state: "missing", os: "windows" }, { ok: false, reason: "refused", error: "turned down" });
  render(<ImagerCard />);
  fireEvent.click(await screen.findByRole("button", { name: en["disks.imager.install"] }));
  expect(await screen.findByText(en["disks.imager.refused"])).toBeTruthy();
  expect(screen.getByRole("button", { name: en["disks.imager.retry"] })).toBeTruthy();
});

it("shows why a setup failed", async () => {
  serve({ state: "missing", os: "linux" }, { ok: false, reason: "failed", error: "pkexec is missing" });
  render(<ImagerCard />);
  fireEvent.click(await screen.findByRole("button", { name: en["disks.imager.install"] }));
  expect(await screen.findByText(en["disks.imager.failed"].replace("{error}", "pkexec is missing"))).toBeTruthy();
  expect(screen.getByRole("button", { name: en["disks.imager.retry"] })).toBeTruthy();
});

it("sends an account that is no administrator to one, without a button", async () => {
  serve({ state: "admins-only", os: "windows" });
  render(<ImagerCard />);
  expect(await screen.findByText(en["disks.imager.adminsOnly"])).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

it("stays away while the helper runs or the system needs none", async () => {
  for (const state of ["ready", "unsupported"]) {
    const asked = serve({ state, os: "linux" });
    const { container } = render(<ImagerCard />);
    await waitFor(() => expect(asked).toContain("GET /api/disks/imager"));
    expect(container.textContent).toBe("");
    cleanup();
  }
});
