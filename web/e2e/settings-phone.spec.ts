// Settings at phone width, with a filled instance staged at the route layer: a
// fresh harness database has every domain off and nothing configured, which
// hides most of the page. On the phones, per page: the 24px card rhythm, the
// page on its own with a link back to the list of pages, nothing panning or
// reaching past the viewport or its card, no stray backtick, and every control
// big enough to hit. The list itself: a tile per page across the width, each
// leading to its page, and the last one clear of the bottom bar. Then the
// arrangements that change on a phone: off-site copy, target and sign-in rows
// put their actions under the name, repository and passkey rows wrap instead
// of cutting, the every-N-days field keeps three digits clear of its steppers,
// and the MCP card's confirmations come up as a sheet. On the desktop: the
// 40px rhythm and the tiles with their names. German, because its labels run
// longest.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { PLACEMENT } from "./placement";
import { blockServerLook } from "./serverLook";

const MOBILE_PROJECTS = new Set(["mobile-iphone", "mobile-android"]);

// A test can end while a route handler still waits on the real server. Closing
// the context then disposes the response it is about to read, and Playwright
// fails a test that already passed, so what the handler throws is dropped.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

const NOW = Math.floor(Date.now() / 1000);

const SETTINGS = {
  containersEnabled: true,
  vmsEnabled: true,
  flashEnabled: true,
  configEnabled: true,
  filesEnabled: true,
  zfsEnabled: true,
  receiverEnabled: true,
  fleetEnabled: true,
  pullEnabled: true,
  dbDumpsEnabled: true,
  anomalyEnabled: true,
  anomalySensitivity: "strict",
  anomalyNotifyMin: "warning",
  anomalyRetentionHold: true,
  // Three digits in the every-N-days field, the most a phone has to fit.
  containersSchedule: "everyN 120 03:00",
  vmsSchedule: "weekly Sun 04:30",
  flashSchedule: "daily 02:15",
  configSchedule: "daily 02:30",
  filesSchedule: "15 5 */3 * *",
  zfsSchedule: "daily 01:45",
  everythingSchedule: "weekly Sat 23:00",
  everythingPreHookSet: true,
  everythingPostHookSet: true,
  containersOffsiteSchedule: "daily 06:00",
  vmsOffsiteSchedule: "weekly Sun 07:00",
  retentionKeepLast: 7,
  retentionKeepDaily: 14,
  retentionKeepWeekly: 8,
  retentionKeepMonthly: 12,
  offsiteLimitUpload: 20000,
  offsiteLimitDownload: 50000,
  backupCores: 4,
  backupMemoryMB: 0,
  flashZipExportEnabled: true,
  flashZipExportPath: "user/sicherungen/flash-export/unraid-usb-stick",
  flashZipExportKeep: 5,
  copiesOn: true,
  copiesEveryDays: 1,
  copiesAt: "03:00",
  copiesKeep: 7,
  copiesFolder: "",
  exportEncryptEnabled: true,
  exportAgeRecipients: "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p",
  metricsEnabled: true,
  metricsTokenSet: true,
  widgetTokenSet: true,
  instanceName: "Tower im Keller (Hauptserver)",
  drillsEnabled: true,
  drillsSchedule: "weekly Sun 05:00",
  drillsSubsetPct: 10,
  containersOffsiteImmutable: true,
  offsiteGrowthBudgetGB: 250,
  pruneImageAfterUpdate: true,
  digestEnabled: true,
  digestSchedule: "weekly Mon 08:00",
  registryAuths: [
    { host: "ghcr.io", username: "junkerderprovinz", token: "", tokenSet: true, kind: "ghcr" },
    { host: "registry.gitlab.example-company.internal:5050", username: "deploy-bot-readonly", token: "", tokenSet: true, kind: "gitlab" },
  ],
};

const repo = (id: string, name: string, url: string, extra: Record<string, unknown> = {}) => ({
  id,
  name,
  repo: url,
  credsRef: "",
  storageClass: "",
  limitUpload: 0,
  limitDownload: 0,
  immutable: false,
  enabled: true,
  inUse: 2,
  companionOf: "",
  companionLost: false,
  ...extra,
});

const REPOS = [
  repo("r1", "Wasabi Frankfurt (Langzeitarchiv)", "s3:https://s3.eu-central-1.wasabisys.com/bombvault-offsite-langzeitarchiv/container", {
    credsRef: "c1",
    immutable: true,
  }),
  repo("r2", "Hetzner Storage Box", "sftp:u123456@u123456.your-storagebox.de:/home/bombvault/vms"),
  repo("r3", "Zweitserver bei den Eltern", "rest:https://backup.eltern-zuhause.example.net:8000/bombvault/", {
    enabled: false,
    inUse: 0,
  }),
];

