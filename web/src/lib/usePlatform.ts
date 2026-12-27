import { useEffect, useState } from "react";
import { getHealth, getSettings } from "./api";

interface Host {
  kind: string;
  sandboxed: boolean;
}

// The host does not change while a page is open, so one request serves every card.
let host: Promise<Host> | null = null;

/** The platform of BombVault's desktop app, which backs up the folders of the
 *  one computer it runs on. */
export const DESKTOP = "desktop";

// The last answer, so the navigation of the desktop app does not show the
// server's for a moment on every start.
const REMEMBERED = "bv-platform";

function remembered(): string {
  try {
    return localStorage.getItem(REMEMBERED) ?? "";
  } catch {
    return "";
  }
}

function loadHost(): Promise<Host> {
  if (!host) {
    host = getSettings().then(
      (r) => {
        const kind = r.platform ?? "";
        try {
          localStorage.setItem(REMEMBERED, kind);
        } catch {
          /* the next start asks again */
        }
        return { kind, sandboxed: r.sandboxed ?? false };
      },
      () => ({ kind: "", sandboxed: false }),
    );
  }
  return host;
}

/** The platform of BombVault Rescue, the stick that starts a computer to
 *  write an image back. It shows only its own screens. */
export const RESCUE = "rescue";

/** usePlatform is the kind of system BombVault runs on: "unraid", "truenas",
 *  "generic", "desktop" or "rescue", and "" until the answer is in. */
export function usePlatform(): string {
  const [kind, setKind] = useState(remembered);
  useEffect(() => {
    let alive = true;
    void loadHost().then((h) => {
      if (alive) setKind(h.kind);
    });
    return () => {
      alive = false;
    };
  }, []);
  return kind;
}

/** useDesktopApp is whether this is the desktop app, which shows only what one
 *  computer needs. */
export function useDesktopApp(): boolean {
  return usePlatform() === DESKTOP;
}

/** useSandboxed is whether this is the Flatpak of the desktop app, which has
 *  no disk images, no protected folder and no rescue stick. False until the
 *  answer is in. */
export function useSandboxed(): boolean {
  const [sandboxed, setSandboxed] = useState(false);
  useEffect(() => {
    let alive = true;
    void loadHost().then((h) => {
      if (alive) setSandboxed(h.sandboxed);
    });
    return () => {
      alive = false;
    };
  }, []);
  return sandboxed;
}

/** The platform of a phone, which backs up its folders and, with root, its apps. */
export const ANDROID = "android";

/** useAndroid is whether this is BombVault on a phone. */
export function useAndroid(): boolean {
  return usePlatform() === ANDROID;
}

/** useNavHost is the device the navigation is drawn for. */
export function useNavHost(): boolean | "android" {
  const kind = usePlatform();
  return kind === ANDROID ? "android" : kind === DESKTOP;
}

/** isDesktopApp is useDesktopApp for code outside a component, from the answer
 *  this browser last kept. The app's frame asks for it on every start. */
export function isDesktopApp(): boolean {
  return remembered() === DESKTOP;
}

let hostOs: Promise<string> | null = null;

/** useHostOs is the system the desktop app runs on, as /api/health names it,
 *  and "" until the answer is in or when asked is false. */
export function useHostOs(asked: boolean): string {
  const [os, setOs] = useState("");
  useEffect(() => {
    if (!asked) return;
    hostOs ??= getHealth().then(
      (h) => h.os ?? "",
      () => {
        hostOs = null;
        return "";
      }
    );
    let alive = true;
    void hostOs.then((name) => {
      if (alive) setOs(name);
    });
    return () => {
      alive = false;
    };
  }, [asked]);
  return asked ? os : "";
}

// The pages a server has and the desktop app does not: the welcome and the
// overview of a server's sections, findings, host snapshots and ZFS servers.
const SERVER_ONLY = ["/welcome", "/dashboard", "/anomalies", "/snapshots", "/instances/zfs"];

/** serverOnly is a page the desktop app sends to its folders instead. */
export function serverOnly(pathname: string): boolean {
  return SERVER_ONLY.some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

/** desktopOnly is a page of the desktop app, the images of its whole disks,
 *  which a server sends to its overview instead. */
export function desktopOnly(pathname: string): boolean {
  return pathname === "/disks" || pathname.startsWith("/disks/");
}
