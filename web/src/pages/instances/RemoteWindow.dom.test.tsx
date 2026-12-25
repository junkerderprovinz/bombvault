// @vitest-environment jsdom
// The remote window shows another instance's whole interface in a sandboxed
// frame. The frame has no way into this page, and a refusal reads as a
// sentence in the reader's language.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";

import { ApiError } from "../../lib/api";
import { I18nProvider, en } from "../../lib/i18n";
import { RemoteWindow } from "./RemoteWindow";

let opening: Promise<string>;

vi.mock("../../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../lib/api")>();
  return { ...actual, openMemberWindow: () => opening };
});

function show(onClose = () => {}) {
  render(
    <I18nProvider>
      <RemoteWindow memberId="m1" name="Testinstanz B" onClose={onClose} />
    </I18nProvider>,
  );
}

async function settle() {
  await act(async () => {
    await Promise.resolve();
  });
}

describe("RemoteWindow", () => {
  beforeEach(() => {
    opening = Promise.resolve("/remote/m1/ABCDEFGHIJKLMNOPQRSTUVWXYZ/".replace("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "A".repeat(26)));
  });
  afterEach(cleanup);

  it("names the instance in the top bar", async () => {
    show();
    await settle();
    expect(screen.getByRole("heading", { name: en["instances.remoteTitle"].replace("{name}", "Testinstanz B") })).toBeTruthy();
  });

  it("puts Close at the right end of the top bar, after the name", async () => {
    show();
    await settle();
    const heading = screen.getByRole("heading");
    const close = screen.getByRole("button", { name: en["common.close"] });
    expect(heading.parentElement).toBe(close.parentElement);
    expect(heading.compareDocumentPosition(close) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(close.parentElement?.className).toContain("justify-between");
  });

  it("shows the instance in a frame that cannot reach this page", async () => {
    show();
    await settle();
    const frame = screen.getByTitle("Testinstanz B") as HTMLIFrameElement;
    expect(frame.getAttribute("src")).toBe(`/remote/m1/${"A".repeat(26)}/`);
    const sandbox = frame.getAttribute("sandbox") ?? "";
    expect(sandbox.split(" ").sort()).toEqual(["allow-downloads", "allow-forms", "allow-popups", "allow-scripts"]);
    expect(frame.getAttribute("referrerpolicy")).toBe("no-referrer");
  });

  it("names the frame after the look and language of this page", async () => {
    localStorage.setItem("bv-theme", "dark");
    localStorage.setItem("bv-oled", "1");
    localStorage.setItem("bv-lang", "de");
    show();
    await settle();
    expect(document.querySelector("iframe")?.getAttribute("name")).toBe("theme=dark&lang=de&oled=1");
    localStorage.clear();
  });

  it("closes with the button and with Escape", async () => {
    const closed = vi.fn();
    show(closed);
    await settle();
    fireEvent.click(screen.getByRole("button", { name: en["common.close"] }));
    fireEvent.keyDown(document, { key: "Escape" });
    expect(closed).toHaveBeenCalledTimes(2);
  });

  it.each([
    ["instance-too-old", "instances.remoteTooOld"],
    ["instance-needs-signin", "instances.remoteNeedsSignin"],
  ] as const)("explains a refusal with the code %s", async (code, key) => {
    opening = Promise.reject(new ApiError(403, "x", code));
    show();
    await settle();
    expect(screen.getByRole("alert").textContent).toBe(en[key]);
    expect(document.querySelector("iframe")).toBeNull();
  });

  it("says why an opening failed that has no sentence of its own", async () => {
    opening = Promise.reject(new ApiError(504, "The instance took too long"));
    show();
    await settle();
    expect(screen.getByRole("alert").textContent).toBe(en["instances.remoteFailed"].replace("{reason}", "The instance took too long"));
  });
});
