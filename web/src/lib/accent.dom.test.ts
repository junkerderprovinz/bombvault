// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from "vitest";
import { DEFAULT_ACCENT, applyAccent } from "./accent";

beforeEach(() => {
  localStorage.clear();
});

describe("accent text on a colour the presets never come near", () => {
  const root = document.documentElement.style;

  it("leaves the ink to the stylesheet's OKLab step, which reads on them too", () => {
    for (const hex of ["#FAFAFA", "#0000FF", "#FFFF00", "#777777"]) {
      applyAccent(hex);
      expect(root.getPropertyValue("--accent-ink-light"), hex).toBe("");
      expect(root.getPropertyValue("--accent-ink-dark"), hex).toBe("");
    }
  });

  it("gives a mid-tone accent a hover of its own and drops it again for a preset", () => {
    applyAccent("#777777");
    expect(root.getPropertyValue("--accent-hover-light")).toMatch(/^#[0-9A-F]{6}$/);
    expect(root.getPropertyValue("--accent-hover-dark")).toBe("");
    applyAccent(DEFAULT_ACCENT);
    expect(root.getPropertyValue("--accent-hover-light")).toBe("");
  });

  it("gives Sunflower a deeper quiet-button fill on the light theme and drops it for a colour that clears the step", () => {
    applyAccent(DEFAULT_ACCENT);
    expect(root.getPropertyValue("--accent-raised-light")).toMatch(/^#[0-9A-F]{6}$/);
    expect(root.getPropertyValue("--accent-raised-dark")).toBe("");
    applyAccent("#1D99F3");
    expect(root.getPropertyValue("--accent-raised-light")).toBe("");
  });

  it("lets the stylesheet's step stand for a preset", () => {
    applyAccent("#0000FF");
    applyAccent(DEFAULT_ACCENT);
    expect(root.getPropertyValue("--accent-ink-light")).toBe("");
    expect(root.getPropertyValue("--accent-ink-dark")).toBe("");
  });
});
