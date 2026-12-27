// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { ApiError, listFleetPeers, pollFleetPeer, type FleetPeer } from "../../lib/api";
import { I18nProvider } from "../../lib/i18n";

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  getGroup: vi.fn(async () => ({ ok: true, name: "tower", selfAddress: "https://tower:3443", members: [], away: [], settling: false })),
  getHealth: vi.fn(async () => ({ ok: true, version: "10.5.3" })),
  getStatus: vi.fn(async () => {
    throw new ApiError(500, "database is locked");
  }),
  listFleetPeers: vi.fn(async () => ({ ok: true, peers: [] })),
  pollFleetPeer: vi.fn(),
}));

const { useInstances } = await import("./useInstances");

beforeEach(() => {
  vi.stubGlobal("fetch", vi.fn(async () => new Response("{}", { status: 404 })));
});

afterEach(() => {
  vi.unstubAllGlobals();
});

it("shows this server when its status cannot be read", async () => {
  const wrapper = ({ children }: { children: ReactNode }) => <I18nProvider>{children}</I18nProvider>;
  const { result } = renderHook(() => useInstances({ fleet: false, receiver: false, pull: false, zfs: false }), { wrapper });

  await waitFor(() => expect(result.current.self).not.toBeNull());
  expect(result.current.self).toMatchObject({ name: "tower", version: "10.5.3", domains: [] });
});

it("asks a member for its scorecard once while the answers leave it stale", async () => {
  const stale = { id: "p1", enabled: true, needsPairing: false, kind: "unraid", direct: true, relay: false, lastPollAt: 1 } as FleetPeer;
  vi.mocked(listFleetPeers).mockImplementation(async () => ({ ok: true, peers: [{ ...stale }] }));
  vi.mocked(pollFleetPeer).mockRejectedValue(new ApiError(403, "read-only"));
  const wrapper = ({ children }: { children: ReactNode }) => <I18nProvider>{children}</I18nProvider>;
  const { result } = renderHook(() => useInstances({ fleet: true, receiver: false, pull: false, zfs: false }), { wrapper });

  await waitFor(() => expect(result.current.data.peers).toHaveLength(1));
  await waitFor(() => expect(listFleetPeers).toHaveBeenCalledTimes(2));
  await new Promise((r) => setTimeout(r, 50));
  expect(pollFleetPeer).toHaveBeenCalledTimes(1);
});
