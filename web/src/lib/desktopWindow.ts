// The desktop app's main window has no frame of its own on Windows and on most
// Linux desktops, so the page draws its title bar and asks Wails to move, size
// and close the window. The page does not load the Wails runtime: it calls the
// runtime's endpoint by object and method number, as @wailsio/runtime does,
// and posts drags and resizes to the webview's message channel, which Wails
// reads.

import { useEffect } from "react";

/** inAppWindow is whether this page runs in the desktop app's own window,
 *  which Wails serves from an origin of its own. */
export function inAppWindow(): boolean {
  return window.location.protocol === "wails:" || window.location.hostname === "wails.localhost";
}

// Where the window keeps, for its session, that the system draws its title bar.
const SYSTEM_FRAME = "bv-system-frame";

/** systemFrame is whether the window manager draws the title bar, which the
 *  app says with frame=system in the address it opens. A move to another page
 *  drops the query, and a reload there has to know all the same. */
function systemFrame(): boolean {
  const said = new URLSearchParams(window.location.search).get("frame") === "system";
  try {
    if (said) sessionStorage.setItem(SYSTEM_FRAME, "1");
    return said || sessionStorage.getItem(SYSTEM_FRAME) === "1";
  } catch {
    return said;
  }
}

/** drawsOwnFrame is whether the desktop app draws its title bar here. macOS
 *  keeps its native bar and the traffic lights people expect there, and KDE
 *  Plasma puts its bar on the window regardless. */
export function drawsOwnFrame(): boolean {
  return !/Macintosh/.test(navigator.userAgent) && !systemFrame();
}

// The runtime's window object and its methods, as messageprocessor_window.go
// numbers them.
const WINDOW = 6;
const WINDOW_CLOSE = 2;
const WINDOW_IS_MAXIMISED = 14;
const WINDOW_MINIMISE = 17;
const WINDOW_TOGGLE_MAXIMISE = 39;

async function windowCall(method: number): Promise<unknown> {
  const res = await fetch("/wails/runtime", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ object: WINDOW, method }),
  });
  if (!res.ok) throw new Error(res.statusText);
  return res.headers.get("Content-Type")?.includes("application/json") ? res.json() : res.text();
}

export async function minimiseWindow(): Promise<void> {
  await windowCall(WINDOW_MINIMISE);
}

export async function toggleMaximiseWindow(): Promise<void> {
  await windowCall(WINDOW_TOGGLE_MAXIMISE);
}

/** closeWindow asks the way the native close button does, so the app still
 *  hides to the tray instead of quitting. */
export async function closeWindow(): Promise<void> {
  await windowCall(WINDOW_CLOSE);
}

export async function isWindowMaximised(): Promise<boolean> {
  return (await windowCall(WINDOW_IS_MAXIMISED)) === true;
}

type Channel = { postMessage(message: string): void };
type WailsHost = {
  chrome?: { webview?: Channel };
  webkit?: { messageHandlers?: { external?: Channel } };
};

function post(message: string) {
  const host = window as unknown as WailsHost;
  (host.chrome?.webview ?? host.webkit?.messageHandlers?.external)?.postMessage(message);
}

/** startWindowDrag hands a press that has started to move to the system,
 *  which moves the window from there. */
export function startWindowDrag(): void {
  post("wails:drag");
}

/** A resize edge by the name Wails takes it in `wails:resize:<edge>`, or ""
 *  inside the window. */
export type ResizeEdge = "" | "n-resize" | "s-resize" | "e-resize" | "w-resize" | "ne-resize" | "nw-resize" | "se-resize" | "sw-resize";

// How close to a side the pointer grabs it, and how far a corner reaches
// along the sides.
const EDGE = 5;
const CORNER = 15;

/** edgeAt names the side or corner of a width by height window that the
 *  point x,y grabs. */
export function edgeAt(x: number, y: number, width: number, height: number): ResizeEdge {
  const left = x < EDGE;
  const right = width - x <= EDGE;
  const top = y < EDGE;
  const bottom = height - y <= EDGE;
  const nearLeft = x < CORNER;
  const nearRight = width - x <= CORNER;
  const nearTop = y < CORNER;
  const nearBottom = height - y <= CORNER;
  if ((bottom && nearRight) || (right && nearBottom)) return "se-resize";
  if ((bottom && nearLeft) || (left && nearBottom)) return "sw-resize";
  if ((top && nearLeft) || (left && nearTop)) return "nw-resize";
  if ((top && nearRight) || (right && nearTop)) return "ne-resize";
  if (left) return "w-resize";
  if (right) return "e-resize";
  if (top) return "n-resize";
  if (bottom) return "s-resize";
  return "";
}

const CURSOR: Record<Exclude<ResizeEdge, "">, string> = {
  "n-resize": "ns-resize",
  "s-resize": "ns-resize",
  "e-resize": "ew-resize",
  "w-resize": "ew-resize",
  "ne-resize": "nesw-resize",
  "sw-resize": "nesw-resize",
  "nw-resize": "nwse-resize",
  "se-resize": "nwse-resize",
};

/**
 * useEdgeResize lets the frameless window be resized from its edges: the page
 * shows the resize cursor at an edge and, once the button goes down there and
 * the pointer moves, hands the resize to Wails. A maximised window passes
 * false, as it has no edge to pull and its corner belongs to close.
 */
export function useEdgeResize(active: boolean): void {
  useEffect(() => {
    if (!inAppWindow() || !active) return;
    let edge: ResizeEdge = "";
    let armed = false;
    const move = (e: MouseEvent) => {
      if (armed && edge) {
        armed = false;
        post(`wails:resize:${edge}`);
        return;
      }
      edge = edgeAt(e.clientX, e.clientY, window.innerWidth, window.innerHeight);
      document.body.style.cursor = edge ? CURSOR[edge] : "";
    };
    const down = (e: MouseEvent) => {
      armed = e.button === 0 && edge !== "";
      if (armed) e.preventDefault();
    };
    const up = () => {
      armed = false;
    };
    window.addEventListener("mousemove", move);
    window.addEventListener("mousedown", down, true);
    window.addEventListener("mouseup", up);
    return () => {
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mousedown", down, true);
      window.removeEventListener("mouseup", up);
      document.body.style.cursor = "";
    };
  }, [active]);
}
