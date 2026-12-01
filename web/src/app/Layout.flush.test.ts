// The page column starts and ends where the chrome does: its first card's edge
// stands on the rail's top line, and bottom padding inside the scroll
// container can never be scrolled away and leaves the last card short of it.
// On the desktop that chrome is the rail, on a phone the bottom bar with the
// sticky action bar above it, so both scrollers are checked. This reads
// Layout.tsx, because jsdom does no layout and a render test could only
// compare the same class string.
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const layout = readFileSync(join(here, "Layout.tsx"), "utf8");

// The per-route wrapper inside <main>, the only element with glim-page-enter.
const pageWrapper = /className="glim-page-enter([^"]*)"/.exec(layout);

// The desktop scroller, the <main> written on one line.
const desktopMain = /<main id="bv-main" className="([^"]*)"/.exec(layout);

// The phone scroller: the one ternary branch whose <main> carries the 16px
// gutter class itself (the desktop main stays gutter-free; the frame owns it
// there). `\s+` between the attributes tolerates the phone branch's wrapped
// JSX (its safe-area classes make the line long enough to be split); only
// The attribute order is fixed, so the match cannot land on the
// desktop main.
const mobileMain = /<main\s+id="bv-main"\s+className="([^"]*p-4[^"]*)"/.exec(layout);

describe("the scrolling page column", () => {
  it("has a page wrapper", () => {
    expect(pageWrapper).not.toBeNull();
  });

  it("carries no bottom padding, so the last card ends level with the rail", () => {
    const cls = pageWrapper![1];
    expect(cls).toContain("pb-0");
    expect(/\bpb-(?!0\b)\d/.test(cls)).toBe(false);
    expect(/\bpy-\d/.test(cls)).toBe(false);
  });

  it("reaches up through the gutter and pads its top by as much, so the first card's edge meets the rail's top line", () => {
    expect(desktopMain![1]).toContain("-mt-4");
    expect(pageWrapper![1]).toContain("pt-4");
  });

  it("stands 2rem from the rail, the 1rem gutter and 1rem of its own, and keeps 2rem at its end", () => {
    const cls = pageWrapper![1];
    expect(cls).toContain("ps-4");
    expect(cls).toContain("pe-8");
    expect(/\bpx-\d/.test(cls)).toBe(false);
  });

  it("has a phone scroller", () => {
    expect(mobileMain).not.toBeNull();
  });

  it("carries no bottom padding on the phone scroller, so the sticky action bar reaches the bottom bar", () => {
    const cls = mobileMain![1];
    expect(cls).toContain("p-4");
    expect(cls).toContain("pb-0");
    expect(/\bpb-(?!0\b)\d/.test(cls)).toBe(false);
    expect(/\bpy-\d/.test(cls)).toBe(false);
  });
});