function targets(domain: string) {
  const target = (id: string, name: string, url: string, extra: Record<string, unknown>) => ({
    id: `${domain}-${id}`,
    domain,
    name,
    repo: url,
    credsRef: "",
    storageClass: "",
    immutable: false,
    schedule: "",
    retentionKeepLast: 3,
    retentionKeepDaily: 7,
    retentionKeepWeekly: 4,
    retentionKeepMonthly: 6,
    limitUpload: 0,
    limitDownload: 0,
    growthBudgetGb: 0,
    enabled: true,
    createdAt: NOW - 86400 * 30,
    ...extra,
  });
  return [
    target("t1", "Wasabi Frankfurt (Langzeitarchiv)", `s3:https://s3.eu-central-1.wasabisys.com/bombvault-offsite-langzeitarchiv/${domain}`, {
      credsRef: "c1",
      immutable: true,
      sortOrder: 1,
    }),
    target("t2", "Hetzner Storage Box", `sftp:u123456@u123456.your-storagebox.de:/home/bombvault/${domain}`, { sortOrder: 2 }),
  ];
}

const CRED_SETS = [
  {
    id: "c1",
    name: "Wasabi Schlüssel (nur Schreiben)",
    s3KeyId: "BEISPIEL-SCHLUESSEL-ID",
    s3Region: "eu-central-1",
    restUser: "",
    s3StorageClass: "STANDARD_IA",
    s3SecretSet: true,
    restPasswordSet: false,
  },
  {
    id: "c2",
    name: "rest-server Eltern",
    s3KeyId: "",
    s3Region: "",
    restUser: "bombvault-tower",
    s3StorageClass: "",
    s3SecretSet: false,
    restPasswordSet: true,
  },
];

const NOTIFY = {
  channels: [
    {
      id: "webhook",
      kind: "discord",
      enabled: true,
      on: "failure",
      discord: { url: "https://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz" },
    },
    {
      id: "matrix",
      kind: "matrix",
      enabled: true,
      on: "failure",
      matrix: { homeserver: "https://matrix.example-homeserver.org", room: "!aBcDeFgHiJkLmNoP:example-homeserver.org", token: "********" },
    },
    {
      id: "healthchecks",
      kind: "healthchecks",
      enabled: true,
      on: "always",
      healthchecks: {
        url: "https://hc-ping.com/5f1c3d2e-8a7b-4c6d-9e0f-1a2b3c4d5e6f",
        byKey: { container: "https://hc-ping.com/aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" },
      },
    },
    { id: "unraid", kind: "unraid", enabled: true, on: "failure" },
    {
      id: "smtp",
      kind: "smtp",
      enabled: true,
      on: "failure",
      smtp: {
        host: "smtp.mailbox-provider.example.com",
        port: 587,
        username: "bombvault@example.com",
        password: "********",
        from: "BombVault <bombvault@example.com>",
        to: "admin@example.com, zweitadmin@example.com",
        tls: "starttls",
      },
    },
    {
      id: "apprise",
      kind: "apprise",
      enabled: true,
      on: "failure",
      apprise: { url: "http://apprise.lan:8000/notify/bombvault", tags: "backup,unraid" },
    },
  ],
  scheduledSummary: true,
  notifyOnUpdate: true,
};

const mcpKey = (id: string, label: string, extra: Record<string, unknown> = {}) => ({
  id,
  viaOAuth: false,
  label,
  hint: "f3a9",
  client: "",
  canStartBackups: true,
  createdAt: NOW - 86400 * 20,
  rotatedAt: 0,
  lastUsedAt: NOW - 3600,
  lastUsedFrom: "192.168.178.24",
  revokedAt: 0,
  revokedReason: "",
  inUse: true,
  unusable: "",
  callsToday: 17,
  ...extra,
});

const MCP = {
  ok: true,
  endpointPath: "/mcp",
  limit: 10,
  authEnabled: true,
  startsPerHour: 12,
  cooldownMinutes: 15,
  itemStartsPerDay: 4,
  certificate: null,
  keys: [
    mcpKey("k1", "Claude Code auf der Workstation im Arbeitszimmer", { client: "claude-code" }),
    mcpKey("k2", "Laptop", { canStartBackups: false, client: "cursor", callsToday: 0 }),
    mcpKey("k3", "claude.ai Konnektor", {
      viaOAuth: true,
      hint: "",
      client: "claudeai",
      lastUsedFrom: "2a02:8108:1234:5678:9abc:def0:1234:5678",
    }),
  ],
  revoked: [mcpKey("k4", "Alter Tablet-Schlüssel", { revokedAt: NOW - 86400 * 3, revokedReason: "user", inUse: false })],
  oauth: { enabled: true, issuer: "https://bombvault.meine-domain.example.org", active: true, grantLimit: 10, connectorPath: "/mcp" },
};

