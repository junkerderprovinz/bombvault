// The main window's stand-in for the service: it answers the app with the
// Playwright staging of web/e2e/desktop.ts, the app on Anna's laptop, and
// speaks the small part of Playwright's Page and Route that staging uses.
// What the staging leaves to the server goes to the preview's Go stand-in,
// which also knows how the laptop runs, so the app and the tray window agree.
import { stageDesktop, type DesktopMode } from "@e2e/desktop";

type Matcher = string | RegExp | ((url: URL) => boolean);
type Handler = (route: FakeRoute) => unknown;
interface Entry {
  match: (url: URL) => boolean;
  handler: Handler;
}

const realFetch = window.fetch.bind(window);
const entries: Entry[] = [];

function globToRegExp(glob: string): RegExp {
  let re = "";
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i];
    if (c === "*" && glob[i + 1] === "*") {
      re += ".*";
      i++;
    } else if (c === "*") re += "[^/]*";
    else re += c.replace(/[.+?^${}()|[\]\\]/g, "\\$&");
  }
  return new RegExp(`^${re}$`);
}

function matcher(m: Matcher): (url: URL) => boolean {
  if (typeof m === "function") return m;
  if (m instanceof RegExp) return (url) => m.test(url.href);
  const re = globToRegExp(m);
  return (url) => re.test(url.href) || re.test(url.origin + url.pathname);
}

type Outcome = { kind: "fulfill"; response: Response } | { kind: "fallback" } | { kind: "continue" } | { kind: "abort" };

class FakeRoute {
  outcome: Outcome | null = null;
  constructor(
    private req: Request,
    private body: string | null,
  ) {}
  request() {
    const { req, body } = this;
    return {
      url: () => req.url,
      method: () => req.method,
      headers: () => Object.fromEntries(req.headers.entries()),
      postData: () => body,
      postDataJSON: () => (body ? JSON.parse(body) : null),
    };
  }
  async fulfill(o: { status?: number; json?: unknown; body?: string; contentType?: string; headers?: Record<string, string>; response?: Response }) {
    const headers = new Headers(o.headers ?? (o.response ? Object.fromEntries(o.response.headers.entries()) : {}));
    let body: string | null = o.body ?? null;
    if (o.json !== undefined) {
      body = JSON.stringify(o.json);
      headers.set("content-type", "application/json");
    } else if (body === null && o.response) body = await o.response.text();
    if (o.contentType) headers.set("content-type", o.contentType);
    this.outcome = { kind: "fulfill", response: new Response(body, { status: o.status ?? o.response?.status ?? 200, headers }) };
  }
  async fallback() {
    this.outcome = { kind: "fallback" };
  }
  async continue() {
    this.outcome = { kind: "continue" };
  }
  async abort() {
    this.outcome = { kind: "abort" };
  }
  fetch() {
    return realFetch(this.req.url, { method: this.req.method, headers: this.req.headers, body: this.body ?? undefined });
  }
}

// The looks the staging stores go in on the first start only, so a theme or
// language picked in the app survives the reloads a change of mode brings.
const SEEN = "bv-desktop-preview-seen";
const first = localStorage.getItem(SEEN) === null;

const page = {
  async route(m: Matcher, handler: Handler) {
    entries.unshift({ match: matcher(m), handler });
  },
  async unrouteAll() {
    entries.length = 0;
  },
  async addInitScript(fn: (arg: unknown) => void, arg?: unknown) {
    if (first) fn(arg);
  },
  context() {
    return page;
  },
};

async function laptopMode(): Promise<DesktopMode> {
  const state = (await (await realFetch("/api/desk/state")).json()) as { home?: { plans: boolean } };
  if (!state.home) return "alone";
  return state.home.plans ? "planned" : "member";
}

const ready = (async () => {
  const lang = navigator.language.toLowerCase().startsWith("de") ? "de" : "en";
  const theme = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  await stageDesktop(page as never, await laptopMode(), { lang, theme });
  localStorage.setItem(SEEN, "1");
})();

// Joining or leaving tower here changes how the laptop runs for the tray too.
function tell(url: URL, method: string) {
  if (url.pathname === "/api/group/join") void realFetch("/api/preview/joined", { method: "POST" });
  if (url.pathname === "/api/group" && method === "DELETE") void realFetch("/api/preview/left", { method: "POST" });
}

window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
  await ready;
  const req = new Request(input, init);
  const url = new URL(req.url);
  if (url.origin !== location.origin) return realFetch(input, init);
  const body = init?.body != null ? String(init.body) : req.method === "GET" || req.method === "HEAD" ? null : await req.clone().text();
  for (const entry of entries) {
    if (!entry.match(url)) continue;
    const route = new FakeRoute(req, body);
    await entry.handler(route);
    const o = route.outcome;
    if (!o || o.kind === "fallback") continue;
    if (o.kind === "abort") throw new TypeError("Failed to fetch");
    if (o.kind === "fulfill") {
      const answer = (await o.response
        .clone()
        .json()
        .catch(() => null)) as { ok?: boolean } | null;
      if (o.response.ok && answer?.ok !== false) tell(url, req.method);
      return o.response;
    }
    break;
  }
  return realFetch(input, init);
};

// The app on one computer opens on its folders.
if (location.pathname === "/") history.replaceState(null, "", "/backups");
