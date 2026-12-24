// @vitest-environment jsdom
// The head of every page: for a screen reader beside the sidebar, drawn on a
// phone with the logo or the way back, the search and the gear.
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AnomalySummary } from "../lib/api";
import { I18nProvider } from "../lib/i18n";
import { AnomalyProvider } from "../lib/useAnomalies";

const getAnomalySummary = vi.fn();
vi.mock("../lib/api", async (orig) => ({
  ...(await orig<Record<string, unknown>>()),
  getAnomalySummary: () => getAnomalySummary(),
}));
const openQuickSearch = vi.fn();
vi.mock("../lib/quickSearchOpen", async (orig) => ({
  ...(await orig<Record<string, unknown>>()),
  openQuickSearch: () => openQuickSearch(),
}));

import { PageTitle } from "./PageTitle";

let phone = false;
vi.stubGlobal("matchMedia", (media: string) => ({
  get matches() {
    return !phone;
  },
  media,
  addEventListener: () => undefined,
  removeEventListener: () => undefined,
}));

function summary(open: AnomalySummary["open"], enabled = true): AnomalySummary {
  return {
    enabled,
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

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}

async function draw(path: string, title = <PageTitle>Backups</PageTitle>) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <I18nProvider>
        <AnomalyProvider>{title}</AnomalyProvider>
        <Where />
      </I18nProvider>
    </MemoryRouter>,
  );
  await act(async () => {});
}

const head = () => document.querySelector<HTMLElement>(".glim-page-head")!;
const where = () => screen.getByTestId("where").textContent;

beforeEach(() => {
  localStorage.clear();
  openQuickSearch.mockClear();
  getAnomalySummary.mockResolvedValue({ ok: true, summary: summary({ critical: 0, warning: 0, info: 0 }) });
});
afterEach(() => {
  cleanup();
  phone = false;
});

it("is a heading for screen readers alone beside the sidebar", async () => {
  await draw("/backups");
  expect(screen.getByRole("heading", { level: 1, name: "Backups" }).className).toContain("sr-only");
  expect(head()).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

describe("on a phone", () => {
  beforeEach(() => {
    phone = true;
  });

  it("names the page beside the logo, with the search before the gear", async () => {
    await draw("/backups");
    expect(within(head()).getByRole("heading", { level: 1, name: "Backups" })).toBeTruthy();
    expect(head().querySelector("img")?.getAttribute("src")).toBe("/logo.svg");
    const tools = [...head().querySelectorAll("button, a")].map((el) => el.getAttribute("aria-label"));
    expect(tools).toEqual(["Quick search", "Settings"]);
  });

  it("opens Settings from the gear", async () => {
    await draw("/backups");
    const gear = within(head()).getByRole("link", { name: "Settings" });
    expect(gear.getAttribute("href")).toBe("/settings");
    fireEvent.click(gear);
    expect(where()).toBe("/settings");
  });

  it("opens the search, which a phone has no shortcut for", async () => {
    await draw("/backups");
    fireEvent.click(within(head()).getByRole("button", { name: "Quick search" }));
    expect(openQuickSearch).toHaveBeenCalledTimes(1);
  });

  it("puts the way back in the logo's place below a main page, with no gear", async () => {
    await draw("/backups/container/plex", <PageTitle back="/backups">plex</PageTitle>);
    expect(head().querySelector("img")).toBeNull();
    expect(within(head()).queryByRole("link", { name: "Settings" })).toBeNull();
    fireEvent.click(within(head()).getByRole("link", { name: "Back" }));
    expect(where()).toBe("/backups");
  });
});

describe("the gear's dot for open findings", () => {
  beforeEach(() => {
    phone = true;
  });

  async function drawWith(open: AnomalySummary["open"], enabled = true) {
    getAnomalySummary.mockResolvedValue({ ok: true, summary: summary(open, enabled) });
    await draw("/dashboard");
    return within(head()).getByRole("link", { name: /^Settings/ });
  }

  it("takes the fail tone while a critical finding is open, and the gear says how many", async () => {
    const gear = await drawWith({ critical: 1, warning: 2, info: 0 });
    expect(within(gear).getByTestId("gear-anomaly-dot").className).toContain("bg-statusFailSolid");
    expect(gear.getAttribute("aria-label")).toMatch(/^Settings, .*3/);
  });

  it("takes the warning tone when only warnings are open", async () => {
    const gear = await drawWith({ critical: 0, warning: 2, info: 0 });
    expect(within(gear).getByTestId("gear-anomaly-dot").className).toContain("bg-statusWarnSolid");
  });

  it("is absent for notes alone and while detection is off", async () => {
    expect(within(await drawWith({ critical: 0, warning: 0, info: 3 })).queryByTestId("gear-anomaly-dot")).toBeNull();
    cleanup();
    expect(within(await drawWith({ critical: 1, warning: 0, info: 0 }, false)).queryByTestId("gear-anomaly-dot")).toBeNull();
  });
});
