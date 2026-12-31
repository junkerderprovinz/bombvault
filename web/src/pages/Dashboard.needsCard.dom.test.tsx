// @vitest-environment jsdom
// The card of what needs the person: one row per thing, each with the action
// that settles it.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";

import { useLocation } from "react-router-dom";

import { findingWhen } from "../components/anomalies/FindingLine";
import * as api from "../lib/api";
import { ATTENTION_CHANGED_EVENT } from "../lib/attention";
import { en } from "../lib/i18n";
import type { Need } from "../lib/needs";
import { formatRecent } from "../lib/reltime";
import { NeedsCard } from "./overview/NeedsCard";
import { DAY, NOW, failedCopy, finding, item, location, resetServer, run, server } from "./overview/overview.testsupport";
import { inApp } from "./overview/overviewApp.testsupport";

vi.mock("../lib/api", async (importOriginal) => {
  const { stagedApi } = await import("./overview/overview.testsupport");
  return stagedApi(await importOriginal<typeof import("../lib/api")>());
});

const leftOut = {
  included: false,
  lastBackup: 0,
  lastRunStatus: "",
  effectiveSchedule: { kind: "none", spec: "", reason: "excluded" },
} as const;

const setBackupDeclined = vi.mocked(api.setBackupDeclined);
const onErrors = vi.fn();
const onItemsChanged = vi.fn();

beforeEach(() => {
  resetServer();
  vi.clearAllMocks();
});

afterEach(cleanup);

function Where() {
  const { pathname, search, hash } = useLocation();
  return <output>{pathname + search + hash}</output>;
}

/** Picks an action from the row's More menu. */
function fromMore(row: ReturnType<typeof within>, name: string) {
  fireEvent.click(row.getByRole("button", { name: en["nav.more"] }));
  fireEvent.click(screen.getByRole("menuitem", { name }));
}

/** Presses an action that stands alone, because its row has no More menu. */
function press(row: ReturnType<typeof within>, name: string) {
  fireEvent.click(row.getByRole("button", { name }));
}

function renderCard(needs: Need[]) {
  render(
    inApp(
      <>
        <NeedsCard needs={needs} onErrors={onErrors} onItemsChanged={onItemsChanged} />
        <Where />
      </>
    )
  );
}

/** The Storage Box with failed copies of the containers and the flash. */
function failedBox(): Need & { is: "failedCopy" } {
  const sections = [failedCopy(), failedCopy({ domain: "flash", targetId: "t-flash" })];
  return {
    is: "failedCopy",
    location: location({ id: "destination:box", object: "destination", kind: "offsite", name: "Storage Box", sections }),
    sections,
    since: NOW - DAY,
  };
}

const called = (name: string) => server.calls.filter((c) => c.name === name).map((c) => c.args);

