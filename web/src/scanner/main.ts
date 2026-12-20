import { scan } from "./scan";

declare global {
  interface Window {
    /** The message port the Android app puts on this page. */
    bombvaultScanner?: { postMessage(text: string): void };
  }
}

void scan(document.querySelector("video")!, (told) => window.bombvaultScanner?.postMessage(JSON.stringify(told)));
