// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { I18nProvider } from "../../lib/i18n";
import { GlyphMark, InstanceCard } from "./InstanceCard";

afterEach(cleanup);

function tileOf(card: React.ReactNode): HTMLElement {
  const { container } = render(<I18nProvider>{card}</I18nProvider>);
  return container.querySelector<HTMLElement>('[data-new="instances-card-logo"]')!;
}

describe("the tile of an instance card", () => {
  it("is filled with the accent and hands its ink to the mark", () => {
    const tile = tileOf(<InstanceCard cardKey="self" name="tower" kind="self" index={0} />);
    expect(tile.classList).toContain("bg-accent");
    expect(tile.classList).toContain("text-accentContrast");
  });

  it("shows the logo in one colour, drawn in the tile's ink", () => {
    const logo = tileOf(<InstanceCard cardKey="self" name="tower" kind="self" index={0} />).firstElementChild as HTMLElement;
    expect(logo.style.maskImage).toContain("/logo-mono.png");
    expect(logo.classList).toContain("bg-current");
  });

  it("draws a glyph in the same ink", () => {
    const tile = tileOf(
      <InstanceCard cardKey="zfs:1" name="nas" kind="zfs" index={0} mark={<GlyphMark><svg /></GlyphMark>} />,
    );
    expect(tile.firstElementChild!.className).not.toContain("--accent-glyph");
  });
});
