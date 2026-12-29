// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";

import { en, I18nProvider } from "../../lib/i18n";
import { CardGrid, GlyphMark, InstanceCard } from "./InstanceCard";

let desktop = true;
const media = {
  get matches() {
    return desktop;
  },
  addEventListener() {},
  removeEventListener() {},
};

beforeEach(() => {
  desktop = true;
  vi.stubGlobal("matchMedia", () => media);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const card = () => document.querySelector<HTMLElement>("[data-instance]")!;
const mark = () => card().querySelector<HTMLElement>('[data-new="instances-card-logo"]')!;
const show = (node: React.ReactNode) => render(<I18nProvider>{node}</I18nProvider>);

describe("the mark of an instance card", () => {
  it("shows the logo in one colour, drawn in the tile's ink", () => {
    show(<InstanceCard cardKey="self" name="tower" kind="self" index={0} />);
    const logo = mark().firstElementChild as HTMLElement;
    expect(mark().closest(".glim-instance-mark")).toBeTruthy();
    expect(logo.style.maskImage).toContain("/logo-mono.png");
    expect(logo.classList).toContain("bg-current");
  });

  it("draws a glyph for what is no BombVault", () => {
    show(<InstanceCard cardKey="zfs:1" name="nas" kind="zfs" index={0} mark={<GlyphMark><svg data-testid="glyph" /></GlyphMark>} />);
    expect(mark().contains(screen.getByTestId("glyph"))).toBe(true);
  });
});

describe("pressing an instance card", () => {
  const onOpen = vi.fn();
  const removed = vi.fn();
  beforeEach(() => {
    onOpen.mockClear();
    removed.mockClear();
  });
  const openable = () =>
    show(<InstanceCard cardKey="t" name="Tower" kind="member" index={0} onOpen={onOpen} actions={<button type="button" onClick={removed}>Remove</button>} />);

  it("opens the instance from anywhere on a phone", () => {
    desktop = false;
    openable();
    fireEvent.click(screen.getByText("Tower"));
    expect(onOpen).toHaveBeenCalledOnce();
  });

  it("leaves a button on the card its own press", () => {
    desktop = false;
    openable();
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(removed).toHaveBeenCalledOnce();
    expect(onOpen).not.toHaveBeenCalled();
  });

  it("opens from its button alone in a wide window", () => {
    openable();
    fireEvent.click(screen.getByText("Tower"));
    expect(onOpen).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect(onOpen).toHaveBeenCalledOnce();
  });
});

describe("the cards of a page", () => {
  const grid = () =>
    show(
      <CardGrid title={en["instances.title"]} hueIndex={0}>
        <InstanceCard cardKey="t" name="Tower" kind="member" index={0} />
      </CardGrid>,
    );

  it("stand on the page beside the sidebar", () => {
    grid();
    expect(card().parentElement!.closest(".glim-card, .glim-notch-card, .glim-panel")).toBeNull();
  });

  it("of instances share a wider grid beside the sidebar, with the title for a screen reader", () => {
    show(
      <CardGrid wide title={en["instances.title"]} hueIndex={0}>
        <InstanceCard cardKey="t" name="Tower" kind="member" index={0} />
      </CardGrid>,
    );
    expect(card().parentElement!.className).toContain("37rem");
    expect(screen.getByRole("heading", { name: en["instances.title"] }).className).toBe("glim-sr-only");
  });

  it("gather on one card on a phone", () => {
    desktop = false;
    grid();
    expect(screen.getByText(en["instances.title"])).toBeTruthy();
    expect(card().parentElement!.closest(".glim-card, .glim-notch-card, .glim-panel")).toBeTruthy();
  });
});
