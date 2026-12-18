// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../lib/i18n";
import { tallyEntries } from "../../lib/protectionTally";
import { StatusHead, type StatusHeadProps } from "./StatusHead";
import { item } from "./overview.testsupport";

afterEach(cleanup);

const t = ((key: string, n?: number) => {
  const text = (en as Record<string, string>)[key] ?? key;
  return text.includes("|") ? text.split("|")[n === 1 ? 0 : 1].replace(/^\w+=/, "").replace("{n}", String(n)) : text;
}) as StatusHeadProps["t"];

function head(over: Partial<StatusHeadProps> = {}) {
  const props: StatusHeadProps = {
    t,
    lang: "en",
    ready: true,
    failed: false,
    headline: "allGood",
    needs: 0,
    tiles: { failed: 0, decisions: 0, anomalies: 0 },
    tally: tallyEntries([item(), item({ key: "b" })]),
    sections: [],
    notes: 0,
    nextRun: null,
    run: null,
    pass: null,
    passRuns: [],
    onOpenRun: () => undefined,
    onOpenSection: () => undefined,
    onOpenFailures: () => undefined,
    onOpenNeeds: () => undefined,
    ...over,
  };
  return render(
    <MemoryRouter>
      <StatusHead {...props} />
    </MemoryRouter>,
  );
}

it("shows a tile for each kind of thing that needs the person, with its count", () => {
  head({ headline: "needs", needs: 4, tiles: { failed: 2, decisions: 1, anomalies: 1 } });
  const tiles = within(screen.getByTestId("need-tiles"));
  expect(tiles.getByText(en["run.statusFailed"]).parentElement!.textContent).toContain("2");
  expect(tiles.getByText(en["runsBand.headDecisions"]).parentElement!.textContent).toContain("1");
  expect(tiles.getByText(en["nav.anomalies"]).parentElement!.textContent).toContain("1");
});

it("leads the failed and decision tiles to their places and the anomaly tile to its page", () => {
  const onOpenFailures = vi.fn();
  const onOpenNeeds = vi.fn();
  head({ headline: "needs", needs: 3, tiles: { failed: 1, decisions: 1, anomalies: 1 }, onOpenFailures, onOpenNeeds });
  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["runsBand.show"]) }));
  fireEvent.click(screen.getByRole("button", { name: new RegExp(en["runsBand.headDecide"]) }));
  expect(onOpenFailures).toHaveBeenCalledTimes(1);
  expect(onOpenNeeds).toHaveBeenCalledTimes(1);
  expect(screen.getByRole("link", { name: new RegExp(en["runsBand.headLook"]) }).getAttribute("href")).toBe("/anomalies");
});

it("leaves a tile at zero without a link", () => {
  head({ headline: "needs", needs: 1, tiles: { failed: 0, decisions: 0, anomalies: 1 } });
  expect(screen.queryByRole("button")).toBeNull();
});

it("says everything is backed up with the entries in order and the last backup", () => {
  head();
  expect(screen.getByText(en["overview.head.allGood"])).toBeTruthy();
  const tiles = within(screen.getByTestId("clear-tiles"));
  expect(tiles.getByText(en["runsBand.entriesOk"]).parentElement!.textContent).toContain("2");
  expect(tiles.getByText(en["runsBand.lastBackup"])).toBeTruthy();
  expect(screen.queryByTestId("need-tiles")).toBeNull();
});

it("draws no ring while nothing runs", () => {
  const { container } = head();
  expect(container.querySelector("svg circle")).toBeNull();
});
