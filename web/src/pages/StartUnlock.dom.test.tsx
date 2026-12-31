// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { en } from "../lib/i18n";
import { renderWithProviders } from "../lib/placement.testsupport";

const api = vi.hoisted(() => ({ getAuth: vi.fn(), openStart: vi.fn() }));
const signIn = vi.hoisted(() => ({ login: vi.fn() }));

vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  ...api,
}));
vi.mock("../lib/signInKit", () => ({ signIn }));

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
  signIn.login.mockReset().mockResolvedValue({ ok: true, value: {} });
  renderWithProviders(<StartUnlock onOpen={onOpen} />);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("settings from another machine", () => {
  it("stands in the same picture as the sign-in page that follows", () => {
    expect(document.querySelector<HTMLElement>(".glim-signin")?.dataset.scene).toBe("grains");
  });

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

  it("signs in with the password that opened them", async () => {
    let done: (r: unknown) => void = () => undefined;
    signIn.login.mockReturnValue(new Promise((resolve) => (done = resolve)));
    await type("Kaiserschmarrn26");
    api.getAuth.mockResolvedValue({ ok: true, enabled: true, authed: false });
    await settle(600);
    expect(signIn.login).toHaveBeenCalledWith("Kaiserschmarrn26");
    expect(onOpen).not.toHaveBeenCalled();
    await act(async () => done({ ok: true, value: {} }));
    expect(onOpen).toHaveBeenCalled();
  });

  it("leaves the sign-in to its page after a recovery code", async () => {
    await type("k7m2q-9xw4t-hb3nc-58rvd");
    api.getAuth.mockResolvedValue({ ok: true, enabled: true, authed: false });
    await settle(600);
    expect(signIn.login).not.toHaveBeenCalled();
    expect(onOpen).toHaveBeenCalled();
  });

  it("asks for no sign-in where none is needed", async () => {
    await type("Kaiserschmarrn26");
    api.getAuth.mockResolvedValue({ ok: true, enabled: false, authed: false });
    await settle(600);
    expect(signIn.login).not.toHaveBeenCalled();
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
