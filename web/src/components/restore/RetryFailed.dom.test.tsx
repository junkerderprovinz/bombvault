// @vitest-environment jsdom
/**
 * The offer to restore the failed entries of a restore of several again: it
 * shows only when something failed, counts and names what it will retry, says
 * why when the server refuses, and restores with the options the entries were
 * first started with.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";

import type { RestoreBatch, Run } from "../../lib/api";
import { I18nProvider, en } from "../../lib/i18n";
import type { RestoreChoice } from "./restoreJob";

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return {
    ...actual,
    retryRestoreBatch: vi.fn(),
    getRestoreBatchForRun: vi.fn(),
    setRestoreBatchItem: vi.fn(async () => ({ ok: true })),
    restore: vi.fn(),
    listRuns: vi.fn(),
    cancelRestore: vi.fn(),
    openedAsPairedPhone: vi.fn(() => false),
  };
});

const api = await import("../../lib/api");
const retryRestoreBatch = vi.mocked(api.retryRestoreBatch);
const getRestoreBatchForRun = vi.mocked(api.getRestoreBatchForRun);
const restore = vi.mocked(api.restore);
const listRuns = vi.mocked(api.listRuns);

const { RetryFailed, useRetryForRun } = await import("./RetryFailed");

/** Stands in for a host that puts the retry among its own actions. */
function RetryFailedForRun({ runId }: { runId: string }) {
  const { button, isRetry, retryWindow } = useRetryForRun(runId);
  return (
    <>
      {isRetry && <p>{en["restoreRetry.of"]}</p>}
      {button}
      {retryWindow}
    </>
  );
}

window.matchMedia = ((query: string) => ({
  matches: true,
  media: query,
  onchange: null,
  addListener: () => {},
  removeListener: () => {},
  addEventListener: () => {},
  removeEventListener: () => {},
  dispatchEvent: () => false,
})) as unknown as typeof window.matchMedia;

class NoopEventSource {
  onmessage: unknown = null;
  close() {}
}

function choiceOf(id: string, where: RestoreChoice["where"]): RestoreChoice {
  return {
    kind: "container",
    id,
    snapshotId: `${id}-snap`,
    source: "local",
    what: "all",
    where,
    paths: [],
    folder: "",
    leaveStopped: false,
    withoutRuntime: false,
    backupFirst: false,
  };
}

function retryBatch(ids: string[], where: RestoreChoice["where"] = "beside"): RestoreBatch {
  return {
    id: "retry-1",
    createdAt: 0,
    retryOf: "first",
    items: ids.map((id, idx) => ({
      idx,
      label: id,
      choice: JSON.stringify({ choice: choiceOf(id, where), runTarget: id, progressKey: `container:${id}` }),
      outcome: "waiting",
      error: "",
      runId: "",
    })),
  };
}

function show(ui: React.ReactElement) {
  return render(<I18nProvider>{ui}</I18nProvider>);
}

