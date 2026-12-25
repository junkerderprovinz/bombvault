// Builds the pictures of the Android app for the stores, the README and the
// docs from screenshots of the app itself.
//
// `shoot [serial]` opens the debug build's ExampleActivity on a phone or an
// emulator over adb and takes each page in both languages and themes. Its
// example backups show nobody's phone, and nothing has to be set up in it.
// Without `shoot` the pictures are built from the screenshots taken last.
//
// Everything lands in OUT (default <temp>/bombvault-pictures) under the paths
// the repository uses, so approved pictures can be copied over as they are.
//
// Captions are set in the house typeface, read as TTF from HOUSE_FONTS
// (default %LOCALAPPDATA%\halleluja-fonts).
//
// Deps: uv, and playwright-core installed globally with its Chromium.
// Run: (cd android && ./gradlew :app:installDebug -PbombvaultTestCopy=true) && node android/store/render.mjs shoot && node android/store/render.mjs

import { execFileSync, execSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const out = process.env.OUT ?? join(tmpdir(), "bombvault-pictures");
const raw = join(out, "raw");

const APP = "bombvault.halleluja.design.test";
const ACTIVITY = "bombvault.halleluja.design.ExampleActivity";

// The pages in the order of the store listing, by the name the app gives them.
const PAGES = { overview: "uebersicht", backup: "sichern", restore: "wiederherstellen", server: "server" };

const CAPTIONS = {
  "de-DE": {
    sub: "Sichert dein Handy und behält deine Server im Blick",
    tagline: "Dein Handy gesichert,<br>deine Server im Blick.",
    overview: "Ein Blick, und du weißt: <em>Alles ist gesichert</em>",
    backup: "Apps, Ordner und WLANs, <em>jede Nacht</em>",
    restore: "Alles zurückholen <em>oder nur eine App</em>",
    server: "Deine Server <em>in der Hosentasche</em>",
  },
  "en-US": {
    sub: "Backs up your phone and keeps an eye on your servers",
    tagline: "Your phone backed up,<br>your servers in view.",
    overview: "One look tells you <em>everything is backed up</em>",
    backup: "Apps, folders and Wi-Fi networks, <em>every night</em>",
    restore: "Bring back everything <em>or just one app</em>",
    server: "Your servers <em>in your pocket</em>",
  },
};

const rawShot = (locale, theme, page) => join(raw, `${locale}-${theme}-${page}.png`);

async function shoot(serial) {
  const adb = (...args) => execFileSync("adb", [...(serial ? ["-s", serial] : []), ...args], { maxBuffer: 64 * 1024 * 1024 });
  const shell = (line) => adb("shell", line);
  // On a phone in use, a screenshot could show whatever its owner has open.
  const requireAppInFront = () => {
    const front = String(shell("dumpsys activity activities")).match(/topResumedActivity=.*/)?.[0] ?? "";
    if (!front.includes(`${APP}/`)) throw new Error("another app is in front, no screenshot taken");
  };
  const demo = (command) => shell(`am broadcast -a com.android.systemui.demo -e command ${command}`);

  mkdirSync(raw, { recursive: true });
  shell("settings put global sysui_demo_allowed 1");
  demo("enter");
  demo("notifications -e visible false");
  demo("battery -e level 100 -e plugged false");
  demo("network -e wifi show -e level 4 -e mobile hide");
  // The overview would otherwise ask for this exemption.
  shell(`cmd deviceidle whitelist +${APP}`);
  try {
    for (const locale of Object.keys(CAPTIONS)) {
      shell(`cmd locale set-app-locales ${APP} --locales ${locale}`);
      for (const theme of ["dark", "light"]) {
        for (const [name, page] of Object.entries(PAGES)) {
          shell(`am start -S -W -n ${APP}/${ACTIVITY} -e page ${page} -e theme ${theme}`);
          await sleep(4000);
          requireAppInFront();
          const png = adb("exec-out", "screencap", "-p");
          requireAppInFront();
          writeFileSync(rawShot(locale, theme, name), png);
          console.log(`took ${locale} ${theme} ${name}`);
        }
      }
    }
  } finally {
    demo("exit");
    shell(`am force-stop ${APP}`);
  }
}

const dataUrl = (buf, type) => `data:${type};base64,${buf.toString("base64")}`;

/** A screenshot with the size of the screen it shows, read from its PNG header. */
function screen(locale, theme, page) {
  const png = readFileSync(rawShot(locale, theme, page));
  return { src: dataUrl(png, "image/png"), w: png.readUInt32BE(16), h: png.readUInt32BE(20) };
}

const iconSvg = readFileSync(join(here, "icon.svg"), "utf8");
// The vault alone, without its tile, for the caption and the relief.
const vault = dataUrl(Buffer.from(iconSvg.replace(/<g id="tile">[\s\S]*?<\/g>/, "")), "image/svg+xml");

function style() {
  // The house typeface is licensed, so it is never committed.
  const fonts = process.env.HOUSE_FONTS ?? join(process.env.LOCALAPPDATA ?? tmpdir(), "halleluja-fonts");
  const font = (file) => dataUrl(readFileSync(join(fonts, file)), "font/ttf");
  return `
@font-face { font-family: "Bree Serif"; src: url(${font("bree-serif-regular.ttf")}); font-weight: 400; }
@font-face { font-family: Bree; src: url(${font("bree-light.ttf")}); font-weight: 300; }
* { box-sizing: border-box; margin: 0; }
html, body { height: 100%; }
body { position: relative; overflow: hidden; font: 300 16px Bree, sans-serif; background: #0c0c0b; }
.backdrop, .backdrop * { position: absolute; }
.backdrop { inset: 0; overflow: hidden; }
.wall { inset: 0; background: radial-gradient(55% 60% at 62% 35%, #26231d, #0f0e0c 72%); }
.mark { transform: rotate(-10deg); opacity: .2;
  filter: grayscale(1) brightness(.36) contrast(1.2) drop-shadow(-2px -2px 0 rgba(255,255,255,.16)) drop-shadow(12px 18px 26px rgba(0,0,0,.85)); }
.vignette { inset: 0; box-shadow: inset 0 0 200px rgba(0,0,0,.6); }
h1 { font-family: "Bree Serif", serif; font-weight: 400; color: #f4f4f4; text-wrap: balance; }
h1 em { font-style: normal; color: #FCC419; }
.copy { position: absolute; display: flex; flex-direction: column; }
.sub { color: #9d9481; line-height: 1.35; }
.phones { position: absolute; filter: drop-shadow(0 18px 30px rgba(0,0,0,.5)); }
`;
}

const backdrop = (w, left, top) =>
  `<div class="backdrop"><div class="wall"></div><img class="mark" src="${vault}" style="width:${w};left:${left};top:${top}"><div class="vignette"></div></div>`;

/** Runs scripts/frame_screenshots.py, which draws one to three phones beside each other. */
function framePhones(shots, file, ...options) {
  execFileSync("uv", [
    "run", "--no-project", "--python", "3.13", "--with", "bpy", "--with", "pillow",
    "--extra-index-url", "https://download.blender.org/pypi/",
    "python", join(here, "../../scripts/frame_screenshots.py"),
    ...options, "phones", ...shots, file,
  ]);
}

/** Phones showing `pages`, as an image `h` tall centred on `x`. */
function phones(locale, pages, { x, y, h }) {
  const folder = mkdtempSync(join(tmpdir(), "phones-"));
  try {
    const file = join(folder, "phones.png");
    framePhones(pages.map((name) => rawShot(locale, "dark", name)), file, "--width", "3360");
    return `<img class="phones" src="${dataUrl(readFileSync(file), "image/png")}" style="left:${x}px;top:${y}px;height:${h}px;transform:translateX(-50%)">`;
  } finally {
    rmSync(folder, { recursive: true });
  }
}

const page = (css, body) => `<!doctype html><html><head><meta charset="utf-8"><style>${css}</style></head><body>${body}</body></html>`;

function storeShot(css, phone, caption, sub) {
  return page(
    `${css} .copy { left: 88px; right: 88px; top: 84px; gap: 24px; } h1 { font-size: 78px; line-height: 1.12; } .sub { font-size: 34px; }`,
    `${backdrop("78%", "-16%", "-5%")}<div class="copy"><h1>${caption}</h1><p class="sub">${sub}</p></div>${phone}`,
  );
}

function featureGraphic(css, pair, tagline) {
  return page(
    `${css} .copy { left: 70px; top: 0; bottom: 0; width: 470px; justify-content: center; gap: 18px; } .copy img { width: 84px; }
h1 { font-size: 66px; line-height: 1; } .sub { font-size: 25px; }`,
    `${backdrop("46%", "-9%", "-4%")}<div class="copy"><img src="${vault}"><h1>BombVault</h1><p class="sub">${tagline}</p></div>${pair}`,
  );
}

/** The three phones of the README, in the frames its other screenshots have. */
function readmeShot() {
  const folder = join(out, ".github/assets/screenshots");
  mkdirSync(folder, { recursive: true });
  const shots = ["backup", "overview", "server"].map((name) => rawShot("en-US", "dark", name));
  framePhones(shots, join(folder, "android.png"));
  framePhones(shots, join(folder, "android-light.png"), "--light");
  console.log(`wrote ${folder}`);
}

/** Play masks the icon itself, so the tile goes in square and without its rounded corners. */
function storeIcon() {
  const square = iconSvg.replace(/ rx="68" ry="68"/, "").replace(/(<path class="cls-2" d=")[^"]*"/, '$1M500,0H1000V1000H500Z"');
  return page("", `<img style="position:absolute;inset:0;width:512px;height:512px" src="${dataUrl(Buffer.from(square), "image/svg+xml")}">`);
}

/** Renders `html` at twice `width` x `height` and scales it down, which keeps the captions sharp. */
async function render(browser, html, width, height, path) {
  const large = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 2 });
  await large.setContent(html);
  await large.evaluate(() => Promise.all([document.fonts.ready, ...[...document.images].map((img) => img.decode())]));
  const big = await large.screenshot();
  await large.close();

  const small = await browser.newPage({ viewport: { width, height } });
  await small.setContent(page("body { margin: 0 }", `<img src="${dataUrl(big, "image/png")}" style="display:block;width:${width}px;height:${height}px">`));
  await small.locator("img").evaluate((img) => img.decode());
  const file = join(out, path);
  mkdirSync(dirname(file), { recursive: true });
  await small.screenshot({ path: file });
  await small.close();
  console.log(`wrote ${file}`);
}