const MCP_ACTIVITY = {
  ok: true,
  events: [
    { at: NOW - 60, tool: "get_backup_status_for_every_domain_and_repository", outcome: "ok", runId: "" },
    { at: NOW - 120, tool: "start_backup", outcome: "ok", runId: "run-1" },
    { at: NOW - 300, tool: "", outcome: "rate_limited", runId: "" },
  ],
  runs: [],
};

// A passkey of PASSKEYS as the kit lists it.
function kitPasskey(p: (typeof PASSKEYS.passkeys)[number]) {
  const at = (sec: number) => (sec ? new Date(sec * 1000).toISOString() : undefined);
  return { id: p.id, name: p.name, created: at(p.createdAt), used: at(p.lastUsedAt), rpID: p.rpId, synced: p.backedUp, here: p.usableHere };
}

const PASSKEYS = {
  ok: true,
  supported: true,
  rpId: "bombvault.meine-domain.example.org",
  total: 2,
  here: 1,
  passkeys: [
    {
      id: "p1",
      name: "iPhone von Johannes (iCloud-Schlüsselbund)",
      rpId: "bombvault.meine-domain.example.org",
      usableHere: true,
      backedUp: true,
      createdAt: NOW - 86400 * 40,
      lastUsedAt: NOW - 7200,
      transports: "internal,hybrid",
    },
    {
      id: "p2",
      name: "YubiKey 5C NFC",
      rpId: "tower.local",
      usableHere: false,
      backedUp: false,
      createdAt: NOW - 86400 * 90,
      lastUsedAt: 0,
      transports: "usb,nfc",
    },
  ],
};

const container = (name: string, scheduleCadence = "") => ({
  name,
  image: `lscr.io/linuxserver/${name}:latest`,
  state: "running",
  status: "Up 2 hours",
  ip: "172.18.0.5",
  installed: true,
  includeInSchedule: true,
  lastBackup: null,
  lastBackupStarted: null,
  preHook: "",
  postHook: "",
  stopContainers: [],
  excludes: [],
  lastUpdateCheck: 0,
  lastUpdateResult: "",
  stack: "",
  scheduleCadence,
  placement: PLACEMENT,
});

const vm = (name: string, libvirtName: string, scheduleCadence = "") => ({
  name,
  libvirtName,
  state: "running",
  method: "graceful",
  includeInSchedule: true,
  lastBackup: null,
  lastBackupStarted: null,
  scheduleCadence,
  placement: PLACEMENT,
});

const PAGES = [
  ["general", "Allgemein"],
  ["look", "Aussehen"],
  ["schedules", "Zeitplan"],
  ["storage", "Speicherorte"],
  ["restore", "Wiederherstellung"],
  ["notifications", "Benachrichtigungen"],
  ["integrity", "Prüfung"],
  ["security", "Sicherheit"],
  ["instances", "Instanzen"],
  ["snapshots", "Snapshots"],
  ["pairing", "Kopplung"],
  ["integrations", "Anbindungen"],
  ["apps", "Apps"],
  ["system", "System"],
  ["info", "Info"],
] as const;

