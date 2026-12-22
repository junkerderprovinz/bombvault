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
// Deps (global): playwright-core with its Chromium installed.
// Run: (cd android && ./gradlew :app:installDebug -PbombvaultTestCopy=true) && node android/store/render.mjs shoot && node android/store/render.mjs

import { execFileSync, execSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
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
.mark { transform: rotate(-10deg); opacity: .32;
  filter: grayscale(1) brightness(.36) contrast(1.2) drop-shadow(-2px -2px 0 rgba(255,255,255,.16)) drop-shadow(12px 18px 26px rgba(0,0,0,.85)); }
.vignette { inset: 0; box-shadow: inset 0 0 200px rgba(0,0,0,.6); }
h1 { font-family: "Bree Serif", serif; font-weight: 400; color: #f4f4f4; text-wrap: balance; }
h1 em { font-style: normal; color: #FCC419; }
.copy { position: absolute; display: flex; flex-direction: column; }
.sub { color: #9d9481; line-height: 1.35; }
.stage { position: absolute; perspective: 2400px; }
.floor { position: absolute; left: 12%; right: 12%; bottom: -4%; height: 8%; border-radius: 50%; background: rgba(0,0,0,.8); filter: blur(30px); }
.phone { position: absolute; inset: 0; transform: rotateY(-7deg) rotateX(3deg);
  background: linear-gradient(135deg, #9a9a9a 0%, #4a4a4a 14%, #2c2c2c 45%, #3a3a3a 70%, #6e6e6e 100%);
  box-shadow: -1px 1px 0 #262626, -2px 2px 0 #222, -3px 3px 0 #1e1e1e, -4px 4px 0 #1a1a1a, -5px 5px 0 #161616,
    0 2px 4px rgba(0,0,0,.35), 0 18px 36px rgba(0,0,0,.45), 0 52px 100px rgba(0,0,0,.55); }
.glass { position: absolute; background: #050505; box-shadow: inset 0 0 0 1px rgba(255,255,255,.07); }
.screen { position: absolute; overflow: hidden; }
.screen > img { display: block; width: 100%; }
.glare { position: absolute; inset: 0;
  background: linear-gradient(118deg, rgba(255,255,255,.09) 0%, rgba(255,255,255,.03) 28%, rgba(255,255,255,0) 42%); }
`;
}

const backdrop = (w, left, top) =>
  `<div class="backdrop"><div class="wall"></div><img class="mark" src="${vault}" style="width:${w};left:${left};top:${top}"><div class="vignette"></div></div>`;

/** A drawn phone `h` tall whose top left corner is at (x, y). */
function phone(shot, { x, y, h }) {
  const edge = Math.round(h * 0.015);
  const rim = Math.max(2, Math.round(h * 0.004));
  const sh = h - 2 * edge;
  const sw = Math.round((sh * shot.w) / shot.h);
  const r = Math.round(sw * 0.1);
  return `<div class="stage" style="left:${x}px;top:${y}px;width:${sw + 2 * edge}px;height:${h}px">
  <div class="floor"></div>
  <div class="phone" style="border-radius:${r + edge}px">
    <div class="glass" style="inset:${rim}px;border-radius:${r + edge - rim}px">
      <div class="screen" style="inset:${edge - rim}px;border-radius:${r}px"><img src="${shot.src}"><div class="glare"></div></div>
    </div>
  </div>
</div>`;
}

const page = (css, body) => `<!doctype html><html><head><meta charset="utf-8"><style>${css}</style></head><body>${body}</body></html>`;

function storeShot(css, shot, caption, sub) {
  const h = 1240;
  const x = Math.round((1080 - (h * shot.w) / shot.h) / 2);
  return page(
    `${css} .copy { left: 88px; right: 88px; top: 96px; gap: 26px; } .copy img { width: 92px; } h1 { font-size: 78px; line-height: 1.12; } .sub { font-size: 34px; }`,
    `${backdrop("78%", "-16%", "-5%")}<div class="copy"><img src="${vault}"><h1>${caption}</h1><p class="sub">${sub}</p></div>${phone(shot, { x, y: 620, h })}`,
  );
}

function featureGraphic(css, back, front, tagline) {
  return page(
    `${css} .copy { left: 70px; top: 0; bottom: 0; width: 470px; justify-content: center; gap: 18px; } .copy img { width: 84px; }
h1 { font-size: 66px; line-height: 1; } .sub { font-size: 25px; }`,
    `${backdrop("46%", "-9%", "-4%")}<div class="copy"><img src="${vault}"><h1>BombVault</h1><p class="sub">${tagline}</p></div>
${phone(back, { x: 575, y: 76, h: 400 })}${phone(front, { x: 785, y: 36, h: 440 })}`,
  );
}

function readmeShot(css, [left, middle, right], text) {
  return page(
    `${css} .copy { left: 84px; top: 0; bottom: 0; width: 520px; justify-content: center; gap: 28px; } .copy img { width: 92px; }
h1 { font-size: 64px; line-height: 1.12; } .sub { font-size: 28px; }`,
    `${backdrop("50%", "-9%", "-6%")}<div class="copy"><img src="${vault}"><h1>${text.overview}</h1><p class="sub">${text.sub}</p></div>
${phone(left, { x: 660, y: 170, h: 720 })}${phone(right, { x: 1500, y: 170, h: 720 })}${phone(middle, { x: 1060, y: 90, h: 840 })}`,
  );
}

/** Play masks the icon itself, so the tile goes in square and without its rounded corners. */
function storeIcon() {
  const square = iconSvg.replace(/ rx="68" ry="68"/, "").replace(/(<path class="cls-2" d=")[^"]*"/, '$1M500,0H1000V1000H500Z"');
  return page("", `<img style="position:absolute;inset:0;width:512px;height:512px" src="${dataUrl(Buffer.from(square), "image/svg+xml")}">`);
}

/** Renders `html` at twice `width` x `height` and scales it down, which keeps text sharp through the phone's tilt. */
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
        await render(browser, storeShot(css, screen(locale, "dark", name), text[name], text.sub), 1080, 1920, `${images}/phoneScreenshots/${i + 1}.png`);
      }
      const [back, front] = [screen(locale, "dark", "server"), screen(locale, "dark", "overview")];
      await render(browser, featureGraphic(css, back, front, text.tagline), 1024, 500, `${images}/featureGraphic.png`);
      await render(browser, storeIcon(), 512, 512, `${images}/icon.png`);
    }
    const trio = ["backup", "overview", "server"].map((name) => screen("en-US", "dark", name));
    await render(browser, readmeShot(css, trio, CAPTIONS["en-US"]), 1920, 1000, ".github/assets/screenshots/android.png");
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
