// @vitest-environment jsdom
// @vitest-environment-options { "url": "http://wails.localhost/" }
import { afterEach, describe, expect, it } from "vitest";

import { drawsOwnFrame } from "./desktopWindow";

function open(address: string) {
  window.history.replaceState(null, "", address);
}

afterEach(() => {
  sessionStorage.clear();
  open("/");
});

describe("the title bar of the desktop app's window", () => {
  it("is the page's own where the app says nothing", () => {
    expect(drawsOwnFrame()).toBe(true);
  });

  it("is left to the window manager where the app says it draws one", () => {
    open("/?frame=system");
    expect(drawsOwnFrame()).toBe(false);
  });

  it("stays with the window manager on a page whose address has lost the word", () => {
    open("/?frame=system");
    drawsOwnFrame();
    open("/settings");
    expect(drawsOwnFrame()).toBe(false);
  });
});