async function stage(page: Page): Promise<void> {
  const json = (body: unknown) => (route: import("@playwright/test").Route) => route.fulfill({ json: body });
  // Same seeding as narrow-viewport.spec.ts: the stored look is the look, and
  // the server's display prefs must not overwrite it mid-boot.
  await blockServerLook(page);
  await page.addInitScript(() => {
    window.localStorage.setItem("bv-lang", "de");
  });
  // The real answer with the staged fields laid over it, so every field the
  // page reads exists. Writes still go through, and nothing here makes one.
  await page.route("**/api/settings", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    const response = await route.fetch();
    const body = await response.json();
    await route.fulfill({ response, json: { ...body, platform: "unraid", settings: { ...body.settings, ...SETTINGS } } });
  });
  // A release, so the Apps page's phone card shows the number in its corner.
  await page.route("**/api/health", json({ ok: true, version: "v9.8.0" }));
  await page.route("**/api/auth", json({ ok: true, enabled: true, authed: true }));
  // The kit's sign-in answers as for an owner signed in with the password, two passkeys among their ways in.
  await page.route("**/api/signin/v1/me", json({ role: "admin", via: "password", owner: true, password: true, twoFactor: true, recoveryLeft: 7, fresh: true, askPassword: true }));
  await page.route("**/api/signin/v1/me/passkeys", json({ passkeys: PASSKEYS.passkeys.map(kitPasskey) }));
  await page.route("**/api/signin/v1/me/sessions", json({ sessions: [] }));
  await page.route("**/api/signin/v1/settings", json({ askPassword: true }));
  await page.route("**/api/signin/v1/methods/oidc", json({ services: [] }));
  await page.route("**/api/signin/v1/accounts", json({ accounts: [] }));
  await page.route("**/api/repos", json({ ok: true, repos: REPOS }));
  await page.route("**/api/offsite/targets*", (route) => {
    const domain = new URL(route.request().url()).searchParams.get("domain") ?? "containers";
    return route.fulfill({ json: { ok: true, targets: targets(domain) } });
  });
  await page.route(
    "**/api/cloud",
    json({
      ok: true,
      s3KeyId: "BEISPIEL-SCHLUESSEL-ID",
      s3Region: "eu-central-1",
      restUser: "bombvault",
      s3SecretSet: true,
      restPasswordSet: true,
      s3StorageClass: "STANDARD_IA",
    }),
  );
  await page.route("**/api/cloud/creds-sets", json({ ok: true, sets: CRED_SETS }));
  await page.route("**/api/rclone", json({ ok: true, remotes: ["gdrive-familienarchiv", "onedrive-business-backup"] }));
  await page.route("**/api/notify", json({ ok: true, notify: NOTIFY }));
  await page.route("**/api/mcp/keys?*", json(MCP));
  await page.route("**/api/mcp/keys/*/activity", json(MCP_ACTIVITY));
  await page.route("**/api/dashboard-plugin", json({ ok: true, sshConfigured: true, installed: true, version: "2026.09.20" }));
  await page.route(
    "**/api/containers",
    json({ ok: true, containers: [container("nextcloud-aio-mastercontainer", "daily 01:00"), container("paperless-ngx"), container("vaultwarden")] }),
  );
  await page.route("**/api/vms", json({ ok: true, vms: [vm("Windows 11 Arbeitsplatz", "win11", "weekly Sat 02:00"), vm("Home Assistant OS", "haos")] }));
}

async function settle(page: Page): Promise<void> {
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getTiming().iterations !== Infinity)
        .map((a) => a.finished.catch(() => {})),
    ),
  );
}

