// @vitest-environment jsdom
// The phone's bottom bar: four slots from the navigation registry, each with
// its own colour, the count on Overview, and the name in aria-label and the
// tip bubble. jsdom computes no layout, so the card's look is checked by class.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { BottomNav } from "./BottomNav";
import { I18nProvider } from "../../lib/i18n";
import { AttentionProvider } from "../../lib/attentionProvider";
import type { BackupItem } from "../../lib/api";

const listItems = vi.fn();
vi.mock("../../lib/api", async (orig) => ({
  ...(await orig<Record<string, unknown>>()),
  listRuns: async () => ({ ok: true, runs: [] }),
  listItems: () => listItems(),
}));

const PINS_KEY = "bombvault.navPins";

function draw(path: string, scrollMainToTop = () => undefined as void) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <I18nProvider>
        <BottomNav scrollMainToTop={scrollMainToTop} />
      </I18nProvider>
    </MemoryRouter>,
  );
}

function bar() {
  return screen.getByTestId("bottom-nav");
}

beforeEach(() => {
  localStorage.clear();
});

afterEach(cleanup);

describe("BottomNav bar-card", () => {
  it("the host paints nothing and carries no line: transparent ground, zero border tokens", () => {
    // Separation by shade, never by a line; any border/ring class on the
    // host would reintroduce the strip-with-a-line-on-top the bar-card
    // language replaced.
    draw("/dashboard");
    const host = bar();
    expect(host.className).toContain("bg-transparent");
    expect(host.className).not.toMatch(/border-\S+/);
    expect(host.className).not.toMatch(/ring-\S+/);
    // The bottom safe area belongs to the host (the card floats above it).
    expect(host.className).toContain("pb-[var(--safe-area-bottom)]");
  });

  it("the card wears the rail's class and draws no line", () => {
    draw("/dashboard");
    const card = bar().querySelector("div.glim-sidebar");
    expect(card).not.toBeNull();
    expect(card!.className).not.toMatch(/border-\S+/);
  });

  it("renders Overview, Backups, Restore and Storage locations, in that order, and nothing else", () => {
    localStorage.setItem(PINS_KEY, JSON.stringify({ storage: false, instances: true, snapshots: true }));
    draw("/dashboard");
    expect(bar().querySelectorAll("div.grid.h-14 > *")).toHaveLength(4);
    expect(within(bar()).getAllByRole("link").map((slot) => [slot.getAttribute("aria-label"), slot.getAttribute("href")])).toEqual([
      ["Overview", "/dashboard"],
      ["Backups", "/backups"],
      ["Restore", "/restore"],
      ["Storage locations", "/storage"],
    ]);
    expect(within(bar()).queryByRole("button")).toBeNull();
  });

  it("scrolls the page to its top on a tap on the current slot, and only there", () => {
    const toTop = vi.fn();
    draw("/backups", toTop);
    fireEvent.click(within(bar()).getByRole("link", { name: "Restore" }));
    expect(toTop).not.toHaveBeenCalled();
    fireEvent.click(within(bar()).getByRole("link", { name: "Restore" }));
    expect(toTop).toHaveBeenCalledTimes(1);
  });
});

describe("BottomNav colour engine", () => {
  it("every slot carries glim-hue and its own --item-hue, pairwise distinct", () => {
    draw("/dashboard");
    const slots = Array.from(bar().querySelectorAll("div.grid.h-14 > *")) as HTMLElement[];
    const hues = slots.map((s) => s.style.getPropertyValue("--item-hue"));
    for (const hue of hues) {
      expect(hue).toMatch(/^var\(--rb-[0-7]\)$/);
    }
    expect(new Set(hues).size).toBe(hues.length);
    for (const slot of slots) {
      expect(slot.className).toContain("glim-hue");
    }
  });

  it("keeps a slot filled on the pages below it, and none on a page the bar does not hold", () => {
    draw("/storage/local");
    expect(within(bar()).getByRole("link", { name: "Storage locations" }).className).toContain("glim-active");
    cleanup();
    draw("/settings/look");
    expect(bar().querySelector(".glim-active")).toBeNull();
  });

  it("the active destination slot fills with the accent and carries glim-active; resting slots do not", () => {
    draw("/dashboard");
    const active = within(bar()).getByRole("link", { name: "Overview" });
    expect(active.className).toContain("bg-accent");
    expect(active.className).toContain("text-accentContrast");
    expect(active.className).toContain("glim-active");
    const resting = within(bar()).getByRole("link", { name: "Backups" });
    expect(resting.className).not.toContain("bg-accent");
    expect(resting.className).not.toContain("glim-active");
  });
});

