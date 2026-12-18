// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { Run } from "../lib/api";
import { en } from "../lib/i18n";
import { FOLD_FROM } from "../lib/runDays";
import { RunDays } from "./RunDays";

afterEach(cleanup);

let n = 0;
function run(over: Partial<Run> = {}): Run {
  n += 1;
  const now = new Date();
  return {
    id: `r${n}`,
    targetId: "t",
    kind: "backup",
    status: "success",
    startedAt: new Date(now.getFullYear(), now.getMonth(), now.getDate(), 0, n).getTime() / 1000,
    finishedAt: null,
    snapshotId: "",
    bytes: 0,
    error: "",
    acknowledged: false,
    target: `plex${n}`,
    domain: "container",
    ...over,
  };
}

const row = (r: Run) => <li key={r.id}>{r.target}</li>;

it("names the day and counts its runs", () => {
  render(<RunDays runs={[run({ bytes: 5 }), run({ bytes: 5 })]} renderRun={row} />);
  expect(screen.getByText(en["runsBand.dayToday"])).toBeTruthy();
  expect(screen.getByText("Runs: 2")).toBeTruthy();
});

it("folds the quiet runs of a busy day and opens them on a click", () => {
  const quiet = Array.from({ length: FOLD_FROM + 2 }, () => run());
  const loud = run({ bytes: 5, target: "nextcloud" });
  render(<RunDays runs={[loud, ...quiet]} renderRun={row} />);

  expect(screen.getByText("nextcloud")).toBeTruthy();
  expect(screen.queryByText(quiet[0].target)).toBeNull();
  const fold = screen.getByRole("button", { name: new RegExp(`${FOLD_FROM + 2}`) });
  expect(fold.getAttribute("aria-expanded")).toBe("false");

  fireEvent.click(fold);
  expect(fold.getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByText(quiet[0].target)).toBeTruthy();
});

it("says all runs are without new data when a day has nothing else", () => {
  render(<RunDays runs={Array.from({ length: FOLD_FROM + 1 }, () => run())} renderRun={row} />);
  expect(screen.getByText(`All runs without new data: ${FOLD_FROM + 1}`)).toBeTruthy();
});

it("keeps a failed run out of the fold", () => {
  const quiet = Array.from({ length: FOLD_FROM + 1 }, () => run());
  const failed = run({ status: "failed", error: "boom", target: "broken" });
  render(<RunDays runs={[failed, ...quiet]} renderRun={row} />);
  expect(screen.getByText("broken")).toBeTruthy();
});