async function build() {
  const require = createRequire(import.meta.url);
  const { chromium } = require(`${execSync("npm root -g").toString().trim()}/playwright-core`);
  const css = style();
  const browser = await chromium.launch();
  try {
    for (const [locale, text] of Object.entries(CAPTIONS)) {
      const images = `fastlane/metadata/android/${locale}/images`;
      for (const [i, name] of Object.keys(PAGES).entries()) {
        await render(browser, storeShot(css, phones(locale, [name], { x: 540, y: 388, h: 1476 }), text[name], text.sub), 1080, 1920, `${images}/phoneScreenshots/${i + 1}.png`);
      }
      const pair = phones(locale, ["server", "overview"], { x: 780, y: 34, h: 432 });
      await render(browser, featureGraphic(css, pair, text.tagline), 1024, 500, `${images}/featureGraphic.png`);
      await render(browser, storeIcon(), 512, 512, `${images}/icon.png`);
    }
    readmeShot();
    for (const theme of ["dark", "light"]) {
      const shot = screen("en-US", theme, "overview");
      const height = Math.round((390 * shot.h) / shot.w);
      const plain = page("body { margin: 0 } img { display: block; width: 390px }", `<img src="${shot.src}">`);
      await render(browser, plain, 390, height, `docs/assets/screenshots/android/start-${theme}.png`);
    }
  } finally {
    await browser.close();
  }
}

await (process.argv[2] === "shoot" ? shoot(process.argv[3]) : build());
