// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { GroupState } from "../../../lib/api";
import { I18nProvider, en, useT } from "../../../lib/i18n";
import { ToastProvider } from "../../../lib/toast";

const setRelay = vi.fn((_patch: unknown) => Promise.resolve({ ok: false }));

vi.mock("../../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../../lib/api")>()),
  setRelay: (patch: unknown) => setRelay(patch),
}));

const { RelayCard } = await import("./RelayCard");

const GROUP = {
  ok: true,
  active: true,
  instanceId: "me",
  name: "Tower",
  passwordSet: true,
  members: [],
  away: [],
  settling: false,
  relay: { mode: "own", url: "", projectUrl: "https://relay.bombvault.org", connected: false, fortress: false, serve: false, serveClients: 0 },
  joinedAgo: 0,
  memberSeen: false,
  createdHere: true,
  waiting: [],
} as unknown as GroupState;

function Harness() {
  const { t } = useT();
  return <RelayCard group={GROUP} stage="alone" onGroup={() => undefined} onRefresh={() => undefined} t={t} />;
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  setRelay.mockClear();
});

it("saves an address typed just before the page is left", async () => {
  const view = render(
    <I18nProvider>
      <ToastProvider>
        <Harness />
      </ToastProvider>
    </I18nProvider>
  );
  vi.useFakeTimers();
  fireEvent.change(screen.getByLabelText(en["relay.addressLabel"]), { target: { value: "https://relay.example.org" } });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(300);
  });
  view.unmount();
  expect(setRelay).toHaveBeenCalledWith({ url: "https://relay.example.org" });
});
