// The window of another instance and a page opened through the fortress run in
// a sandbox without an origin, where WebKit and Chromium before 123 refuse to
// change the address. There the history entry carries the page instead, in
// `masked`, the field React Router reads before the address.

type Shown = Pick<Location, "pathname" | "search" | "hash">;

/** guardHistory lets a page without an origin move on where the browser refuses the address. */
export function guardHistory(): void {
  if (window.origin !== "null") return;
  for (const name of ["pushState", "replaceState"] as const) {
    const change = window.history[name].bind(window.history);
    window.history[name] = (state, unused, url) => {
      if (url == null) return change(state, unused);
      try {
        change({ ...state, masked: undefined }, unused, url);
      } catch {
        const { pathname, search, hash } = new URL(url, document.baseURI);
        change({ ...state, masked: { pathname, search, hash } satisfies Shown }, unused);
      }
    };
  }
}

/** pageAddress is the address of the page shown, which window.location misses where the browser refused it. */
export function pageAddress(): URL {
  const here = window.location.href;
  const shown = (window.history.state as { masked?: Shown } | null)?.masked;
  return new URL(shown ? shown.pathname + shown.search + shown.hash : here, here);
}

guardHistory();
