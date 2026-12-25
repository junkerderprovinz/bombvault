// Builds the README screenshots in .github/assets/screenshots: each page of a
// running BombVault, set into a tilted browser window by frame_screenshots.py,
// once in a dark frame and once in a light one for GitHub's light page.
//
// Point it at a demo instance with invented data, never at a real server: the
// pictures show container names, sizes and addresses. The receiver shot needs
// a second instance in the same group with a received repository.
//
// The pages are taken at three times their size, which keeps the text sharp
// through the window's tilt.
//
// Deps: uv, and playwright-core installed globally with its Chromium.
// Run: node scripts/readme_screenshots.mjs <sender url> <receiver url>

import { execFileSync, execSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const { chromium } = require(`${execSync("npm root -g").toString().trim()}/playwright-core`);

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const out = join(root, ".github", "assets", "screenshots");
const [sender, receiver] = process.argv.slice(2);
if (!sender || !receiver) throw new Error("usage: node scripts/readme_screenshots.mjs <sender url> <receiver url>");

// Scrolls the card holding the located element, or the element itself
// outside a card, to the top of whatever scrolls around it, the page or an
// open window.
async function cardToTop(locator) {
  await locator
    .first()
    .evaluate((el) => {
      const card = el.closest(".glim-card") ?? el;
      card.style.scrollMarginTop = "20px";
      card.scrollIntoView();
    });
}

// Each shot wears another of the accent presets.
const SHOTS = [
  {
    file: "dashboard.png",
    base: sender,
    path: "/dashboard",
    accent: "#FCC419",
  },
  {
    file: "recovery.png",
    base: sender,
    path: "/restore",
    accent: "#1D99F3",
    // With the picker at the top, the chosen container's newest snapshot and
    // its Restore button fit above the emergency button.
    prepare: async (tab) => {
      await tab.getByText("immich", { exact: true }).first().click();
      await tab.getByText("Recommended", { exact: true }).first().waitFor();
      // The cards above the picker still change their height after the choice.
      await tab.waitForTimeout(1500);
      await cardToTop(tab.getByPlaceholder("What do you want to bring back?"));
    },
  },
  {
    file: "containers.png",
    base: sender,
    path: "/backups?kind=container",
    accent: "#6FDC8C",
    // The one-time tip about database dumps would push the list down. Scrolled
    // past the kind tiles, every container fits above the floating buttons.
    prepare: async (tab) => {
      const tip = tab.getByRole("button", { name: "Got it" });
      if (await tip.count()) await tip.first().click();
      await cardToTop(tab.getByRole("button", { name: "Filters" }));
    },
  },
  {
    file: "settings.png",
    base: sender,
    path: "/settings/look",
    accent: "#BE95FF",
  },
  {
    file: "receiver.png",
    base: receiver,
    path: "/instances",
    accent: "#FF832B",
    // The sender's card opens its window, and the received repository in it
    // opens its inventory.
    prepare: async (tab) => {
      await tab.getByRole("button", { name: "Details" }).first().click();
      await tab.getByRole("button", { name: "Details" }).nth(1).click();
      await tab.waitForFunction(() => !/Loading/.test(document.body.innerText), null, { timeout: 60000 });
      await cardToTop(tab.getByText("Deep check (read data)", { exact: true }));
    },
  },
];

const VIEW_W = 1080;
const VIEW_H = 720;

async function shoot(browser, { file, base, path, accent, prepare }, folder) {
  // A demo instance answers on its own self-signed certificate.
  const ctx = await browser.newContext({
    viewport: { width: VIEW_W, height: VIEW_H },
    deviceScaleFactor: 3,
    colorScheme: "dark",
    locale: "en-US",
    ignoreHTTPSErrors: true,
  });
  await ctx.addInitScript((hex) => localStorage.setItem("bv-accent", hex), accent);
  const tab = await ctx.newPage();
  await tab.goto(base + path);
  await tab.waitForSelector("main");
  await tab.evaluate(() => document.fonts.ready);
  // The cards fill in from their own requests after the first paint.
  await tab.waitForTimeout(2500);
  if (prepare) await prepare(tab);
  // The pointer of the last click would light up whatever row scrolled under it.
  await tab.mouse.move(0, VIEW_H - 1);
  await tab.waitForFunction(() => !/Loading/.test(document.body.innerText), null, { timeout: 60000 });
  if (prepare) await tab.waitForTimeout(800);
  const shot = join(folder, file);
  await tab.screenshot({ path: shot });
  await ctx.close();
  return shot;
}

const FRAME = [
  "run", "--no-project", "--python", "3.13", "--with", "bpy", "--with", "pillow",
  "--extra-index-url", "https://download.blender.org/pypi/",
  "python", join(root, "scripts", "frame_screenshots.py"),
];

const folder = mkdtempSync(join(tmpdir(), "bombvault-readme-"));
const browser = await chromium.launch();
try {
  for (const shot of SHOTS) {
    const page = await shoot(browser, shot, folder);
    execFileSync("uv", [...FRAME, "window", page, join(out, shot.file)]);
    execFileSync("uv", [...FRAME, "--light", "window", page, join(out, shot.file.replace(".png", "-light.png"))]);
    console.log(`wrote ${shot.file}`);
  }
} finally {
  await browser.close();
  rmSync(folder, { recursive: true });
}
