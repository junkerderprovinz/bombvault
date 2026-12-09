// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { applyStoredTone, getTone, getToneStrength, setTone, setToneStrength } from "./look";

const root = document.documentElement;

afterEach(() => {
  localStorage.clear();
  root.style.removeProperty("--tone");
  root.removeAttribute("data-tone");
});

describe("the ground tone", () => {
  it("follows the accent while nothing is stored", () => {
    applyStoredTone();
    expect(getTone()).toBeUndefined();
    expect(root.style.getPropertyValue("--tone")).toBe("");
  });

  it("takes a colour of its own and keeps it over a reload", () => {
    setTone("#1D99F3");
    expect(root.style.getPropertyValue("--tone")).toBe("#1D99F3");
    root.style.removeProperty("--tone");
    applyStoredTone();
    expect(root.style.getPropertyValue("--tone")).toBe("#1D99F3");
  });

  it("goes back to the accent when the colour is taken away", () => {
    setTone("#1D99F3");
    setTone(undefined);
    expect(getTone()).toBeUndefined();
    expect(root.style.getPropertyValue("--tone")).toBe("");
  });

  it("ignores a stored value that is no colour", () => {
    localStorage.setItem("bv-tone", "url(evil)");
    applyStoredTone();
    expect(getTone()).toBeUndefined();
    expect(root.style.getPropertyValue("--tone")).toBe("");
  });
});

describe("the ground tone's strength", () => {
  it("is soft until another is chosen", () => {
    applyStoredTone();
    expect(getToneStrength()).toBe("soft");
    expect(root.getAttribute("data-tone")).toBe("soft");
  });

  it("stamps the chosen strength on the root", () => {
    setToneStrength("strong");
    expect(root.getAttribute("data-tone")).toBe("strong");
    expect(getToneStrength()).toBe("strong");
  });

  it("falls back to soft for a stored value it does not know", () => {
    localStorage.setItem("bv-tone-strength", "loud");
    applyStoredTone();
    expect(root.getAttribute("data-tone")).toBe("soft");
  });
});
