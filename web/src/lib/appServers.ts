// A server's own interface, opened in the Android app, reaches the app over a
// message port only a page inside the app has.
type Port = { postMessage(data: string): void };

function appPort(): Port | null {
  return (window as unknown as { bombvaultApp?: Port }).bombvaultApp ?? null;
}

/** inApp says whether the page runs inside the Android app. */
export function inApp(): boolean {
  return appPort() !== null;
}

/** goHome has the app leave this server for its own overview. */
export function goHome() {
  appPort()?.postMessage(JSON.stringify({ op: "home" }));
}
