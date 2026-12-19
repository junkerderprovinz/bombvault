// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { en, I18nProvider } from "../../lib/i18n";

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, getAndroidWifi: vi.fn(), backUpAndroidWifi: vi.fn(), restoreAndroidWifi: vi.fn() };
});
vi.mock("../../lib/toast", () => ({ useToast: () => ({ push: vi.fn() }) }));

const api = await import("../../lib/api");
const { WifiCard } = await import("./WifiCard");

function mount(root = true, running = false) {
  render(
    <I18nProvider>
      <WifiCard root={root} running={running} onStarted={() => {}} />
    </I18nProvider>,
  );
}

describe("WifiCard", () => {
  beforeEach(() => {
    vi.mocked(api.getAndroidWifi).mockResolvedValue({ ok: true, root: true, saved: 3, lastBackup: 0 });
    vi.mocked(api.backUpAndroidWifi).mockResolvedValue({ ok: true });
    vi.mocked(api.restoreAndroidWifi).mockResolvedValue({ ok: true });
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("counts the saved networks and says no backup exists yet", async () => {
    mount();
    expect(await screen.findByText(/3/)).toBeTruthy();
    expect(screen.getByText(en["android.wifi.never"])).toBeTruthy();
  });

  it("starts a backup", async () => {
    mount();
    fireEvent.click(await screen.findByRole("button", { name: en["android.wifi.backUp"] }));
    await waitFor(() => expect(api.backUpAndroidWifi).toHaveBeenCalled());
  });

  it("asks twice before it restores", async () => {
    vi.mocked(api.getAndroidWifi).mockResolvedValue({ ok: true, root: true, saved: 3, lastBackup: 1700000000 });
    mount();
    fireEvent.click(await screen.findByRole("button", { name: en["android.wifi.restore"] }));
    expect(api.restoreAndroidWifi).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: en["android.wifi.restoreAsk"] }));
    await waitFor(() => expect(api.restoreAndroidWifi).toHaveBeenCalled());
  });

  it("keeps restore off while there is no backup", async () => {
    mount();
    const restore = (await screen.findByRole("button", { name: en["android.wifi.restore"] })) as HTMLButtonElement;
    expect(restore.disabled).toBe(true);
  });

  it("keeps both buttons off without root", async () => {
    mount(false);
    const backUp = (await screen.findByRole("button", { name: en["android.wifi.backUp"] })) as HTMLButtonElement;
    expect(backUp.disabled).toBe(true);
    expect((screen.getByRole("button", { name: en["android.wifi.restore"] }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("names the last backup", async () => {
    vi.mocked(api.getAndroidWifi).mockResolvedValue({ ok: true, root: true, saved: 1, lastBackup: Math.floor(Date.now() / 1000) - 7200 });
    mount();
    await waitFor(() => expect(screen.queryByText(en["android.wifi.never"])).toBeNull());
  });
});
