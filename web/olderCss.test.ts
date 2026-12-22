import { describe, expect, it } from "vitest";

import { olderCss } from "./olderCss.ts";

const layers = "@layer base, utilities;";

describe("olderCss", () => {
  it("keeps the order of the layers by weight alone", () => {
    expect(
      olderCss(
        `${layers}@layer utilities{.a{color:red}}@layer base{#b p,::before{color:blue}}.c{color:lime}`,
      ),
    ).toBe(":not(#\\#).a{color:red}#b p,::before{color:blue}:not(#\\#):not(#\\#).c{color:lime}");
  });

  it("puts the weight behind a type selector", () => {
    expect(olderCss(`${layers}@layer base{}@layer utilities{p.x,*{color:red}}`)).toBe(
      "p:not(#\\#).x,*:not(#\\#){color:red}",
    );
  });

  it("turns the order round for important declarations", () => {
    expect(olderCss("@layer base{.a{color:red!important;top:0}}.b{color:blue!important}")).toBe(
      ".a{top:0}:not(#\\#).a{color:red!important}.b{color:blue!important}",
    );
  });

  it("leaves the steps of an animation alone", () => {
    expect(olderCss("@layer base{@keyframes k{from{top:0}50%{top:1px}}}")).toBe(
      "@keyframes k{from{top:0}50%{top:1px}}",
    );
  });

  it("leaves out revert-layer, which would reach past the page without layers", () => {
    expect(olderCss(".a{color:revert-layer;top:0}")).toBe(".a{top:0}");
  });

  it("refuses a layer without a name", () => {
    expect(() => olderCss("@layer{.a{top:0}}")).toThrow(/layer/);
  });

  it("writes a width range as min-width and max-width", () => {
    expect(olderCss("@media (width<=40rem){.a{top:0}}@media not all and (width>=48rem){.a{top:0}}")).toBe(
      "@media (max-width:40rem){.a{top:0}}@media not all and (min-width:48rem){.a{top:0}}",
    );
  });

  it("measures the window where a rule asks for its container", () => {
    expect(
      olderCss(
        "@container row (width<=30rem){.a{top:0}}@container not (width>=36rem){.a{top:0}}@container (width>=64rem){.a{top:0}}",
      ),
    ).toBe(
      "@media (max-width:30rem){.a{top:0}}@media not all and (min-width:36rem){.a{top:0}}@media (min-width:64rem){.a{top:0}}",
    );
  });

  it("gives a selector the browser may not know a rule of its own", () => {
    expect(olderCss(".a,.b:has(.c){top:0}").split("\n")).toEqual([".a{top:0}", ".b:has(.c){top:0}"]);
  });

  it("reads dvh as vh", () => {
    expect(olderCss(".a{height:calc(100dvh - 2rem)}")).toBe(".a{height:calc(100vh - 2rem)}");
  });

  it("takes the stronger colour of a mix", () => {
    expect(olderCss(".a{background:color-mix(in oklab, var(--x), var(--y) 10%)}")).toBe(
      ".a{background:var(--x)}",
    );
    expect(olderCss(".a{background:color-mix(in oklab, var(--x) 12%, var(--y))}")).toBe(
      ".a{background:var(--y)}",
    );
    expect(olderCss(".a{background:color-mix(in srgb, var(--x), color-mix(in srgb, red, blue) 70%)}")).toBe(
      ".a{background:red}",
    );
  });

  it("drops a faint wash and keeps a faint word", () => {
    expect(olderCss(".a{background:color-mix(in oklab, var(--x) 12%, transparent)}")).toBe(
      ".a{background:transparent}",
    );
    expect(olderCss(".a{background:color-mix(in oklab, var(--x) 60%, transparent)}")).toBe(
      ".a{background:var(--x)}",
    );
    expect(olderCss(".a{color:color-mix(in oklab, var(--x) 38%, transparent)}")).toBe(".a{color:var(--x)}");
  });

  it("writes oklch as rgb", () => {
    expect(olderCss(".a{color:oklch(62.8% .2577 29.23);fill:oklch(100% 0 0/.08)}")).toBe(
      ".a{color:rgba(255,0,0,1);fill:rgba(255,255,255,0.08)}",
    );
  });

  it("thins out a status colour in both schemes", () => {
    const css = olderCss(
      ":root{--status-ok-solid:var(--l,oklch(0% 0 0))var(--d,#fff)}.a{background:color-mix(in srgb, var(--status-ok-solid) 17%, transparent)}",
    );
    expect(css).toContain(".a{background:var(--l,rgba(0,0,0,0.17))var(--d,rgba(255,255,255,0.17))}");
  });

  it("works from the mix and not from the full colour the build puts in front of it", () => {
    expect(
      olderCss(
        ".a{background:var(--x)}@supports (color:color-mix(in lab, red, red)){.a{background:color-mix(in srgb, var(--x) 9%, transparent)}}",
      ),
    ).toBe(".a{background:var(--x)}.a{background:transparent}");
  });

  it("gives an empty fallback the space older browsers want", () => {
    expect(olderCss(".a{filter:var(--x,) var(--y,)}")).toBe(".a{filter:var(--x, ) var(--y, )}");
  });

  it("builds one transform from the single ones", () => {
    const css = olderCss(
      ".a{translate:var(--x) calc(1px + 2px);rotate:45deg;scale:95%}.b{transform:none;scale:none}",
    );
    expect(css).toContain("--older-translate:translate(var(--x), calc(1px + 2px))");
    expect(css).toContain("--older-rotate:rotate(45deg)");
    expect(css).toContain("--older-scale:scale(0.95)");
    expect(css).toContain(
      "transform:var(--older-translate, ) var(--older-rotate, ) var(--older-scale, ) var(--older-transform, )",
    );
    expect(css).toContain('@property --older-translate{syntax:"*";inherits:false}');
    expect(css).toContain("--older-transform: ;");
    expect(css).not.toMatch(/[;{](translate|rotate|scale):/);
  });

  it("writes Tailwind's scale as a number", () => {
    expect(olderCss(".a{--tw-scale-x:105%}")).toBe(".a{--tw-scale-x:1.05}");
  });

  it("writes the single transforms of an animation step as one", () => {
    expect(olderCss("@keyframes k{to{translate:0 4px;scale:1.2}}")).toBe(
      "@keyframes k{to{transform:translate(0, 4px) scale(1.2)}}",
    );
  });

  it("moves a transition to the one transform", () => {
    expect(olderCss(".a{transition:translate .2s,opacity .2s}")).toBe(
      ".a{transition:transform .2s,opacity .2s}",
    );
  });
});
