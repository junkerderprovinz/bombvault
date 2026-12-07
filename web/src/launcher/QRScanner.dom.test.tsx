// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render } from "@testing-library/react";
import { QRScanner } from "./QRScanner";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("QRScanner", () => {
  it("stops a camera that opens only after the window has closed", async () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    const stop = vi.fn();
    const stream = { getTracks: () => [{ stop }], getVideoTracks: () => [{ getSettings: () => ({ deviceId: "main" }) }] };
    let open: (s: typeof stream) => void = () => {};
    vi.stubGlobal("navigator", {
      mediaDevices: {
        getUserMedia: () => new Promise((resolve) => (open = resolve)),
        enumerateDevices: async () => [],
      },
    });

    const { unmount } = render(
      <QRScanner t={(k: string) => k} hint="" camera onAskCamera={() => {}} onScanned={() => {}} onClose={() => {}} />,
    );
    unmount();
    await act(async () => open(stream));

    expect(stop).toHaveBeenCalled();
  });
});
