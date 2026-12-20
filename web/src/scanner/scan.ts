import jsQR from "jsqr";
import { openMainBackCamera } from "./camera";

/** How often a frame is read. A code held still is found within a few. */
const READ_MS = 150;
/** Frames are scaled down to this width before reading, which keeps the
 *  reading fast on an older phone and is plenty for a code filling the frame. */
const READ_WIDTH = 640;

/** What the page tells the app: the code it read, or that no camera opened. */
export type Told = { code: string } | { failed: true };

/** Shows the main back camera in `video` and tells the first QR code it sees. */
export async function scan(video: HTMLVideoElement, tell: (told: Told) => void): Promise<void> {
  try {
    video.srcObject = await openMainBackCamera();
    await video.play();
  } catch {
    tell({ failed: true });
    return;
  }
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d", { willReadFrequently: true })!;
  const timer = setInterval(() => {
    if (video.videoWidth === 0) return;
    canvas.width = Math.min(READ_WIDTH, video.videoWidth);
    canvas.height = Math.round((video.videoHeight * canvas.width) / video.videoWidth);
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    const code = jsQR(ctx.getImageData(0, 0, canvas.width, canvas.height).data, canvas.width, canvas.height);
    if (!code?.data) return;
    clearInterval(timer);
    tell({ code: code.data });
  }, READ_MS);
}