// The bar shows glyphs only, at every width and whatever the label settings
// say. A slot's word is its accessible name and its tip bubble, never a
// caption. A stored value of the retired bar setting is simply ignored.
describe("BottomNav glyph-only bar", () => {
  function allSlots(): HTMLElement[] {
    return Array.from(bar().querySelectorAll("div.grid.h-14 > *")) as HTMLElement[];
  }

  function stubWidth(wide: boolean) {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: wide,
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  }

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const modes = ["text", "textGlyph", "glyph", "reactive", "bogus"];

  for (const wide of [true, false]) {
    for (const mode of modes) {
      it(`shows no caption on a ${wide ? "wide" : "narrow"} screen with the stored mode ${mode}`, () => {
        stubWidth(wide);
        for (const key of ["bv-labels-bottombar", "bv-labels-sidebar", "bv-labels-buttons", "bv-labels-tabs"]) {
          localStorage.setItem(key, mode);
        }
        draw("/dashboard");
        const slots = allSlots();
        expect(slots).toHaveLength(4);
        for (const slot of slots) {
          expect(slot.textContent).toBe("");
          expect(slot.querySelector("span.sr-only")).toBeNull();
          expect(slot.querySelector("span.glim-label-reactive")).toBeNull();
          expect(slot.className).not.toContain("glim-reactive");
          expect(slot.style.getPropertyValue("--reactive-chars")).toBe("");
          expect(slot.querySelector("svg")).not.toBeNull();
        }
      });
    }
  }

  it("names every slot by its word through aria-label and the tip bubble", () => {
    draw("/dashboard");
    for (const slot of allSlots()) {
      expect(slot.getAttribute("aria-label")).toBeTruthy();
      expect(slot.getAttribute("title")).toBeNull();
      fireEvent.mouseEnter(slot);
      const bubble = document.body.querySelector(".glim-bubble");
      expect(bubble).not.toBeNull();
      expect(bubble!.textContent).toBe(slot.getAttribute("aria-label"));
      fireEvent.mouseLeave(slot);
      expect(document.body.querySelector(".glim-bubble")).toBeNull();
    }
    for (const name of ["Overview", "Backups", "Restore", "Storage locations"]) {
      expect(within(bar()).getByRole("link", { name })).toBeTruthy();
    }
  });

  it("centres the glyph alone in its 28px box", () => {
    draw("/dashboard");
    for (const slot of allSlots()) {
      const box = slot.querySelector("span.relative") as HTMLElement;
      expect(box.className).toContain("h-7");
      expect(box.className).toContain("[&_svg]:h-7");
      expect(slot.className).toContain("justify-center");
    }
  });
});

describe("BottomNav's count on Overview", () => {
  const LABEL = "Things that need you: 2";

  /** A container no schedule reaches and that has no backup. */
  const leftOut = (name: string): BackupItem => ({
    kind: "container",
    key: name,
    name,
    included: false,
    paused: false,
    effectiveSchedule: { kind: "none", spec: "", reason: "excluded" },
    lastBackup: 0,
    lastRunStatus: "",
    sourceBytes: 1,
    installed: true,
    runs: [],
  });

  const plex = { ...leftOut("plex"), lastBackup: 1_700_000_000, included: true, effectiveSchedule: { kind: "domain", spec: "daily 03:00" } } satisfies BackupItem;

  async function drawWithUnprotected(path: string, entries = [leftOut("gitea"), leftOut("immich"), plex]) {
    listItems.mockResolvedValue({ ok: true, items: entries, unlisted: [] });
    render(
      <MemoryRouter initialEntries={[path]}>
        <I18nProvider>
          <AttentionProvider settings={null}>
            <BottomNav scrollMainToTop={() => undefined} />
          </AttentionProvider>
        </I18nProvider>
      </MemoryRouter>,
    );
    await act(async () => {});
  }

  it("is grey on a resting slot", async () => {
    await drawWithUnprotected("/backups");
    const count = within(bar()).getByLabelText(LABEL);
    expect(count.textContent).toBe("2");
    expect(count.closest("a")?.getAttribute("href")).toBe("/dashboard");
    // index.css rests `.glim-nav-count--quiet` on grey and gives it the fill's
    // ink under `.glim-active`.
    expect(count.className).toContain("glim-nav-count--quiet");
    expect(count.className).not.toMatch(/status|\bbg-/);
    expect(count.closest(".glim-active")).toBeNull();
  });

  it("stands inside the filled slot on the current tab", async () => {
    await drawWithUnprotected("/dashboard");
    const count = within(bar()).getByLabelText(LABEL);
    expect(count.closest(".glim-active")).toBe(count.closest("a"));
  });

  it("is part of the slot's name", async () => {
    await drawWithUnprotected("/backups");
    expect(within(bar()).getByRole("link", { name: `Overview, ${LABEL}` })).toBeTruthy();
  });

  it("is absent before the first backup", async () => {
    await drawWithUnprotected("/backups", [leftOut("gitea"), leftOut("immich")]);
    expect(within(bar()).queryByLabelText(/Things that need you/)).toBeNull();
  });

  it("shows on no other slot and is absent while nothing needs the person", async () => {
    await drawWithUnprotected("/backups");
    expect(within(bar()).getAllByLabelText(/^Things that need you/)).toHaveLength(1);
    cleanup();
    draw("/backups");
    expect(within(bar()).queryByLabelText(/Things that need you/)).toBeNull();
  });
});
