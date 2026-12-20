import { afterEach, describe, expect, it, vi } from "vitest";
import { mainBackCamera, openMainBackCamera } from "./camera";

const camera = (deviceId: string, label: string) => ({ kind: "videoinput", deviceId, label }) as MediaDeviceInfo;

describe("mainBackCamera", () => {
  it("takes the back camera Android numbers first, not the telephoto the browser picks", () => {
    const devices = [
      camera("tele", "camera2 4, facing back"),
      camera("front", "camera2 1, facing front"),
      camera("main", "camera2 0, facing back"),
      camera("wide", "camera2 2, facing back"),
    ];
    expect(mainBackCamera(devices)).toBe("main");
  });

  it("leaves the choice to the browser when the labels name no back camera", () => {
    expect(mainBackCamera([camera("a", ""), camera("b", "camera2 1, facing front")])).toBeUndefined();
  });
});

describe("openMainBackCamera", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("lets go of another lens before it opens the main one", async () => {
    const stop = vi.fn();
    const stream = (deviceId: string) => ({ getTracks: () => [{ stop }], getVideoTracks: () => [{ getSettings: () => ({ deviceId }) }] });
    const main = stream("main");
    const getUserMedia = vi.fn().mockResolvedValueOnce(stream("tele")).mockResolvedValueOnce(main);
    vi.stubGlobal("navigator", {
      mediaDevices: { getUserMedia, enumerateDevices: async () => [camera("tele", "camera2 4, facing back"), camera("main", "camera2 0, facing back")] },
    });

    expect(await openMainBackCamera()).toBe(main);
    expect(stop).toHaveBeenCalledOnce();
    expect(getUserMedia).toHaveBeenLastCalledWith({ video: { deviceId: { exact: "main" } }, audio: false });
  });
});