// The search bar comes and goes with the scroll direction a frame after the
// scroll and moves scrollTop as it does, so a click waits for the page to rest.
async function scrollRest(page: Page): Promise<void> {
  await page.evaluate(
    () =>
      new Promise<void>((done) => {
        const main = document.getElementById("bv-main")!;
        let last = -1;
        let still = 0;
        const tick = () => {
          still = main.scrollTop === last ? still + 1 : 0;
          last = main.scrollTop;
          if (still >= 5) done();
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
  );
}

// A sheet's slide can start a frame after it is visible, which settle does not
// catch, so this waits until neither its place nor its content moves.
async function standStill(sheet: Locator): Promise<void> {
  await sheet.evaluate(
    (el) =>
      new Promise<void>((done) => {
        let last = "";
        let still = 0;
        const tick = () => {
          const now = `${el.getBoundingClientRect().top}:${el.scrollHeight}`;
          still = now === last ? still + 1 : 0;
          last = now;
          if (still >= 5) done();
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
  );
}

// The tiles stay in the page while a phone shows a page alone, so this finds
// them hidden too.
function tiles(page: Page) {
  return page.locator('[data-glim="SettingsNav"] > nav');
}

async function openPage(page: Page, width: number, id: string, name: string): Promise<void> {
  await stage(page);
  await page.setViewportSize({ width, height: 800 });
  await page.goto(`/settings/${id}`);
  const current = tiles(page).locator('a[aria-current="page"]');
  await expect(current).toHaveAttribute("href", `/settings/${id}`);
  await expect(current).toContainText(name);
  // Each page loads its cards' data on mount; the last staged answer to land
  // differs per page, so the page is given its requests and its animations.
  await page.waitForLoadState("networkidle");
  await settle(page);
}

// The content column holds the search and the page panel, which holds the
// cards. Column and panel both carry the rhythm.
async function gaps(page: Page): Promise<string[]> {
  return page.locator("[data-settings-content]").evaluate((root) => [
    getComputedStyle(root).rowGap,
    getComputedStyle(root.querySelector(":scope > [data-settings-page]")!).rowGap,
  ]);
}

/** The tiles: how many, and how many end below the window. */
async function tileBoxes(page: Page): Promise<{ tiles: number; belowWindow: number }> {
  return tiles(page).evaluate((nav) => {
    const boxes = [...nav.querySelectorAll("a")].map((a) => a.getBoundingClientRect());
    return {
      tiles: boxes.length,
      belowWindow: boxes.filter((b) => b.bottom > window.innerHeight + 1).length,
    };
  });
}

/** How many tiles show their name, and which shown names do not fit. */
/** The arrow in the head of an open page. */
const backToList = (page: Page) => page.locator(".glim-page-head a[href$='/settings']").filter({ visible: true });

async function tileNames(page: Page): Promise<{ shown: number; cut: string[] }> {
  return tiles(page).evaluate((nav) => {
    const labels = [...nav.querySelectorAll("a :is(.glim-sel-tile-label, .glim-nav-label)")] as HTMLElement[];
    const shown = labels.filter((l) => l.getBoundingClientRect().width > 1);
    return {
      shown: shown.length,
      cut: shown
        .filter((l) => l.scrollHeight > l.clientHeight + 1 || l.scrollWidth > l.clientWidth + 1)
        .map((l) => l.textContent ?? ""),
    };
  });
}

for (const width of [320, 360]) {
  for (const [id, name] of PAGES) {
    test(`settings ${id} @ ${width}px: nothing pans, clips or is too small to tap`, async ({ page }, testInfo) => {
      test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the phone rhythm lives below 48rem");
      await openPage(page, width, id, name);

      // Soft, so one run reports every check a page fails rather than the first.
      expect.soft(await gaps(page), "the search and card gaps").toEqual(["24px", "24px"]);
      await expect.soft(tiles(page), "the tiles beside an open page").toBeHidden();
      await expect.soft(backToList(page), "the way back to the list").toBeVisible();

      const layout = await page.evaluate(() => {
        const main = document.querySelector("#bv-main");
        if (!main) return null;
        const vw = window.innerWidth;
        const describe = (el: Element) =>
          (el.getAttribute("aria-label") ?? el.textContent ?? el.tagName).trim().replace(/\s+/g, " ").slice(0, 40);
        const controls = [...main.querySelectorAll("button, a, input, select, textarea, [role='switch'], [role='tab']")].filter(
          (el) => {
            const box = el.getBoundingClientRect();
            return box.width > 1 && box.height > 1;
          },
        );
        const card = (el: Element) => el.parentElement?.closest(".rounded-card, .glim-card, .glim-tile") ?? null;
        return {
          docPan: document.documentElement.scrollWidth - vw,
          mainPan: main.scrollWidth - main.clientWidth,
          pastViewport: controls
            .filter((el) => {
              const box = el.getBoundingClientRect();
              return box.right > vw + 1 || box.left < -1;
            })
            .map(describe),
          // Text is counted too: a word or an address with no break
          // opportunity runs past its card while the document stays put.
          pastCard: [...main.querySelectorAll("*")]
            .filter((el) => {
              const box = el.getBoundingClientRect();
              const around = card(el);
              if (!around || box.width === 0 || el.children.length > 0) return false;
              for (let p = el.parentElement; p && p !== around; p = p.parentElement) {
                if (getComputedStyle(p).overflowX !== "visible") return false;
              }
              const edge = around.getBoundingClientRect();
              return box.right > edge.right + 1 || box.left < edge.left - 1;
            })
            .map(describe),
          // WCAG's 24px minimum, except for a link inside a run of text,
          // which the line height decides. A row's name whose ::after is
          // stretched over the row takes the tap on the whole row.
          tooSmall: controls
            .filter((el) => !(el.tagName === "A" && getComputedStyle(el).display === "inline"))
            .map((el) => {
              const after = getComputedStyle(el, "::after");
              const stretched =
                after.position === "absolute" &&
                [after.top, after.right, after.bottom, after.left].every((side) => side === "0px") &&
                el instanceof HTMLElement;
              const box = (stretched && el.offsetParent ? el.offsetParent : el).getBoundingClientRect();
              return { el, box };
            })
            .filter(({ box }) => box.width < 23.5 || box.height < 23.5)
            .map(({ el, box }) => `${describe(el)} ${Math.round(box.width)}x${Math.round(box.height)}`),
        };
      });
      expect(layout, "#bv-main is missing").not.toBeNull();
      expect.soft(layout!.docPan, "the document scrolls horizontally").toBeLessThanOrEqual(1);
      expect.soft(layout!.mainPan, "#bv-main scrolls horizontally").toBeLessThanOrEqual(1);
      expect.soft(layout!.pastViewport, "controls past the viewport edge").toEqual([]);
      expect.soft(layout!.pastCard, "content past its card's edge").toEqual([]);
      expect.soft(layout!.tooSmall, "controls under 24px").toEqual([]);
      // A backtick in JSX text compiles fine and renders on the page.
      await expect.soft(page.locator("#bv-main")).not.toContainText("`");
    });
  }
}

test("settings on a phone: the pages are a list of named tiles, each leading to its page and back", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only");
  await stage(page);
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/settings");
  await expect(tiles(page)).toBeVisible();
  await expect(page.locator("[data-settings-content]"), "a page beside the list").toBeHidden();
  const bar = page.getByTestId("bottom-nav");
  await expect(bar.locator("[aria-current]")).toHaveCount(0);

  const names = await tileNames(page);
  // Anomalies has no place in the bar, so the list holds it too.
  expect(names.shown).toBe(PAGES.length + 1);
  expect(names.cut, "names cut off").toEqual([]);
  const across = await tiles(page).evaluate((nav) => {
    const boxes = [...nav.querySelectorAll("a")].map((a) => a.getBoundingClientRect());
    const width = nav.getBoundingClientRect().width;
    return { columns: new Set(boxes.map((b) => Math.round(b.left))).size, narrowest: Math.min(...boxes.map((b) => b.width)) / width };
  });
  expect(across.columns, "columns of tiles").toBe(1);
  expect(across.narrowest, "the narrowest tile against the list").toBeGreaterThan(0.99);

  // Scrolled to its end, the last tile stands clear of the bottom bar.
  await page.locator("#bv-main").evaluate((main) => main.scrollTo({ top: main.scrollHeight }));
  await scrollRest(page);
  const last = (await tiles(page).locator("a").last().boundingBox())!;
  const barTop = (await bar.boundingBox())!.y;
  expect(last.y + last.height, "the last tile against the bottom bar").toBeLessThanOrEqual(barTop + 1);

  await tiles(page).getByRole("link", { name: "Speicherorte", exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/storage$/);
  await expect(tiles(page)).toBeHidden();
  await backToList(page).click();
  await expect(page).toHaveURL(/\/settings$/);
  await expect(tiles(page)).toBeVisible();
});

/** The innermost element inside `scope` that holds both the name and an Edit button. */
function rowOf(scope: Locator, name: string): Locator {
  return scope
    .locator("div, li")
    .filter({ has: scope.page().getByText(name, { exact: true }) })
    .filter({ has: scope.page().getByRole("button", { name: "Bearbeiten" }) })
    .last();
}

const OFFSITE_SECTIONS = ["Container", "VMs", "Flash", "Ordner", "ZFS", "Selbstsicherung"];

for (const [what, rows] of [
  [
    "off-site copies",
    async (page: Page) => ({
      scope: page.locator('[data-search-card="Off-site-Kopien"]'),
      names: OFFSITE_SECTIONS,
    }),
  ],
  [
    "off-site targets",
    async (page: Page) => {
      const copies = page.locator('[data-search-card="Off-site-Kopien"]');
      await rowOf(copies, "Container").getByRole("button", { name: "Bearbeiten" }).click();
      const window = page.getByRole("dialog", { name: "Off-site-Kopie Container" });
      await expect(window).toBeVisible();
      // The sheet slides up from the bottom, so it is measured once it stands.
      await settle(page);
      await standStill(window);
      return {
        scope: window,
        names: targets("containers").map((t) => t.name),
      };
    },
  ],
  [
    "credential sets",
    async (page: Page) => ({
      scope: page.locator('[data-search-card="Anmeldedaten"]'),
      names: CRED_SETS.map((c) => c.name),
    }),
  ],
] as const) {
  test(`settings storage on a phone: each row of the ${what} puts its actions under the name`, async ({ page }, testInfo) => {
    test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only");
    await openPage(page, 320, "storage", "Speicherorte");
    const { scope, names } = await rows(page);
    for (const rowName of names) {
      const row = rowOf(scope, rowName);
      const nameBox = (await row.getByText(rowName, { exact: true }).first().boundingBox())!;
      const actionBox = (await row.getByRole("button", { name: "Bearbeiten" }).first().boundingBox())!;
      expect(actionBox.y, `the actions of "${rowName}" share the name's row`).toBeGreaterThanOrEqual(nameBox.y + nameBox.height);
      expect(nameBox.width, `"${rowName}" is squeezed beside its actions`).toBeGreaterThan(100);
    }
  });
}

test("settings storage on a phone: a repository is one row that opens its own page", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only");
  const locations = REPOS.map((r) => ({
    id: `repo:${r.id}`,
    object: "repo",
    kind: "offsite",
    provider: "",
    backend: r.repo.slice(0, r.repo.indexOf(":")),
    name: r.name,
    where: r.repo,
    enabled: r.enabled,
    offPremises: false,
    sections: [],
    protection: { immutable: r.immutable, testable: false },
    capacity: {},
  }));
  await page.route("**/api/storage/locations", (route) => route.fulfill({ json: { ok: true, locations } }));
  await openPage(page, 320, "storage", "Speicherorte");

  const repos = page.locator('[data-glim-title="Repositories"]');
  for (const r of REPOS) {
    const link = repos.getByRole("link", { name: r.name, exact: true });
    await expect(link).toBeVisible();
    await expect(link).toHaveAttribute("href", `/storage/${encodeURIComponent(`repo:${r.id}`)}`);
  }
  await expect(repos.getByRole("switch")).toHaveCount(0);
  const box = await repos.boundingBox();
  const width = await page.evaluate(() => document.documentElement.clientWidth);
  expect(box && box.x + box.width, "the card runs past the screen").toBeLessThanOrEqual(width + 1);
});

test("settings storage: an off-site limit reads in KB/s or MB/s inside its field", async ({ page }, testInfo) => {
  await openPage(page, testInfo.project.use.viewport!.width, "storage", "Speicherorte");
  const card = page.locator('[data-search-card="Off-site-Bandbreite"]');
  const upload = card.getByRole("spinbutton", { name: "Upload-Limit" });
  await expect(upload).toHaveValue("19.53");
  await expect(upload).toHaveAccessibleDescription("MB/s");

  await upload.fill("0.5");
  await upload.blur();
  await expect(upload).toHaveValue("512");
  await expect(upload).toHaveAccessibleDescription("KB/s");
  await upload.fill("");
  await expect(upload).toHaveAttribute("placeholder", "Kein Limit");
});

test("settings schedules on a phone: the every-N-days field shows three digits beside its steppers", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only: the steppers sit side by side under a coarse pointer");
  await openPage(page, 320, "schedules", "Zeitplan");
  await page.getByRole("button", { name: /^Container: / }).click();

  const room = await page.getByRole("dialog", { name: "Container" }).locator("input.glim-num").evaluateAll((inputs) => {
    const input = inputs.find((el) => (el as HTMLInputElement).value === "120") as HTMLInputElement | undefined;
    if (!input) return null;
    const style = getComputedStyle(input);
    const ctx = document.createElement("canvas").getContext("2d")!;
    ctx.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    // From the border box: Chromium leaves an input's padding out of
    // clientWidth.
    const insets = ["borderLeftWidth", "paddingLeft", "paddingRight", "borderRightWidth"] as const;
    return {
      content: input.offsetWidth - insets.reduce((sum, side) => sum + parseFloat(style[side]), 0),
      digits: ctx.measureText("000").width,
    };
  });
  expect(room, "no every-N-days field holds 120").not.toBeNull();
  expect(room!.content, "the digits' room beside the steppers").toBeGreaterThanOrEqual(room!.digits);
});

test("settings security on a phone: passkeys wrap", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only");
  await openPage(page, 320, "security", "Sicherheit");

  for (const key of PASSKEYS.passkeys) {
    const name = page.getByText(key.name, { exact: true });
    const cut = await name.evaluate((node) => node.scrollWidth > node.clientWidth + 1);
    expect(cut, `"${key.name}" is cut off`).toBe(false);
  }
});

// A tap that starts just before the bar comes in has to end on the same
// control, so whatever the reader looks at keeps its place.
test("settings on a phone: the search coming in on a scroll up leaves the cards where they were", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only");
  await openPage(page, 360, "storage", "Speicherorte");
  await page.locator("#bv-main").evaluate((main) => main.scrollTo({ top: main.scrollHeight }));
  await scrollRest(page);
  await expect(page.locator("[data-settings-search]")).toHaveCount(0);

  const drift = await page.locator("#bv-main").evaluate(
    (main) =>
      new Promise<number>((done) => {
        const target = document.elementFromPoint(innerWidth / 2, innerHeight / 2)!;
        const top = () => target.getBoundingClientRect().top;
        const from = main.scrollTop;
        const before = top();
        main.scrollTop = from - 200;
        const expected = before + (from - main.scrollTop);
        let last = NaN;
        let still = 0;
        const tick = () => {
          const now = top();
          still = document.querySelector("[data-settings-search]") && now === last ? still + 1 : 0;
          last = now;
          if (still >= 5) done(now - expected);
          else requestAnimationFrame(tick);
        };
        requestAnimationFrame(tick);
      }),
  );
  expect(Math.abs(drift), "how far the cards moved when the search came in").toBeLessThanOrEqual(1);
});

test("settings integrations on a phone: the MCP confirmations fit the screen", async ({ page }, testInfo) => {
  test.skip(!MOBILE_PROJECTS.has(testInfo.project.name), "mobile-only");
  await openPage(page, 320, "integrations", "Anbindungen");

  // Replace sits in the key's window and asks on its own button, with what
  // stops working under it.
  await page.getByRole("button", { name: "Details" }).first().click();
  const details = page.getByRole("dialog");
  await expect(details).toBeVisible();
  await settle(page);
  await details.getByRole("button", { name: "Schlüssel ersetzen" }).click();
  const asking = details.getByRole("button", { name: "Schlüssel wirklich ersetzen?" });
  await expect(asking).toBeVisible();
  const warning = details.locator(".glim-confirm-warning");
  await expect(warning).toHaveText(/^Der alte Schlüssel von .+ gilt sofort nicht mehr\.$/);
  // The button falls back after a few seconds, too soon for settle, so its
  // box is read once it has stopped growing.
  for (const [name, part] of [["the question", asking], ["the warning", warning]] as const) {
    let box = (await part.boundingBox())!;
    for (let last = ""; JSON.stringify(box) !== last; ) {
      last = JSON.stringify(box);
      await page.waitForTimeout(100);
      box = (await part.boundingBox())!;
    }
    expect(box.x, `${name} starts past the left edge`).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width, `${name} ends past the right edge`).toBeLessThanOrEqual(320);
  }
  await details.getByRole("button", { name: "Fertig" }).click();
  await expect(details).toBeHidden();

  // A client's setup is a full sheet. It starts sliding up a few frames after
  // it mounts, too late for settle to wait on, so the check retries instead.
  const choose = page.getByRole("button", { name: "Client wählen" });
  await choose.scrollIntoViewIfNeeded();
  await scrollRest(page);
  await choose.click();
  await page.getByRole("dialog").getByRole("button", { name: /Claude Code/ }).click();
  await expect(page.getByRole("dialog")).toBeInViewport({ ratio: 1 });
});

/** Asks the card's last line of buttons to stand in the middle on a phone and in the lower corner elsewhere. */
async function expectWayOut(card: Locator, name: string, phone: boolean) {
  const off = await card.evaluate((el) => {
    const box = el.getBoundingClientRect();
    const buttons = [...el.querySelectorAll("button")].map((button) => button.getBoundingClientRect());
    const last = buttons[buttons.length - 1];
    const line = buttons.filter((button) => Math.abs(button.top - last.top) < 1);
    return {
      left: Math.min(...line.map((button) => button.left)) - box.left,
      right: box.right - Math.max(...line.map((button) => button.right)),
      bottom: box.bottom - last.bottom,
    };
  });
  if (phone) {
    expect(Math.abs(off.left - off.right), `${name}: off the middle`).toBeLessThanOrEqual(1);
  } else {
    expect(off.right, `${name}: from the card's end`).toBeLessThanOrEqual(21);
  }
  expect(off.bottom, `${name}: from the card's lower edge`).toBeLessThanOrEqual(21);
}

test("settings: the button of an empty list stands in the corner of its card, on a phone in the middle", async ({ page }, testInfo) => {
  await blockServerLook(page);
  await page.route("**/api/host-snapshots/plans", (route) => route.fulfill({ json: { ok: true, plans: [] } }));
  for (const id of ["notifications", "restore", "storage", "snapshots"]) {
    await page.goto(`/settings/${id}`);
    const empty = page.locator("[data-settings-content] .glim-notch-card:has(.glim-empty):has(button)");
    await expect(empty, `empty lists on ${id}`).toHaveCount(1);
    await expectWayOut(empty, id, MOBILE_PROJECTS.has(testInfo.project.name));
  }
});

test("settings: the buttons of the empty sign-in card stand in its corner under the address, on a phone in the middle", async ({ page }, testInfo) => {
  await blockServerLook(page);
  await page.goto("/settings/security");
  const card = page.locator('[data-signin-card="signIn"]');
  await expect(card.getByRole("button", { name: "Set a password" })).toBeVisible();
  // A browser takes no passkey for a bare IP address, which this server is under.
  await expect(card.getByRole("button", { name: "Add a passkey" })).toHaveCount(0);
  await expect(card.getByRole("textbox", { name: "Address of this instance" })).toBeVisible();
  await expectWayOut(card, "sign-in", MOBILE_PROJECTS.has(testInfo.project.name));
});

test("settings on the desktop keeps the 40px rhythm", async ({ page }, testInfo) => {
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "desktop-only");
  const width = testInfo.project.use.viewport!.width;
  await openPage(page, width, "general", "Allgemein");

  expect(await gaps(page)).toEqual(["40px", "40px"]);
});

test("settings on a wide screen shows every page's tile whole, with its name", async ({ page }, testInfo) => {
  test.skip(MOBILE_PROJECTS.has(testInfo.project.name), "desktop-only");
  await openPage(page, 1920, "general", "Allgemein");
  await page.setViewportSize({ width: 1920, height: 1080 });

  const boxes = await tileBoxes(page);
  expect(boxes.tiles).toBe(PAGES.length);
  expect(boxes.belowWindow, "tiles below the window").toBe(0);
  const names = await tileNames(page);
  expect(names.shown).toBe(PAGES.length);
  expect(names.cut, "names cut off").toEqual([]);
});
