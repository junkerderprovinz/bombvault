// @vitest-environment jsdom
// The guide sets the protected folder up in one go and then proves it: a
// delete of a backup file and a delete of a snapshot have to be refused.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { I18nProvider, en } from "../../lib/i18n";

const ADDRESS = "http://127.0.0.1:24731";

const vault = { state: "missing" as "ready" | "missing" | "unsupported" | "occupied", reason: "", free: { ok: true, freed: 0 } as Record<string, unknown>, installs: 0, installAnswer: { ok: true, state: "ready" } as Record<string, unknown> };
const calls: string[] = [];
let filesPath = "";
let folder: Record<string, unknown> = { ok: true, protected: true };
let server: Record<string, unknown> = { ok: true, testable: true, protected: true };
let existing: { id: string; repo: string }[] = [];

vi.mock("../../lib/vault", () => ({
  getVault: () => Promise.resolve({ ok: true, state: vault.state, address: ADDRESS, reason: vault.reason || undefined }),
  freeVault: () => {
    calls.push("free");
    return Promise.resolve(vault.free);
  },
  installVault: () => {
    calls.push("install");
    vault.installs++;
    if (vault.installAnswer.ok) vault.state = "ready";
    return Promise.resolve(vault.installAnswer);
  },
  testVault: () => {
    calls.push("folder test");
    return Promise.resolve(folder);
  },
}));

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    getSettings: () => Promise.resolve({ ok: true, settings: { filesPath }, platform: "desktop" }),
    listDestinations: () => Promise.resolve({ ok: true, destinations: existing }),
    createDestination: (d: { provider: string; settings: Record<string, string>; immutable?: boolean }) => {
      calls.push(`create ${d.provider} ${d.settings.url} immutable=${d.immutable}`);
      return Promise.resolve({ ok: true, destination: { id: "v1", repo: `rest:${d.settings.url}` } });
    },
    moveOwnFolders: (req: { domains: string[]; location?: string; copyOver: boolean }) => {
      calls.push(`move ${req.domains.join(",")} to ${req.location} copy=${req.copyOver}`);
      filesPath = `rest:${ADDRESS}/files`;
      return Promise.resolve({ ok: true, steps: [] });
    },
    primaryRemoteTamperTest: (domain: string) => {
      calls.push(`server test ${domain}`);
      return Promise.resolve(server);
    },
  };
});

const { RansomwareGuide } = await import("./RansomwareGuide");

async function show() {
  await act(async () => {
    render(
      <I18nProvider>
        <RansomwareGuide hueIndex={0} />
      </I18nProvider>
    );
  });
}

function press(name: string) {
  return act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });
}

beforeEach(() => {
  vault.state = "missing";
  vault.reason = "";
  vault.free = { ok: true, freed: 0 };
  vault.installs = 0;
  vault.installAnswer = { ok: true, state: "ready" };
  filesPath = "";
  folder = { ok: true, protected: true };
  server = { ok: true, testable: true, protected: true };
  existing = [];
  calls.length = 0;
});

afterEach(cleanup);

it("shows nothing where the system offers no protected folder", async () => {
  vault.state = "unsupported";
  await show();
  expect(screen.queryByText(en["ransom.title"])).toBeNull();
});

it("sets the folder up, adds it as an append-only location and moves the folder backups there", async () => {
  await show();
  await press(en["ransom.turnOn"]);
  await waitFor(() => expect(calls).toContain(`move files to destination:v1 copy=true`));
  expect(calls).toEqual(["install", `create rest ${ADDRESS} immutable=true`, "move files to destination:v1 copy=true"]);
});

it("uses the location it added before instead of adding another", async () => {
  vault.state = "ready";
  existing = [{ id: "old", repo: `rest:${ADDRESS}` }];
  await show();
  await press(en["ransom.turnOn"]);
  await waitFor(() => expect(calls).toContain("move files to destination:old copy=true"));
  expect(calls.some((c) => c.startsWith("create") || c === "install")).toBe(false);
});

it("leaves everything as it is when the administrator prompt is turned down", async () => {
  vault.installAnswer = { ok: false, reason: "refused", error: "turned down" };
  await show();
  await press(en["ransom.turnOn"]);
  await screen.findByText(en["ransom.refused"]);
  expect(calls).toEqual(["install"]);
});

