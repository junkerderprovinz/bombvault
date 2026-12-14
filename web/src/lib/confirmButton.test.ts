// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CONFIRM_ARMED_MS, confirmLabel, confirmPress, watchArmed } from "./confirmButton";

const TEXT = { delete: "Really delete?", remove: "Really remove?", overwrite: "Really overwrite?", wipe: "Really wipe it all?", armed: "Press again." };

describe("confirmPress", () => {
  it("arms a resting button without firing", () => {
    expect(confirmPress(false)).toEqual({ armed: true, fire: false });
  });

  it("fires an armed button and lets it rest", () => {
    expect(confirmPress(true)).toEqual({ armed: false, fire: true });
  });
});

describe("confirmLabel", () => {
  it("asks the question of the verb", () => {
    expect(confirmLabel(TEXT, "remove")).toBe("Really remove?");
  });

  it("defaults to the delete question", () => {
    expect(confirmLabel(TEXT)).toBe("Really delete?");
  });

  it("prefers a question of the caller's own", () => {
    expect(confirmLabel(TEXT, "delete", "Really delete the last copies too?")).toBe("Really delete the last copies too?");
  });
});

describe("watchArmed", () => {
  let root: HTMLElement;
  let outside: HTMLElement;
  let disarm: () => void;

  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML = '<span id="root"><button id="inside">a</button></span><button id="outside">b</button>';
    root = document.getElementById("root")!;
    outside = document.getElementById("outside")!;
    disarm = vi.fn();
  });

  afterEach(() => {
    vi.useRealTimers();
    document.body.innerHTML = "";
  });

  it("lets the button rest once its time runs out", () => {
    watchArmed(root, disarm);
    vi.advanceTimersByTime(CONFIRM_ARMED_MS - 1);
    expect(disarm).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(disarm).toHaveBeenCalledTimes(1);
  });

  it("lets it rest on Escape and keeps the key from closing a window around it", () => {
    watchArmed(root, disarm);
    const outer = vi.fn();
    document.addEventListener("keydown", outer);
    document.getElementById("inside")!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    document.removeEventListener("keydown", outer);
    expect(disarm).toHaveBeenCalledTimes(1);
    expect(outer).not.toHaveBeenCalled();
  });

  it("lets it rest when a press lands elsewhere but not inside", () => {
    watchArmed(root, disarm);
    document.getElementById("inside")!.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    expect(disarm).not.toHaveBeenCalled();
    outside.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    expect(disarm).toHaveBeenCalledTimes(1);
  });

  it("lets it rest when focus moves out and not when it moves within", () => {
    watchArmed(root, disarm);
    const inside = document.getElementById("inside")!;
    inside.dispatchEvent(new FocusEvent("focusout", { bubbles: true, relatedTarget: inside }));
    expect(disarm).not.toHaveBeenCalled();
    inside.dispatchEvent(new FocusEvent("focusout", { bubbles: true, relatedTarget: outside }));
    expect(disarm).toHaveBeenCalledTimes(1);
  });

  it("stops watching once the returned function runs", () => {
    const stop = watchArmed(root, disarm);
    stop();
    vi.advanceTimersByTime(CONFIRM_ARMED_MS * 2);
    outside.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    expect(disarm).not.toHaveBeenCalled();
  });
});
