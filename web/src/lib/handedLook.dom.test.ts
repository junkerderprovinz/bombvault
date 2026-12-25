// @vitest-environment jsdom
// A remote window and a server's page in the Android app open in the look of
// the device in hand, and leave the look the shown server keeps as it is.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const SERVER = { "bv-theme": "light", "bv-lang": "fr", "bv-accent": "#1D99F3" };

let sent: Record<string, string>[] = [];

async function load() {
  vi.resetModules();
  const look = await import("./handedLook");
  const prefs = await import("./displayPrefs");
  return { ...look, ...prefs };
}

function serverKeeps(prefs: Record<string, string>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init?: RequestInit) => {
      if (init?.method === "PUT") sent.push(JSON.parse(String(init.body)));
      return { ok: true, json: async () => ({ ok: true, prefs, stored: Object.keys(prefs).length > 0 }) };
    }),
  );
}

beforeEach(() => {
  localStorage.clear();
  sent = [];
  serverKeeps(SERVER);
});

afterEach(() => {
  window.name = "";
  delete (window as { bombvaultApp?: unknown }).bombvaultApp;
  delete (window as { bombvaultDevice?: unknown }).bombvaultDevice;
  vi.unstubAllGlobals();
});

describe("the look a window is handed", () => {
  it("reaches a remote window by the name of its frame", async () => {
    const { lookName, takeHandedLook } = await load();
    window.name = lookName({ theme: "dark", lang: "de", oled: true });
    takeHandedLook(true);
    expect(localStorage.getItem("bv-theme")).toBe("dark");
    expect(localStorage.getItem("bv-lang")).toBe("de");
    expect(localStorage.getItem("bv-oled")).toBe("1");
  });

  it("leaves a page alone that is no remote window", async () => {
    const { lookName, takeHandedLook } = await load();
    window.name = lookName({ theme: "dark", lang: "de", oled: true });
    takeHandedLook(false);
    expect(localStorage.length).toBe(0);
  });

  it("comes from the phone inside the Android app", async () => {
    Object.assign(window, { bombvaultApp: {}, bombvaultDevice: { oled: false, theme: "dark", lang: "de" } });
    const { takeHandedLook } = await load();
    takeHandedLook(false);
    expect(localStorage.getItem("bv-theme")).toBe("dark");
    expect(localStorage.getItem("bv-lang")).toBe("de");
  });

  it("holds against the look the shown server keeps, which still gives the rest", async () => {
    const { lookName, takeHandedLook, sync } = await load();
    window.name = lookName({ theme: "dark", lang: "de", oled: false });
    takeHandedLook(true);
    await sync();
    expect(localStorage.getItem("bv-theme")).toBe("dark");
    expect(localStorage.getItem("bv-lang")).toBe("de");
    expect(localStorage.getItem("bv-accent")).toBe("#1D99F3");
  });

  it("stays out of what is saved on the shown server", async () => {
    const { lookName, takeHandedLook, sync, save } = await load();
    window.name = lookName({ theme: "dark", lang: "de", oled: false });
    takeHandedLook(true);
    await sync();
    localStorage.setItem("bv-accent", "#FF0000");
    save();
    expect(sent).toEqual([{ ...SERVER, "bv-accent": "#FF0000" }]);
  });

  it("seeds no server that has no look yet", async () => {
    serverKeeps({});
    const { lookName, takeHandedLook, sync } = await load();
    window.name = lookName({ theme: "dark", lang: "de", oled: false });
    takeHandedLook(true);
    await sync();
    expect(sent).toEqual([]);
  });

  it("gives way to a theme picked in the window, which the server then keeps", async () => {
    window.matchMedia = (() => ({ matches: false, addEventListener: () => {} })) as unknown as typeof window.matchMedia;
    const { lookName, takeHandedLook, sync } = await load();
    const { setTheme } = await import("./theme");
    window.name = lookName({ theme: "dark", lang: "de", oled: false });
    takeHandedLook(true);
    await sync();
    setTheme("dark");
    expect(sent).toEqual([{ ...SERVER, "bv-theme": "dark" }]);
  });
});
