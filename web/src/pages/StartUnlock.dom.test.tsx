// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { en } from "../lib/i18n";
import { renderWithProviders } from "../lib/placement.testsupport";

const api = vi.hoisted(() => ({ getAuth: vi.fn(), openStart: vi.fn() }));

vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  ...api,
}));

const { StartUnlock } = await import("./StartUnlock");

const onOpen = vi.fn();
const settle = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)));

async function type(secret: string) {
  fireEvent.change(screen.getByLabelText(en["startLock.secret"]), { target: { value: secret } });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: en["startLock.open"] }));
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  onOpen.mockReset();
  api.getAuth.mockReset().mockResolvedValue({ ok: true, enabled: false, authed: false, waitsForKey: true });
  api.openStart.mockReset().mockResolvedValue({ ok: true });
  renderWithProviders(<StartUnlock onOpen={onOpen} />);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("settings from another machine", () => {
  it("opens the app once the server has started", async () => {
    expect(screen.getByText(en["startLock.waiting"])).toBeTruthy();
    await type("a code");
    expect(api.openStart).toHaveBeenCalledWith("a code");
    api.getAuth.mockRejectedValueOnce(new Error("no answer"));
    await settle(600);
    expect(onOpen).not.toHaveBeenCalled();
    api.getAuth.mockResolvedValue({ ok: true, enabled: true, authed: false });
    await settle(1200);
    expect(onOpen).toHaveBeenCalled();
  });

  it("says so when the secret opens nothing", async () => {
    api.openStart.mockResolvedValue({ ok: false, code: "startSecret" });
    await type("a guess");
    await settle(100);
    expect(screen.getByText(en["startLock.wrong"])).toBeTruthy();
    expect(onOpen).not.toHaveBeenCalled();
  });

  it("says how long to wait when too many people are trying", async () => {
    api.openStart.mockResolvedValue({ ok: false, code: "startBusy", retry: 5 });
    await type("a code");
    await settle(100);
    expect(screen.getByText(en["signin.errors.throttled"].replace("{retry}", "5"))).toBeTruthy();
  });

  it("goes on when somebody else opened them", async () => {
    api.getAuth.mockResolvedValue({ ok: true, enabled: true, authed: false });
    await settle(5100);
    expect(onOpen).toHaveBeenCalled();
  });
});
