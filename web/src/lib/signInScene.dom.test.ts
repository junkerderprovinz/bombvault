// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { collect } from "./displayPrefs";
import { LOGO_MARK, storedScene, storeScene } from "./signInScene";

afterEach(() => localStorage.clear());

describe("the logo on the sign-in page", () => {
  const root = new DOMParser().parseFromString(LOGO_MARK.svg, "image/svg+xml");
  const sheetWith = (selector: string) => root.querySelector(selector)?.closest("[data-sheet]")?.getAttribute("data-sheet");

  it("lies in four sheets, the case, its fittings, the flame and the bomb", () => {
    expect(new Set([...root.querySelectorAll("[data-sheet]")].map((el) => el.getAttribute("data-sheet")))).toEqual(new Set(["0", "1", "2", "3"]));
    expect(sheetWith('rect[width="37.63"]')).toBe("0");
    expect(sheetWith('circle[r="19.11"]')).toBe("1");
    expect(sheetWith('path[fill="#e2a700"]')).toBe("2");
    expect(sheetWith('circle[r="16.55"]')).toBe("3");
  });

  it("has only the back of the case outside the sheets", () => {
    const loose = [...root.querySelectorAll("path, rect, circle")].filter((shape) => !shape.closest("[data-sheet]"));
    expect(loose.map((shape) => shape.getAttribute("fill"))).toEqual(["#c6c6c6", "#7e8182", "#c6c6c6"]);
  });
});

describe("the sign-in screen of this browser", () => {
  it("is the particles until another one is picked", () => {
    expect(storedScene()).toBe("grains");
    storeScene("glass");
    expect(storedScene()).toBe("glass");
  });

  it("stays out of the look the server hands to other browsers", () => {
    storeScene("paper");
    expect(collect()).toEqual({});
  });
});