beforeEach(() => {
  localStorage.clear();
  localStorage.setItem("bv-lang", "en");
  vi.stubGlobal("EventSource", NoopEventSource);
  listRuns.mockResolvedValue({ ok: true, runs: [] });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

describe("the retry offer", () => {
  it("is not there when nothing failed", () => {
    show(<RetryFailed batchId="first" labels={[]} />);
    expect(screen.queryByTestId("restore-retry")).toBeNull();
  });

  it("counts the failed entries and names them", () => {
    show(<RetryFailed batchId="first" labels={["plex", "sonarr"]} />);
    expect(screen.getByRole("button", { name: "Retry failed (2)" })).toBeTruthy();
    expect(screen.getByText("To retry: plex, sonarr")).toBeTruthy();
  });

  it("says which restore points are gone and starts nothing", async () => {
    retryRestoreBatch.mockResolvedValue({
      ok: false,
      error: "the restore point is gone for plex",
      missing: [{ idx: 0, label: "plex", error: "snapshot aaaa1111 not found" }],
    });
    show(<RetryFailed batchId="first" labels={["plex"]} />);
    fireEvent.click(screen.getByRole("button", { name: "Retry failed (1)" }));
    await screen.findByText("plex: snapshot aaaa1111 not found");
    expect(restore).not.toHaveBeenCalled();
  });

  it("restores the entries again with the choices they were started with", async () => {
    retryRestoreBatch.mockResolvedValue({ ok: true, batch: retryBatch(["plex"]), retryable: 0 });
    let runs: Run[] = [];
    listRuns.mockImplementation(async () => ({ ok: true, runs }));
    restore.mockImplementation(async (name) => {
      runs = [{ id: "r1", kind: "restore", domain: "container", target: name, status: "success" } as Run];
      return { ok: true, started: true };
    });
    show(<RetryFailed batchId="first" labels={["plex"]} />);
    fireEvent.click(screen.getByRole("button", { name: "Retry failed (1)" }));
    fireEvent.click(await screen.findByRole("button", { name: `${en["snapshots.restore"]} · 1` }));
    await waitFor(() => expect(restore).toHaveBeenCalledTimes(1), { timeout: 4000 });
    expect(restore).toHaveBeenCalledWith("plex", "plex-snap", true, "local", false, false, { target: "beside" });
    await waitFor(() => expect(screen.getByTestId("restore-retry-entry").dataset.outcome).toBe("done"), { timeout: 8000 });
    expect(api.setRestoreBatchItem).toHaveBeenCalledWith("retry-1", 0, "done", "", "r1");
  });

  it("asks on the start button before it replaces an original again", async () => {
    retryRestoreBatch.mockResolvedValue({ ok: true, batch: retryBatch(["plex"], "replace"), retryable: 0 });
    restore.mockResolvedValue({ ok: false, error: "refused" });
    show(<RetryFailed batchId="first" labels={["plex"]} />);
    fireEvent.click(screen.getByRole("button", { name: "Retry failed (1)" }));
    fireEvent.click(await screen.findByRole("button", { name: `${en["snapshots.restore"]} · 1` }));
    expect(screen.getByText(en["restoreMany.replaceWarn"])).toBeTruthy();
    expect(restore).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: /Really replace 1 original\?/ }));
    await waitFor(() => expect(restore).toHaveBeenCalledTimes(1), { timeout: 4000 });
  });

  it("explains a retried entry that fails again by its error code", async () => {
    retryRestoreBatch.mockResolvedValue({ ok: true, batch: retryBatch(["plex"]), retryable: 0 });
    let runs: Run[] = [];
    listRuns.mockImplementation(async () => ({ ok: true, runs }));
    restore.mockImplementation(async (name) => {
      runs = [
        { id: "r1", kind: "restore", domain: "container", target: name, status: "failed", error: "no space left on device", errorCode: "disk-full" } as Run,
      ];
      return { ok: true, started: true };
    });
    show(<RetryFailed batchId="first" labels={["plex"]} />);
    fireEvent.click(screen.getByRole("button", { name: "Retry failed (1)" }));
    fireEvent.click(await screen.findByRole("button", { name: `${en["snapshots.restore"]} · 1` }));
    expect(await screen.findByText(en["errorCode.disk-full.what"], {}, { timeout: 8000 })).toBeTruthy();
  });
});

describe("the offer on a run", () => {
  function batchWith(outcomes: RestoreBatch["items"][number]["outcome"][], retryOf = ""): RestoreBatch {
    return {
      id: "first",
      createdAt: 0,
      retryOf,
      items: outcomes.map((outcome, idx) => ({ idx, label: `entry ${idx}`, choice: "", outcome, error: "", runId: `r${idx}` })),
    };
  }

  it("shows the count of failed and cancelled entries of its restore", async () => {
    getRestoreBatchForRun.mockResolvedValue({ ok: true, batch: batchWith(["done", "failed", "cancelled", "skipped"]), retryable: 2 });
    show(<RetryFailedForRun runId="r1" />);
    expect(await screen.findByRole("button", { name: "Retry failed (2)" })).toBeTruthy();
  });

  it("shows nothing for a run of a single restore", async () => {
    getRestoreBatchForRun.mockResolvedValue({ ok: false, error: "no such restore" });
    show(<RetryFailedForRun runId="r9" />);
    await waitFor(() => expect(getRestoreBatchForRun).toHaveBeenCalled());
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows nothing once every entry was restored", async () => {
    getRestoreBatchForRun.mockResolvedValue({ ok: true, batch: batchWith(["done", "done"]), retryable: 0 });
    show(<RetryFailedForRun runId="r1" />);
    await waitFor(() => expect(getRestoreBatchForRun).toHaveBeenCalled());
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says that the restore retried an earlier one", async () => {
    getRestoreBatchForRun.mockResolvedValue({ ok: true, batch: batchWith(["failed"], "earlier"), retryable: 1 });
    show(<RetryFailedForRun runId="r0" />);
    expect(await screen.findByText(en["restoreRetry.of"])).toBeTruthy();
  });
});