it("tries both deletes and passes when both are refused", async () => {
  vault.state = "ready";
  filesPath = `rest:${ADDRESS}/files`;
  await show();
  await screen.findByText(en["ransom.on"]);
  await press(en["ransom.test"]);
  await screen.findByText(en["ransom.testPassed"]);
  expect(calls).toEqual(["folder test", "server test files"]);
});

it("fails when the folder lets a delete through, without asking the server", async () => {
  vault.state = "ready";
  filesPath = `rest:${ADDRESS}/files`;
  folder = { ok: true, protected: false };
  await show();
  await press(en["ransom.test"]);
  await screen.findByText(en["ransom.folderOpen"]);
  expect(calls).toEqual(["folder test"]);
});

it("fails with the server's reason when it accepts a delete", async () => {
  vault.state = "ready";
  filesPath = `rest:${ADDRESS}/files`;
  server = { ok: true, testable: true, protected: false, detail: "the server accepted a delete (HTTP 200)" };
  await show();
  await press(en["ransom.test"]);
  await screen.findByText("the server accepted a delete (HTTP 200)");
});

it("says so when the service stopped while the backups still point at it", async () => {
  filesPath = `rest:${ADDRESS}/files`;
  await show();
  await screen.findByText(en["ransom.stopped"]);
  expect(screen.queryByRole("button", { name: en["ransom.test"] })).toBeNull();
});

it("warns when another program holds the port, and offers no test", async () => {
  vault.state = "occupied";
  filesPath = `rest:${ADDRESS}/files`;
  await show();
  await screen.findByText(en["ransom.occupied"]);
  expect(screen.queryByRole("button", { name: en["ransom.test"] })).toBeNull();
});

it("says the same when the install finds the port held", async () => {
  vault.installAnswer = { ok: false, reason: "occupied", error: "another program" };
  await show();
  await press(en["ransom.turnOn"]);
  await screen.findByText(en["ransom.occupied"]);
  expect(calls).toEqual(["install"]);
});

it("says why a stopped folder stopped", async () => {
  vault.state = "missing";
  vault.reason = "listen tcp 127.0.0.1:24731: bind: forbidden";
  filesPath = `rest:${ADDRESS}/files`;
  await show();
  expect(screen.getByText(en["ransom.stoppedWhy"].replace("{reason}", vault.reason))).toBeTruthy();
});

it("keeps quiet about a reason it does not have", async () => {
  vault.state = "missing";
  filesPath = `rest:${ADDRESS}/files`;
  await show();
  expect(screen.queryByText(/Why it stopped/)).toBeNull();
});

async function freeUp() {
  await press(en["ransom.free"]);
  const buttons = screen.getAllByRole("button", { name: en["ransom.free"] });
  await act(async () => {
    fireEvent.click(buttons[buttons.length - 1]);
  });
}

it("offers to free up space only while protection is on", async () => {
  vault.state = "ready";
  await show();
  expect(screen.queryByRole("button", { name: en["ransom.free"] })).toBeNull();
});

it("frees up space after a second confirmation and says how much", async () => {
  vault.state = "ready";
  filesPath = `rest:${ADDRESS}/files`;
  vault.free = { ok: true, freed: 3 * 1024 * 1024 };
  await show();
  await press(en["ransom.free"]);
  expect(calls).not.toContain("free");
  const buttons = screen.getAllByRole("button", { name: en["ransom.free"] });
  await act(async () => {
    fireEvent.click(buttons[buttons.length - 1]);
  });
  await waitFor(() => expect(calls).toContain("free"));
  await waitFor(() => expect(screen.getByText(/^Freed 3/)).toBeTruthy());
});

it("says so when there was nothing to free", async () => {
  vault.state = "ready";
  filesPath = `rest:${ADDRESS}/files`;
  await show();
  await freeUp();
  await waitFor(() => expect(screen.getByText(en["ransom.freedNone"])).toBeTruthy());
});

it("reports a turned down administrator prompt and a failed run", async () => {
  vault.state = "ready";
  filesPath = `rest:${ADDRESS}/files`;
  vault.free = { ok: false, reason: "refused", error: "no" };
  await show();
  await freeUp();
  await waitFor(() => expect(screen.getByText(en["ransom.refused"])).toBeTruthy());
  vault.free = { ok: false, reason: "failed", error: "restic failed" };
  await freeUp();
  await waitFor(() => expect(screen.getByText(en["ransom.freeFailed"].replace("{reason}", "restic failed"))).toBeTruthy());
});
