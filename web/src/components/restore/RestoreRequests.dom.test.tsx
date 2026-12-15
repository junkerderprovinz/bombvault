// @vitest-environment jsdom
// Nothing is restored until a person answers here, so the cases that matter
// are the second click before an approval and the refusal of a request that
// was answered elsewhere in the meantime.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en } from "../../lib/i18n";
import type { RestoreRequestView } from "../../lib/api";
import { RestoreRequests, checkRequestOf } from "./RestoreRequests";

const listRestoreRequests = vi.fn();
const approveRestoreRequest = vi.fn();
const declineRestoreRequest = vi.fn();

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    listRestoreRequests: () => listRestoreRequests(),
    approveRestoreRequest: (...a: unknown[]) => approveRestoreRequest(...a),
    declineRestoreRequest: (...a: unknown[]) => declineRestoreRequest(...a),
  };
});

vi.mock("../../lib/useRestoreCheck", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/useRestoreCheck")>();
  return { ...actual, useRestoreCheck: () => ({ state: { phase: "idle" }, ready: true, recheck: () => {} }) };
});

const pushed: { message: string; severity?: string }[] = [];
vi.mock("../../lib/toast", () => ({
  useToast: () => ({ push: (message: string, severity?: string) => pushed.push({ message, severity }) }),
}));

const request: RestoreRequestView = {
  id: "r1",
  state: "pending",
  domain: "containers",
  item: "plex",
  itemId: "plex",
  restorePoint: "deadbeef12345678",
  target: "replace",
  backupFirst: true,
  keyLabel: "Desktop",
  createdAt: 1_700_000_000,
  expiresAt: 1_700_086_400,
};

const t = (key: keyof typeof en) => en[key];

function renderRequests(openId?: string) {
  return render(
    <MemoryRouter>
      <RestoreRequests t={t as never} openId={openId} />
    </MemoryRouter>
  );
}

beforeEach(() => {
  pushed.length = 0;
  listRestoreRequests.mockResolvedValue({ ok: true, requests: [request] });
  approveRestoreRequest.mockResolvedValue({ ok: true });
  declineRestoreRequest.mockResolvedValue({ ok: true });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("RestoreRequests", () => {
  it("renders nothing while no request waits", async () => {
    listRestoreRequests.mockResolvedValue({ ok: true, requests: [] });
    const { container } = renderRequests();
    await waitFor(() => expect(listRestoreRequests).toHaveBeenCalled());
    expect(container.textContent).toBe("");
  });

  it("lists a waiting request with the key that asked", async () => {
    renderRequests();
    expect(await screen.findByText("Desktop asks to restore plex")).toBeTruthy();
  });

  it("approves only after the second click", async () => {
    renderRequests("r1");
    const first = await screen.findByRole("button", { name: en["restoreRequest.approve"] });
    fireEvent.click(first);
    expect(approveRestoreRequest).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: en["restoreRequest.approveQuestion"] }));
    await waitFor(() => expect(approveRestoreRequest).toHaveBeenCalledWith("r1"));
  });

  it("declines with one click", async () => {
    renderRequests("r1");
    fireEvent.click(await screen.findByRole("button", { name: en["restoreRequest.decline"] }));
    await waitFor(() => expect(declineRestoreRequest).toHaveBeenCalledWith("r1"));
    expect(approveRestoreRequest).not.toHaveBeenCalled();
  });

  it("says so when the request was answered in the meantime", async () => {
    approveRestoreRequest.mockResolvedValue({ ok: false, code: "restore-request-settled", error: "settled" });
    renderRequests("r1");
    fireEvent.click(await screen.findByRole("button", { name: en["restoreRequest.approve"] }));
    fireEvent.click(screen.getByRole("button", { name: en["restoreRequest.approveQuestion"] }));
    await waitFor(() => expect(pushed.at(-1)?.message).toBe(en["restoreRequest.settled"]));
  });
});

describe("checkRequestOf", () => {
  it("asks for a copy beside the original and leaves the safety backup out", () => {
    expect(checkRequestOf({ ...request, target: "beside" })).toEqual({
      kind: "container",
      name: "plex",
      snapshotId: "deadbeef12345678",
      source: "local",
      target: "beside",
    });
  });

  it("names a folder set by its id", () => {
    expect(checkRequestOf({ ...request, domain: "files", item: "Docs", itemId: "docs" }).name).toBe("docs");
  });
});
