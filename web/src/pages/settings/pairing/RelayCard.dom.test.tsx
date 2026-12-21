// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { fill } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import type { GroupState } from "../../../lib/api";
import { I18nProvider } from "../../../lib/i18n";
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
  relay: { mode: "own", url: "", projectUrl: "https://relay.bombvault.org", connected: false, fortress: false, serve: false, serveUrl: "", canServe: true, serveClients: 0 },
  joinedAgo: 0,
  memberSeen: false,
  createdHere: true,
  waiting: [],
} as unknown as GroupState;

function Harness() {
  return <RelayCard group={GROUP} onGroup={() => undefined} onRefresh={() => undefined} />;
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
  fireEvent.change(document.querySelector("[data-relay=address] input")!, { target: { value: "https://relay.example.org" } });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(300);
  });
  view.unmount();
  expect(setRelay).toHaveBeenCalledWith({ url: "https://relay.example.org" });
});

type Relay = GroupState["relay"];

function show(relay: Partial<Relay> = {}) {
  const group = { ...GROUP, relay: { ...GROUP.relay, mode: "project", connected: true, ...relay } } as GroupState;
  return render(
    <I18nProvider>
      <ToastProvider>
        <RelayCard group={group} onGroup={() => undefined} onRefresh={() => undefined} />
      </ToastProvider>
    </I18nProvider>
  );
}

const serveField = () => screen.queryByRole("textbox", { name: relayCardText("en").serveAddress });
const visitAt = (url: string) => vi.stubGlobal("location", new URL(url));

it("asks on the relay card where this instance is reached from outside, only while it is the relay", () => {
  show();
  expect(serveField()).toBeNull();
  cleanup();
  show({ serve: true, serveUrl: "https://tower.example.org" });
  expect((serveField() as HTMLInputElement).value).toBe("https://tower.example.org");
  expect(serveField()!.closest('[data-glim="RelayCard"]')).toBeTruthy();
  expect(document.querySelectorAll(".glim-notch-card, .glim-card")).toHaveLength(1);
});

it("saves the address from outside on its own and says why one is refused", async () => {
  vi.useFakeTimers();
  setRelay.mockResolvedValueOnce({ ok: false, error: "this is not a relay address" } as never);
  show({ serve: true });
  fireEvent.change(serveField()!, { target: { value: "ftp://tower" } });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(900);
  });
  expect(setRelay.mock.calls).toEqual([[{ serveUrl: "ftp://tower" }]]);
  expect(screen.getByText("this is not a relay address")).toBeTruthy();
});

it("promises that the others switch over only once they have an address", () => {
  const promise = relayCardText("en").instanceSentence;
  show({ serve: true });
  expect(screen.queryByText(promise)).toBeNull();
  expect(screen.getByText(relayCardText("en").serveUnset)).toBeTruthy();
  expect(screen.getByRole("status").textContent).toBe(relayCardText("en").okProject);
  cleanup();
  show({ serve: true, serveUrl: "https://tower.example.org" });
  expect(screen.getByText(promise)).toBeTruthy();
  expect(screen.getByRole("status").textContent).toBe(relayCardText("en").okInstance);
});

it("warns about an address from outside without TLS", () => {
  show({ serve: true, serveUrl: "http://tower.example.org" });
  expect(screen.getByText(relayCardText("en").plaintextWarning)).toBeTruthy();
});

it.each([
  ["https://tower.example.org", { serve: true, serveUrl: "https://tower.example.org" }],
  ["https://192.168.1.5:3443", { serve: true }],
  ["http://tower.example.org", { serve: true }],
])("picking this instance at %s fills in an address the others can use", (url, want) => {
  visitAt(url);
  show();
  fireEvent.click(screen.getByRole("radio", { name: relayCardText("en").instance }));
  expect(setRelay).toHaveBeenCalledWith(want);
  vi.unstubAllGlobals();
});

it("keeps the address this instance served at before", () => {
  visitAt("https://other.example.org");
  show({ serveUrl: "https://tower.example.org" });
  fireEvent.click(screen.getByRole("radio", { name: relayCardText("en").instance }));
  expect(setRelay).toHaveBeenCalledWith({ serve: true });
  vi.unstubAllGlobals();
});

it("names the instance of the group whose relay this one follows", () => {
  show({ follows: "attic" });
  expect(screen.getByRole("status").textContent).toBe(fill(relayCardText("en").okFollowed, { name: "attic" }));
});

it("offers no relay of its own on an instance nobody reaches", () => {
  show({ canServe: false });
  expect(screen.queryByRole("radio", { name: relayCardText("en").instance })).toBeNull();
});
