// @vitest-environment jsdom
/**
 * MoreSheet's dom contract: one pill per place from the registry, on the colour
 * engine, the current route filled, sign out first and muted, search last, no
 * heading or close button, and closing by Escape or the dimmed ground with
 * focus handed back. The api mock intercepts logout and location.reload so the
 * sign-out flow runs without a network or a navigation.
 */
import { render, screen, cleanup, fireEvent, act, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AnomalySummary, Settings } from "../../lib/api";
import { AnomalyProvider } from "../../lib/useAnomalies";

const logout = vi.fn(async () => ({ ok: true }));
const getAnomalySummary = vi.fn();
vi.mock("../../lib/api", async (orig) => ({
  ...(await orig<Record<string, unknown>>()),
  signOut: () => logout(),
  getAnomalySummary: () => getAnomalySummary(),
}));

const reload = vi.fn();
Object.defineProperty(globalThis, "location", {
  value: { ...globalThis.location, reload },
  writable: true,
});

import { MoreSheet } from "./MoreSheet";
import { QUICK_SEARCH_EVENT } from "../../lib/quickSearchOpen";
import { hueVars } from "../../lib/appearance";

// Detection on and a fleet, whose module pins Instances by default, so the
// sheet holds all three of its rows.
const ALL_ROWS = { anomalyEnabled: true, fleetEnabled: true } as Settings;

/** Renders the open sheet under a router, plus a live pathname probe so the
 *  navigate assertion reads the router's own state instead of guessing. */
function draw(
  opts: { settings?: Settings | null; authEnabled?: boolean; relayed?: boolean; path?: string; hueOffset?: number } = {},
) {
  const onClose = vi.fn();
  function PathProbe() {
    const location = useLocation();
    return <div data-testid="path-probe">{location.pathname}</div>;
  }
  const view = render(
    <MemoryRouter initialEntries={[opts.path ?? "/dashboard"]}>
      <PathProbe />
      <MoreSheet
        open
        onClose={onClose}
        settings={opts.settings ?? null}
        authEnabled={opts.authEnabled ?? false}
        relayed={opts.relayed}
        hueOffset={opts.hueOffset}
      />
    </MemoryRouter>,
  );
  return { onClose, view };
}

function sheet() {
  return screen.getByTestId("more-sheet");
}

beforeEach(() => {
  logout.mockClear();
  reload.mockClear();
  localStorage.clear();
});
afterEach(cleanup);

describe("MoreSheet rows come from the one registry", () => {
  it("lists exactly moreDestinations(settings), in registry order", () => {
    draw({ settings: ALL_ROWS });
    const labels = within(sheet())
      .getAllByRole("link")
      .map((row) => row.textContent);
    expect(labels).toEqual(["Anomalies", "Storage locations", "Instances"]);
  });

  it("hides the gated rows like the sidebar and never shows a bar destination", () => {
    draw({ settings: null, authEnabled: false });
    // Without settings detection is off and Instances are not pinned, so only
    // the storage locations remain.
    expect(within(sheet()).getAllByRole("link").map((row) => row.textContent)).toEqual(["Storage locations"]);
    // The bar's slots have no second copy here.
    for (const slot of ["Overview", "Backups", "Restore", "Settings"]) {
      expect(screen.queryByText(slot), slot).toBeNull();
    }
  });

  it("lists the storage locations even when they are unpinned from the sidebar", () => {
    localStorage.setItem("bombvault.navPins", JSON.stringify({ storage: false }));
    draw({ settings: null });
    expect(within(sheet()).getAllByRole("link").map((row) => row.textContent)).toEqual(["Storage locations"]);
  });

  it("drops Instances when they are unpinned, whatever modules are on", () => {
    localStorage.setItem("bombvault.navPins", JSON.stringify({ instances: false }));
    draw({ settings: ALL_ROWS });
    expect(within(sheet()).getAllByRole("link").map((row) => row.textContent)).toEqual([
      "Anomalies",
      "Storage locations",
    ]);
  });

  it("makes every place its own 48px pill", () => {
    draw({ settings: ALL_ROWS, authEnabled: true });
    const pills = [...within(sheet()).getAllByRole("link"), ...within(sheet()).getAllByRole("button")];
    expect(pills.length).toBe(5);
    for (const pill of pills) {
      expect(pill.className).toContain("h-12");
      expect(pill.className).toContain("rounded-pill");
      expect(pill.className).toContain("bg-stone-surface");
    }
  });
});

