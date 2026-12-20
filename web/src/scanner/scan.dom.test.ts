// @vitest-environment jsdom
import jsQR from "jsqr";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { scan } from "./scan";

vi.mock("jsqr", () => ({ default: vi.fn() }));

const stream = { getTracks: () => [], getVideoTracks: () => [{ getSettings: () => ({ deviceId: "main" }) }] };

function picture() {
  const video = document.createElement("video");
  Object.defineProperties(video, { videoWidth: { value: 1280 }, videoHeight: { value: 720 }, play: { value: async () => {} } });
  return video;
}

function camera(getUserMedia: () => Promise<unknown>) {
  vi.stubGlobal("navigator", { mediaDevices: { getUserMedia, enumerateDevices: async () => [] } });
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    drawImage: () => {},
    getImageData: () => ({ data: new Uint8ClampedArray() }),
  } as unknown as CanvasRenderingContext2D as never);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("scan", () => {
  it("tells a code held still once", async () => {
    camera(async () => stream);
    vi.mocked(jsQR).mockReturnValueOnce(null).mockReturnValue({ data: "twelve words" } as ReturnType<typeof jsQR>);
    const tell = vi.fn();

    await scan(picture(), tell);
    vi.advanceTimersByTime(2000);

    expect(tell.mock.calls).toEqual([[{ code: "twelve words" }]]);
  });

  it("says that the camera did not open", async () => {
    camera(async () => Promise.reject(new Error("in use")));
    const tell = vi.fn();

    await scan(picture(), tell);

    expect(tell.mock.calls).toEqual([[{ failed: true }]]);
  });
});