describe("NeedsCard", () => {
  it("says there is nothing to do when nothing waits", () => {
    renderCard([]);
    expect(screen.getByText(en["overview.needs.none"])).toBeTruthy();
    expect(screen.queryByRole("listitem")).toBeNull();
  });

  it("backs a failed entry up again", async () => {
    const plex = item();
    renderCard([{ is: "failedRun", run: run({ id: "r1", status: "failed", error: "restic exited 1" }), item: plex }]);

    const row = within(screen.getByTestId("need-failed-run"));
    expect(row.getByRole("link", { name: "plex" })).toBeTruthy();
    expect(row.getByText(/restic exited 1/)).toBeTruthy();

    fireEvent.click(row.getByRole("button", { name: en["breakdown.retry"] }));
    await act(async () => {});

    expect(called("backupNow")).toEqual([["plex"]]);
  });

  it("says why a retry is refused when the entry's section has no place", async () => {
    vi.spyOn(api, "backupNow").mockRejectedValueOnce(new api.ApiError(409, en["apiError.noPlace"], "no-place"));
    renderCard([{ is: "failedRun", run: run({ id: "r1", status: "failed" }), item: item() }]);

    fireEvent.click(within(screen.getByTestId("need-failed-run")).getByRole("button", { name: en["breakdown.retry"] }));
    await act(async () => {});

    expect(screen.getByText(en["apiError.noPlace"])).toBeTruthy();
    expect(screen.queryByText(en["containers.batchAlreadyRunning"])).toBeNull();
  });

  it("says why a retry is refused while the last backup is copied off site", async () => {
    vi.spyOn(api, "backupNow").mockRejectedValueOnce(new api.ApiError(409, en["apiError.offsiteBusy"], "offsite-busy"));
    renderCard([{ is: "failedRun", run: run({ id: "r1", status: "failed" }), item: item() }]);

    fireEvent.click(within(screen.getByTestId("need-failed-run")).getByRole("button", { name: en["breakdown.retry"] }));
    await act(async () => {});

    expect(screen.getByText(en["apiError.offsiteBusy"])).toBeTruthy();
    expect(screen.queryByText(en["containers.batchAlreadyRunning"])).toBeNull();
  });

  it("names a failed replica by the sentence of its code and leaves the server's output to the errors", () => {
    const error = "zfs replica: tank/docs: zfs: zfs-not-found: bash: line 1: [path]: No such file or directory [zfs-not-found]";
    renderCard([{ is: "failedRun", run: run({ id: "r1", kind: "replica", status: "failed", error }) }]);

    const row = within(screen.getByTestId("need-failed-run"));
    expect(row.getByText(en["zfs.code.zfs-not-found"])).toBeTruthy();
    expect(row.queryByText(/No such file or directory/)).toBeNull();
    expect(row.getByRole("button", { name: en["overview.needs.viewErrors"] })).toBeTruthy();
  });

  it("opens the failures from a failed run", () => {
    renderCard([{ is: "failedRun", run: run({ id: "r1", status: "failed" }), item: item() }]);
    const row = within(screen.getByTestId("need-failed-run"));
    expect(row.queryByRole("button", { name: en["overview.needs.viewErrors"] })).toBeNull();

    fromMore(row, en["overview.needs.viewErrors"]);

    expect(onErrors).toHaveBeenCalledOnce();
  });

  it("marks a failed run as resolved and says that the list has changed", async () => {
    const changed = vi.fn();
    window.addEventListener(ATTENTION_CHANGED_EVENT, changed);
    renderCard([{ is: "failedRun", run: run({ id: "r1", status: "failed" }), item: item() }]);

    fromMore(within(screen.getByTestId("need-failed-run")), en["errorPanel.resolve"]);
    await act(async () => {});

    expect(called("ackRuns")).toEqual([[{ ids: ["r1"] }]]);
    expect(changed).toHaveBeenCalledOnce();
    window.removeEventListener(ATTENTION_CHANGED_EVENT, changed);
  });

  it("does not offer to repeat a failed restore", () => {
    renderCard([{ is: "failedRun", run: run({ id: "r1", kind: "restore", status: "failed" }), item: item() }]);

    const row = within(screen.getByTestId("need-failed-run"));
    expect(row.getByText(en["run.kindRestore"])).toBeTruthy();
    expect(row.queryByRole("button", { name: en["breakdown.retry"] })).toBeNull();
    expect(row.getByRole("button", { name: en["overview.needs.viewErrors"] })).toBeTruthy();
  });

  it("does not offer to repeat a run whose entry is gone from the list", () => {
    renderCard([{ is: "failedRun", run: run({ id: "r1", status: "failed" }) }]);

    expect(screen.queryByRole("button", { name: en["breakdown.retry"] })).toBeNull();
  });

  it("takes an entry that was left out into the schedule", async () => {
    const gitea = item({
      key: "gitea",
      name: "gitea",
      included: false,
      lastBackup: 0,
      effectiveSchedule: { kind: "none", spec: "", reason: "excluded" },
    });
    renderCard([{ is: "unprotected", item: gitea }]);

    const row = within(screen.getByTestId("need-unprotected"));
    expect(row.getByText(en["backups.status.notProtected"])).toBeTruthy();
    expect(row.getByText(en["overview.needs.new"])).toBeTruthy();

    fireEvent.click(row.getByRole("button", { name: en["overview.needs.include"] }));
    await act(async () => {});

    expect(called("setEntryIncluded")).toEqual([["container", "gitea", true]]);
    expect(onItemsChanged).toHaveBeenCalledOnce();
  });

  it("leaves an entry out of the backups for good and offers the way back", async () => {
    const gitea = item({ key: "gitea", name: "gitea", ...leftOut });
    renderCard([{ is: "unprotected", item: gitea }]);
    const row = within(screen.getByTestId("need-unprotected"));
    expect(row.getByRole("button", { name: en["overview.needs.include"] })).toBeTruthy();

    press(row, en["backups.decline"]);
    await act(async () => {});

    expect(called("setBackupDeclined")).toEqual([["container", "gitea", true]]);
    expect(onItemsChanged).toHaveBeenCalledOnce();
    expect(screen.getByText(en["backups.declined"].replace("{name}", "gitea"))).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: en["takeover.undo"] }));
    await act(async () => {});

    expect(called("setBackupDeclined")[1]).toEqual(["container", "gitea", false]);
    expect(onItemsChanged).toHaveBeenCalledTimes(2);
  });

  it("says so when the server will not leave an entry out, and reads the entries again", async () => {
    setBackupDeclined.mockResolvedValueOnce({ ok: false, error: "a schedule backs this entry up", code: "scheduled" });
    renderCard([{ is: "unprotected", item: item({ key: "gitea", name: "gitea", ...leftOut }) }]);

    press(within(screen.getByTestId("need-unprotected")), en["backups.decline"]);
    await act(async () => {});

    expect(screen.getByText("a schedule backs this entry up")).toBeTruthy();
    expect(screen.queryByRole("button", { name: en["takeover.undo"] })).toBeNull();
    expect(onItemsChanged).toHaveBeenCalledOnce();
  });

  it("offers to leave out an entry that has no switch of its own as well", () => {
    const flash = item({ kind: "flash", key: "flash", name: "flash", lastBackup: 0, effectiveSchedule: { kind: "none", spec: "", reason: "schedule-off" } });
    renderCard([{ is: "unprotected", item: flash }]);

    const row = within(screen.getByTestId("need-unprotected"));
    expect(row.getByRole("button", { name: en["zfs.replica.view"] })).toBeTruthy();
    expect(row.queryByRole("button", { name: en["nav.more"] })).toBeNull();
    expect(row.getByRole("button", { name: en["backups.decline"] })).toBeTruthy();
  });

  it("leads to the entry where switching it on would change nothing", () => {
    const flash = item({
      kind: "flash",
      key: "flash",
      name: "flash",
      lastBackup: 0,
      effectiveSchedule: { kind: "none", spec: "", reason: "schedule-off" },
    });
    renderCard([{ is: "unprotected", item: flash }]);

    const row = within(screen.getByTestId("need-unprotected"));
    expect(row.getByRole("link", { name: en["backups.name.flash"] })).toBeTruthy();
    expect(row.queryByRole("button", { name: en["overview.needs.include"] })).toBeNull();
    expect(row.getByRole("button", { name: en["zfs.replica.view"] })).toBeTruthy();
  });

  it("says where an off-site copy failed, for which sections and since when", () => {
    renderCard([failedBox()]);

    const row = within(screen.getByTestId("need-failed-copy"));
    const link = row.getByRole("link", { name: en["overview.needs.copyFailed"] });
    expect(link.getAttribute("href")).toBe("/storage/destination%3Abox");
    const since = en["overview.needs.copySince"].replace("{when}", formatRecent(NOW - DAY, "en"));
    expect(row.getByText(`Storage Box · ${en["nav.containers"]} and ${en["nav.flash"]} · ${since}`)).toBeTruthy();
  });

  it("tries a failed copy again for each of its sections", async () => {
    renderCard([failedBox()]);

    fromMore(within(screen.getByTestId("need-failed-copy")), en["breakdown.retry"]);
    await act(async () => {});

    expect(called("replicateOffsite")).toEqual([["containers"], ["flash"]]);
    expect(screen.getByText(en["offsite.replicateStarted"])).toBeTruthy();
  });

  it("opens the location of a failed copy", () => {
    renderCard([failedBox()]);

    fireEvent.click(within(screen.getByTestId("need-failed-copy")).getByRole("button", { name: en["zfs.replica.view"] }));

    expect(screen.getByRole("status").textContent).toBe("/storage/destination%3Abox");
  });

  it("marks a failed copy as seen and says that the list has changed", async () => {
    const changed = vi.fn();
    window.addEventListener(ATTENTION_CHANGED_EVENT, changed);
    renderCard([failedBox()]);

    fromMore(within(screen.getByTestId("need-failed-copy")), en["errorPanel.resolve"]);
    await act(async () => {});

    expect(called("ackFailedCopies")).toEqual([[["t-containers", "t-flash"]]]);
    expect(changed).toHaveBeenCalledOnce();
    window.removeEventListener(ATTENTION_CHANGED_EVENT, changed);
  });

  it("on a paired phone leaves out resolving a copy that failed in several sections", () => {
    server.phone = true;
    renderCard([failedBox()]);

    const row = within(screen.getByTestId("need-failed-copy"));
    expect(row.queryByRole("button", { name: en["nav.more"] })).toBeNull();
    expect(row.getByRole("button", { name: en["breakdown.retry"] })).toBeTruthy();
    expect(row.queryByRole("button", { name: en["errorPanel.resolve"] })).toBeNull();
  });

  it("asks whether the backups found of a section are this server's own", () => {
    renderCard([{ is: "copyDecision", domain: "files" }]);

    const row = within(screen.getByTestId("need-copy-decision"));
    expect(row.getByText(en["copyDecision.title"].replace("{domain}", en["nav.files"]))).toBeTruthy();
    expect(row.getByText(en["copyDecision.body"].replace("{domain}", en["nav.files"]))).toBeTruthy();
    expect(row.queryByText(/paused/i)).toBeNull();
  });

  it("takes the backups as this server's own, which confirms the section's default", async () => {
    const changed = vi.fn();
    window.addEventListener(ATTENTION_CHANGED_EVENT, changed);
    renderCard([{ is: "copyDecision", domain: "files" }]);

    press(within(screen.getByTestId("need-copy-decision")), en["copyDecision.take"]);
    await act(async () => {});

    expect(called("confirmPlacementDefault")).toEqual([["files", []]]);
    expect(screen.getByText(en["copyDecision.taken"].replace("{domain}", en["nav.files"]))).toBeTruthy();
    expect(changed).toHaveBeenCalledOnce();
    window.removeEventListener(ATTENTION_CHANGED_EVENT, changed);
  });

  it("leads to the section's rules and confirms nothing on the way", () => {
    renderCard([{ is: "copyDecision", domain: "files" }]);

    press(within(screen.getByTestId("need-copy-decision")), en["copyDecision.check"]);

    expect(screen.getByRole("status").textContent).toBe("/storage#copy-rules-files");
    expect(called("confirmPlacementDefault")).toEqual([]);
  });

  it("names an anomaly's entry and says what it found", () => {
    renderCard([{ is: "anomaly", finding: finding({ id: "a1", name: "immich", targetId: "tg-immich", retentionHeld: true }) }]);

    const row = within(screen.getByTestId("need-anomaly"));
    const link = row.getByRole("link", { name: en["overview.needs.anomalyAt"].replace("{name}", "immich") });
    expect(link.getAttribute("href")).toBe("/anomalies?scope=item:tg-immich");
    expect(row.getByLabelText(en["anomaly.retentionPaused"])).toBeTruthy();
    expect(row.getByRole("button", { name: en["overview.needs.check"] })).toBeTruthy();
  });

  it("puts the last good backup beside an anomaly's sentence, when one is known", () => {
    const at = NOW - 3 * DAY;
    renderCard([
      { is: "anomaly", finding: finding({ id: "a1", lastGood: { runId: "r1", snapshotId: "s1", at } }) },
      { is: "anomaly", finding: finding({ id: "a2" }) },
    ]);

    const [known, unknown] = screen.getAllByTestId("need-anomaly");
    expect(known.textContent).toContain(en["anomaly.lastGood"].replace("{date}", findingWhen(at)));
    expect(unknown.textContent).not.toContain(en["anomaly.lastGood"].replace("{date}", ""));
  });

  it("says that no backup runs while the key is locked, with both remedies and the way to the emergency", () => {
    renderCard([{ is: "keyLocked" }, { is: "recoveryKit" }]);
    const rows = screen.getAllByRole("listitem");
    expect(rows[0].getAttribute("data-testid")).toBe("need-key-locked");
    const row = within(rows[0]);
    expect(row.getByText(en["overview.needs.keyLocked"])).toBeTruthy();
    expect(row.getByText(en["emergency.code.backup-key-locked"])).toBeTruthy();
    fireEvent.click(row.getByRole("button", { name: en["entry.config.startRecovery"] }));
    expect(screen.getByText("/restore?emergency=access")).toBeTruthy();
  });

  it("puts More first and the action last in every row that has both, as a list row does", () => {
    renderCard([
      { is: "failedRun", run: run({ id: "r1", status: "failed", error: "restic exited 1" }), item: item() },
      { is: "unprotected", item: item({ key: "nextcloud", name: "nextcloud", ...leftOut }) },
      failedBox(),
    ]);
    // What stands behind More, or the one action a More of one is, comes first.
    const rows = {
      "need-failed-run": [en["nav.more"], en["breakdown.retry"]],
      "need-unprotected": [en["backups.decline"], en["overview.needs.include"]],
      "need-failed-copy": [en["nav.more"], en["zfs.replica.view"]],
    };
    for (const [id, [first, last]] of Object.entries(rows)) {
      const row = within(screen.getByTestId(id));
      const buttons = row.getAllByRole("button");
      expect(buttons, id).toEqual([row.getByRole("button", { name: first }), row.getByRole("button", { name: last })]);
    }
  });

  it("downloads the recovery kit and takes the word that it is stored", async () => {
    const settingsChanged = vi.fn();
    window.addEventListener("bv:settings-changed", settingsChanged);
    renderCard([{ is: "recoveryKit" }]);
    const row = within(screen.getByTestId("need-recovery-kit"));

    fireEvent.click(row.getByRole("button", { name: en["dbdump.download"] }));
    await act(async () => {});
    expect(called("downloadRecoveryKit")).toHaveLength(1);
    expect(settingsChanged).not.toHaveBeenCalled();

    fireEvent.click(row.getByRole("button", { name: en["recovery.stored"] }));
    await act(async () => {});
    expect(called("ackRecoveryKit")).toHaveLength(1);
    expect(settingsChanged).toHaveBeenCalledOnce();
    window.removeEventListener("bv:settings-changed", settingsChanged);
  });

  it("shows the whole reason for the recovery kit on a phone", () => {
    renderCard([{ is: "recoveryKit" }]);
    expect(screen.getByText(en["recovery.nagBody"]).className).not.toContain("truncate");
  });

  it("offers the kit and no key of its own in the recovery kit row", () => {
    renderCard([{ is: "recoveryKit" }]);
    const row = within(screen.getByTestId("need-recovery-kit"));
    expect(row.getAllByRole("button").map((b) => b.textContent)).toEqual([en["dbdump.download"], en["recovery.stored"]]);
  });

  it.each([
    ["signin.tile.twoFactor.turnOn", true],
    ["overview.needs.checksLeaveOff", false],
  ] as const)("settles the weekly check with %s", async (label, on) => {
    const settingsChanged = vi.fn();
    window.addEventListener("bv:settings-changed", settingsChanged);
    renderCard([{ is: "checksOff" }]);

    press(within(screen.getByTestId("need-checks-off")), en[label]);
    await act(async () => {});
    expect(called("decideChecks")).toEqual([[on]]);
    expect(settingsChanged).toHaveBeenCalledOnce();
    window.removeEventListener("bv:settings-changed", settingsChanged);
  });

  it("says in full what the weekly check would do, on a phone too", () => {
    renderCard([{ is: "checksOff" }]);
    expect(screen.getByText(en["overview.needs.checksTitle"])).toBeTruthy();
    expect(screen.getByText(en["overview.needs.checksBody"]).className).not.toContain("truncate");
  });
});