describe("MoreSheet rotation continuity", () => {
  it("starts the rows at the caller's offset, not at the palette's first colour", () => {
    // 5 = the bar's four destination slots plus the More trigger: the sheet
    // continues where the trigger left off (BottomNav passes
    // slots.length + 1).
    draw({ settings: ALL_ROWS, hueOffset: 5 });
    const rows = within(sheet()).getAllByRole("link");
    const hues = rows.map((row) => (row as HTMLElement).style.getPropertyValue("--item-hue"));
    for (let i = 0; i < hues.length; i++) {
      expect(hues[i]).toBe(String(hueVars(5 + i)["--item-hue"]));
    }
    // The regression this pins: restarting at position 0 would give the
    // sheet's first row the bar's first slot's colour again.
    expect(hues[0]).not.toBe(String(hueVars(0)["--item-hue"]));
  });

  it("defaults to position 0 when mounted standalone", () => {
    draw({ settings: ALL_ROWS });
    const first = within(sheet()).getAllByRole("link")[0] as HTMLElement;
    expect(first.style.getPropertyValue("--item-hue")).toBe(String(hueVars(0)["--item-hue"]));
  });
});

describe("MoreSheet active row accents", () => {
  it("fills the current route's row and not the others, the bar's own idiom", () => {
    draw({ settings: ALL_ROWS, path: "/storage" });
    const active = within(sheet()).getByRole("link", { name: /storage locations/i });
    expect(active.className).toContain("bg-accent");
    expect(active.className).toContain("text-accentContrast");
    expect(active.className).toContain("glim-active");
    // Resting rows carry neither the fill nor the active marker; the accent
    // belongs to the one row whose route is current.
    const resting = within(sheet()).getByRole("link", { name: /instances/i });
    expect(resting.className).not.toContain("bg-accent");
    expect(resting.className).not.toContain("glim-active");
  });

  it("keeps a row filled on the pages below it", () => {
    draw({ settings: ALL_ROWS, path: "/storage/local" });
    expect(within(sheet()).getByRole("link", { name: /storage locations/i }).className).toContain("glim-active");
  });
});

describe("MoreSheet colour engine", () => {
  it("every destination row sits on the engine: glim-hue plus its own --item-hue", () => {
    draw({ settings: ALL_ROWS });
    const rows = within(sheet()).getAllByRole("link");
    const hues = rows.map((row) => (row as HTMLElement).style.getPropertyValue("--item-hue"));
    for (const hue of hues) {
      expect(hue).toMatch(/^var\(--rb-[0-7]\)$/);
    }
    // Consecutive palette positions are pairwise distinct.
    expect(new Set(hues).size).toBe(hues.length);
    for (const row of rows) {
      expect(row.className).toContain("glim-hue");
    }
  });

  it("holds the storage locations and no empty group with every gate closed and no password", () => {
    draw({ settings: null, authEnabled: false });
    expect(within(sheet()).getAllByRole("link").map((r) => r.textContent)).toEqual(["Storage locations"]);
    expect(within(sheet()).getAllByRole("button").map((r) => r.textContent)).toEqual(["Search"]);
    expect(sheet().children.length).toBe(2);
  });
});

describe("MoreSheet sign-out (the desktop mechanism, muted, first)", () => {
  it("is absent while no password is set", () => {
    draw({ authEnabled: false });
    expect(screen.queryByRole("button", { name: /sign out/i })).toBeNull();
  });

  it("is the first pill, muted, with its glyph", () => {
    draw({ settings: ALL_ROWS, authEnabled: true });
    const out = screen.getByRole("button", { name: /sign out/i });
    expect(sheet().firstElementChild).toBe(out);
    expect(out.className).toContain("text-stone-textMuted");
    expect(out.querySelector("svg")).not.toBeNull();
  });

  it("signs out and reloads without asking anywhere in the flow", async () => {
    draw({ authEnabled: true });
    // One click, no dialog between: logout fires (best-effort) and the
    // reload that puts the login screen back happens immediately after.
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /sign out/i }));
    });
    expect(logout).toHaveBeenCalledTimes(1);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("says how the phone is signed in through the relay, where signing out goes nowhere", () => {
    draw({ authEnabled: true, relayed: true });
    expect(screen.queryByRole("button", { name: /sign out/i })).toBeNull();
    const note = screen.getByTestId("more-relayed");
    expect(note.textContent).toContain("Signed in through the group");
    expect(within(note).getByLabelText(/nothing to sign out of here/)).toBeTruthy();
  });
});

