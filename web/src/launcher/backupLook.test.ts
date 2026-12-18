// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { collectLook, putLook } from "./backupLook";

afterEach(() => localStorage.clear());

describe("the look a settings file carries", () => {
  it("collects the look and the language and leaves the rest", () => {
    localStorage.setItem("bv-theme", "dark");
    localStorage.setItem("bv-lang", "de");
    localStorage.setItem("bv-launcher-seen", "{}");
    localStorage.setItem("bv-launcher-preview", "[]");
    localStorage.setItem("something-else", "x");

    expect(collectLook(localStorage)).toEqual({ "bv-theme": "dark", "bv-lang": "de" });
  });

  it("puts only the look keys back, and only as text", () => {
    putLook(localStorage, { "bv-accent": "teal", "bv-launcher-seen": "{}", "other": "x" });

    expect(localStorage.getItem("bv-accent")).toBe("teal");
    expect(localStorage.getItem("bv-launcher-seen")).toBeNull();
    expect(localStorage.getItem("other")).toBeNull();
  });
});