describe("MoreSheet row navigation closes the sheet", () => {
  it("navigates to the row's route and closes so the destination is visible", async () => {
    const { onClose } = draw({ settings: ALL_ROWS });
    await act(async () => {
      fireEvent.click(within(sheet()).getByRole("link", { name: /instances/i }));
    });
    expect(screen.getByTestId("path-probe").textContent).toBe("/instances");
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

describe("MoreSheet's Anomalies row", () => {
  function summary(open: AnomalySummary["open"]): AnomalySummary {
    return {
      enabled: true,
      ready: true,
      generation: 1,
      open,
      recoveredCritical: 0,
      learningItems: 0,
      retentionHeld: 0,
      evalErrors: 0,
      notifyMuted: false,
      backfill: { slots: 0, done: 0, failed: 0, filled: 0, withoutSummary: 0 },
      unmeasuredVolumes: [],
    };
  }

  function drawWithFindings(open: AnomalySummary["open"]) {
    getAnomalySummary.mockResolvedValue({ ok: true, summary: summary(open) });
    render(
      <MemoryRouter initialEntries={["/dashboard"]}>
        <AnomalyProvider>
          <MoreSheet open onClose={() => undefined} settings={{ anomalyEnabled: true } as Settings} authEnabled={false} />
        </AnomalyProvider>
      </MemoryRouter>,
    );
    return within(sheet()).getByRole("link", { name: /anomalies/i });
  }

  it("counts the open critical and warning findings as the rail does", async () => {
    const row = drawWithFindings({ critical: 2, warning: 3, info: 4 });
    const badge = await within(row).findByLabelText("Open critical and warning anomalies: 5");
    expect(badge.textContent).toBe("5");
    expect(badge.className).toContain("text-statusFail");
  });

  it("takes the warning tone when nothing critical is open", async () => {
    const row = drawWithFindings({ critical: 0, warning: 2, info: 0 });
    const badge = await within(row).findByLabelText("Open critical and warning anomalies: 2");
    expect(badge.className).toContain("text-statusWarn");
  });

  it("shows no count for notes alone", async () => {
    const row = drawWithFindings({ critical: 0, warning: 0, info: 6 });
    await act(async () => {});
    expect(getAnomalySummary).toHaveBeenCalled();
    expect(row.textContent).toBe("Anomalies");
  });
});

describe("MoreSheet search", () => {
  it("closes the sheet and asks for the quick search, which a phone has no shortcut for", () => {
    const opened = vi.fn();
    window.addEventListener(QUICK_SEARCH_EVENT, opened);
    const { onClose } = draw();
    fireEvent.click(screen.getByRole("button", { name: /search/i }));
    window.removeEventListener(QUICK_SEARCH_EVENT, opened);
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(opened).toHaveBeenCalledTimes(1);
  });
});

describe("MoreSheet as a column of buttons", () => {
  it("stacks sign out, then the places in registry order, with search nearest the bar", () => {
    draw({ settings: ALL_ROWS, authEnabled: true });
    expect([...sheet().children].map((el) => el.textContent)).toEqual([
      "Sign out",
      "Anomalies",
      "Storage locations",
      "Instances",
      "Search",
    ]);
  });

  it("is a labelled dialog with no heading and no close button", () => {
    draw({ settings: ALL_ROWS, authEnabled: true });
    expect(screen.getByRole("dialog", { name: "More" })).toBeTruthy();
    expect(screen.queryByRole("heading")).toBeNull();
    expect(screen.queryByRole("button", { name: /close/i })).toBeNull();
  });

  it("keeps the word and the count on the same pill", async () => {
    getAnomalySummary.mockResolvedValue({
      ok: true,
      summary: {
        enabled: true,
        ready: true,
        generation: 1,
        open: { critical: 1, warning: 1, info: 0 },
        recoveredCritical: 0,
        learningItems: 0,
        retentionHeld: 0,
        evalErrors: 0,
        notifyMuted: false,
        backfill: { slots: 0, done: 0, failed: 0, filled: 0, withoutSummary: 0 },
        unmeasuredVolumes: [],
      },
    });
    render(
      <MemoryRouter initialEntries={["/dashboard"]}>
        <AnomalyProvider>
          <MoreSheet open onClose={() => undefined} settings={{ anomalyEnabled: true } as Settings} authEnabled={false} />
        </AnomalyProvider>
      </MemoryRouter>,
    );
    const pill = within(sheet()).getByRole("link", { name: /anomalies/i });
    await within(pill).findByText("2");
    expect(pill.textContent).toBe("Anomalies2");
  });

  it("closes on Escape", () => {
    const { onClose } = draw({ settings: ALL_ROWS });
    fireEvent.keyDown(document, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("closes when the dimmed ground is tapped, but not when a pill is", () => {
    const { onClose } = draw({ settings: ALL_ROWS, authEnabled: true });
    fireEvent.click(sheet());
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("more-scrim"));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("hands focus back to the More button when it closes", () => {
    function Host({ open }: { open: boolean }) {
      return (
        <MemoryRouter>
          <button type="button">More</button>
          <MoreSheet open={open} onClose={() => undefined} settings={null} authEnabled={false} />
        </MemoryRouter>
      );
    }
    const view = render(<Host open={false} />);
    const trigger = screen.getByRole("button", { name: "More" });
    trigger.focus();
    view.rerender(<Host open />);
    expect(document.activeElement).not.toBe(trigger);
    expect(sheet().contains(document.activeElement)).toBe(true);
    view.rerender(<Host open={false} />);
    expect(document.activeElement).toBe(trigger);
  });

  it("keeps Tab inside the column", () => {
    draw({ settings: ALL_ROWS, authEnabled: true });
    const pills = [...within(sheet()).getAllByRole("link"), ...within(sheet()).getAllByRole("button")];
    const last = within(sheet()).getByRole("button", { name: "Search" });
    last.focus();
    fireEvent.keyDown(document, { key: "Tab" });
    expect(document.activeElement).toBe(sheet().firstElementChild);
    expect(pills.length).toBe(5);
  });
});
