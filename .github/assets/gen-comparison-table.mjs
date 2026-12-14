/**
 * Draws the README's comparison table as a light and a dark SVG and writes it
 * into README.md between <!-- comparison-table: ... --> and <!-- /comparison-table -->,
 * the picture first and the same table as markdown in a <details> below it.
 *
 * A wide markdown table scrolls sideways on GitHub and loses either the names
 * or the row labels, and GitHub keeps no header in view. The picture fits the
 * column, and the text version keeps the table searchable.
 *
 * Everything comes from .github/assets/comparison/comparison.json: the repo,
 * the accent of the app's column, the alt text, the legend, the note under the
 * picture, the programs in column order (the app itself with "self": true) and
 * the rows, each value one of yes, partly, no or unknown. The ink of each theme
 * is the band generator's, from .github/assets/section-headers.json.
 *
 * A README with a second table keeps it in comparison-<name>.json, drawn to
 * comparison-<name>.svg and comparison-<name>-dark.svg, between the markers
 * <!-- comparison-table <name>: ... --> and <!-- /comparison-table <name> -->.
 *
 * Deps (global): opentype.js. Run: node .github/assets/gen-comparison-table.mjs
 */
import { readFileSync, writeFileSync, existsSync, readdirSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { tmpdir } from "node:os";
import { createRequire } from "node:module";
import { execSync } from "node:child_process";

const require = createRequire(import.meta.url);
const opentype = require(`${execSync("npm root -g").toString().trim()}/opentype.js`);

const HERE = dirname(fileURLToPath(import.meta.url));
const README = join(HERE, "..", "..", "README.md");
const OUT = join(HERE, "comparison");
const config = JSON.parse(readFileSync(join(HERE, "section-headers.json"), "utf8"));

// GitHub's body text, so the table reads as part of the README. An <img> loads
// no web fonts, so the text is set in whichever of these the reader has.
const STACK = "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'Noto Sans', Helvetica, Arial, sans-serif";

// Noto Sans runs widest of the stack, so the layout measures with it and keeps
// a little room for Arial, which is wider on a few words.
const SLACK = 1.04;
const NOTO = "https://github.com/notofonts/notofonts.github.io/raw/main/fonts/NotoSans/hinted/ttf/NotoSans-";

async function loadFont(weight) {
  const path = join(tmpdir(), `comparison-table-NotoSans-${weight}.ttf`);
  if (!existsSync(path)) {
    const res = await fetch(`${NOTO}${weight}.ttf`);
    if (!res.ok) throw new Error(`font fetch ${res.status}`);
    writeFileSync(path, Buffer.from(await res.arrayBuffer()));
  }
  const buf = readFileSync(path);
  return opentype.parse(buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.byteLength));
}
const fonts = { 400: await loadFont("Regular"), 600: await loadFont("SemiBold") };

// Glyph by glyph with the font's kerning, as the band generator does.
function width(s, size, weight = 400) {
  const font = fonts[weight];
  let x = 0, prev = null;
  for (const ch of s) {
    const g = font.charToGlyph(ch);
    if (prev) x += font.getKerningValue(prev, g);
    x += g.advanceWidth;
    prev = g;
  }
  return (x * size / font.unitsPerEm) * SLACK;
}

const r = (n) => +n.toFixed(2);
const escape = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
const text = (s, x, y, size, fill, { weight = 400, angle = 0 } = {}) =>
  `<text transform="translate(${r(x)} ${r(y)})${angle ? ` rotate(${angle})` : ""}" font-size="${size}"${weight === 400 ? "" : ` font-weight="${weight}"`} fill="${fill}">${escape(s)}</text>`;

function greedy(s, size, max) {
  const lines = [];
  let line = "";
  for (const word of s.split(" ")) {
    const next = line ? `${line} ${word}` : word;
    if (line && width(next, size) > max) {
      lines.push(line);
      line = word;
    } else line = next;
  }
  return [...lines, line];
}

// As narrow as the label goes without taking another line, so a wrapped label
// splits evenly instead of leaving one word on its own.
function wrap(s, size, max) {
  const count = greedy(s, size, max).length;
  let lo = 0, hi = max;
  while (hi - lo > 1) {
    const mid = (lo + hi) / 2;
    if (greedy(s, size, mid).length === count) hi = mid;
    else lo = mid;
  }
  return greedy(s, size, hi);
}

// One unit is one pixel when GitHub shows the picture at width="100%" in its
// 830px column, so the sizes below are what a reader sees on a desktop.
const W = 830, LABEL = 15, LEAD = 20, NAME = 14, LEGEND = 14;
const LABEL_W = 340, INSET = 10, ROW_PAD = 14, TILT = Math.PI / 4;

const THEMES = {
  "": {
    ink: config.light, ground: "#ffffff", zebra: "#f6f8fa", accentFill: 0.18, accentEdge: 0.9,
    yes: "#1a7f37", partly: "#bf8700", no: "#cf222e", unknown: "#59636e",
  },
  "-dark": {
    ink: config.dark, ground: "#0d1117", zebra: "#151b23", accentFill: 0.13, accentEdge: 0.7,
    yes: "#3fb950", partly: "#d29922", no: "#f85149", unknown: "#9198a1",
  },
};

// Each value has its own shape as well as its own colour, so the table still
// reads for anyone who cannot tell the colours apart.
const marks = (t) => ({
  yes: `<path d="M-6.5 0.5l4.2 4.2 8.8-9" fill="none" stroke="${t.yes}" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>`,
  partly: `<path d="M0-7.4L7.8 6.2H-7.8Z" fill="${t.partly}" stroke="${t.partly}" stroke-width="2.2" stroke-linejoin="round"/><rect x="-1.1" y="-3.2" width="2.2" height="5.2" rx="1.1" fill="${t.ground}"/><circle cy="4.1" r="1.25" fill="${t.ground}"/>`,
  no: `<path d="M-5.2-5.2L5.2 5.2M5.2-5.2L-5.2 5.2" stroke="${t.no}" stroke-width="2.6" stroke-linecap="round"/>`,
  unknown: `<circle r="7.6" fill="none" stroke="${t.unknown}" stroke-width="1.6"/><path d="M-2.5-2.2a2.6 2.6 0 1 1 3.6 2.4c-.8.35-1.1.85-1.1 1.6v.3" fill="none" stroke="${t.unknown}" stroke-width="1.7" stroke-linecap="round"/><circle cy="4" r="1.1" fill="${t.unknown}"/>`,
});
const VALUES = Object.keys(marks(THEMES[""]));

function mark(value, cx, cy, s = 1) {
  if (!VALUES.includes(value)) throw new Error(`unknown value ${value}`);
  return s === 1
    ? `<use href="#${value}" x="${r(cx)}" y="${r(cy)}"/>`
    : `<use href="#${value}" transform="translate(${r(cx)} ${r(cy)}) scale(${s})"/>`;
}

// "comparison.json" is the README's first table, "comparison-<name>.json" any
// further one.
const tables = readdirSync(OUT)
  .map((f) => f.match(/^comparison(-.+)?\.json$/))
  .filter(Boolean)
  .map((m) => m[1] ?? "")
  .sort();

function build(name) {
  const data = JSON.parse(readFileSync(join(OUT, `comparison${name}.json`), "utf8"));
  const self = data.programs.findIndex((p) => p.self);
  const names = data.programs.map((p) => p.title ?? p.name);
  const cols = names.length;
  const nameW = names.map((n, i) => width(n, NAME, i === self ? 600 : 400));

  // The names rise to the right at 45 degrees, so the last ones reach past
  // their column: the columns are as wide as the canvas lets the longest of
  // those still end inside it.
  const reach = (i) => nameW[i] * Math.cos(TILT) + NAME * 0.5;
  const colW = Math.min(
    (W - LABEL_W) / cols,
    ...names.map((_, i) => (W - 2 - LABEL_W - reach(i)) / (i + 0.5)),
  );
  const colX = (i) => LABEL_W + i * colW;
  const tableW = colX(cols);
  const headH = Math.ceil(Math.max(...nameW) * Math.sin(TILT) + 22);

  for (const row of data.rows) {
    if (row.values.length !== cols) throw new Error(`${row.label}: ${row.values.length} values for ${cols} programs`);
  }
  const rows = data.rows.map((row) => ({ ...row, lines: wrap(row.label, LABEL, LABEL_W - INSET * 2) }));
  let y = headH + 8;
  for (const row of rows) {
    row.y = y;
    row.h = row.lines.length * LEAD + ROW_PAD;
    y += row.h;
  }
  const bodyEnd = y;

  const legendItems = VALUES.map((v) => ({ v, label: data.legend[v] }));
  // The reader's font may run narrower than the one measured, which leaves a gap
  // after each item, so the longest goes last where its gap falls off the end.
  const longest = legendItems.reduce((a, b) => (width(b.label, LEGEND) > width(a.label, LEGEND) ? b : a));
  const legendOrder = [...legendItems.filter((i) => i !== longest), longest];

  function legend(t, top) {
    const out = [];
    let x = INSET, line = top;
    for (const { v, label } of legendOrder) {
      const w = 26 + width(label, LEGEND);
      if (x + w > W && x > INSET) {
        x = INSET;
        line += 26;
      }
      out.push(mark(v, x + 8, line - 5, 0.85), text(label, x + 22, line, LEGEND, t.ink));
      x += w + 20;
    }
    return { svg: out.join("\n  "), bottom: line };
  }

  function table(t) {
    const parts = [];
    rows.forEach((row, i) => {
      if (i % 2 === 0) parts.push(`<rect x="0" y="${r(row.y)}" width="${r(tableW)}" height="${r(row.h)}" rx="6" fill="${t.zebra}"/>`);
    });
    if (self >= 0) {
      parts.push(`<rect x="${r(colX(self) + 1.5)}" y="${headH - 4}" width="${r(colW - 3)}" height="${r(bodyEnd - headH + 10)}" rx="8" fill="${data.accent}" fill-opacity="${t.accentFill}" stroke="${data.accent}" stroke-opacity="${t.accentEdge}" stroke-width="1.5"/>`);
    }
    names.forEach((n, i) => {
      parts.push(text(n, colX(i) + colW / 2 + 2, headH - 12, NAME, t.ink, { weight: i === self ? 600 : 400, angle: -45 }));
    });
    parts.push(`<rect x="0" y="${headH + 2}" width="${r(tableW)}" height="2" rx="1" fill="${t.ink}"/>`);
    for (const row of rows) {
      const first = row.y + (row.h - row.lines.length * LEAD) / 2 + LEAD * 0.72;
      row.lines.forEach((l, k) => parts.push(text(l, INSET, first + k * LEAD, LABEL, t.ink)));
      row.values.forEach((v, i) => parts.push(mark(v, colX(i) + colW / 2, row.y + row.h / 2)));
    }
    const key = legend(t, bodyEnd + 34);
    const shapes = Object.entries(marks(t)).map(([v, d]) => `<g id="${v}">${d}</g>`).join("");
    const H = Math.ceil(key.bottom + 8);
    return `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" font-family="${STACK}">
  <defs>${shapes}</defs>
  ${parts.join("\n  ")}
  ${key.svg}
</svg>
`;
  }

  for (const [suffix, theme] of Object.entries(THEMES)) {
    writeFileSync(join(OUT, `comparison${name}${suffix}.svg`), table(theme));
    console.log(`comparison${name}${suffix}.svg`);
  }

  const tag = name && ` ${name.slice(1)}`;
  const EMOJI = { yes: "✅", partly: "⚠️", no: "❌", unknown: "❓" };
  const RAW = `https://raw.githubusercontent.com/${data.repo}/main/.github/assets/comparison`;
  const head = data.programs.map((p) => (p.self ? `**${p.name}**` : p.name));
  const block = [
    `<!-- comparison-table${tag}: written by .github/assets/gen-comparison-table.mjs -->`,
    `<p><picture><source media="(prefers-color-scheme: dark)" srcset="${RAW}/comparison${name}-dark.svg"><img src="${RAW}/comparison${name}.svg" alt="${data.alt}" width="100%"></picture></p>`,
    "",
    data.note,
    "",
    "<details>",
    "<summary>The table as text</summary>",
    "",
    `| | ${head.join(" | ")} |`,
    `|---|${":---:|".repeat(cols)}`,
    ...data.rows.map((row) => `| ${row.label} | ${row.values.map((v) => EMOJI[v]).join(" | ")} |`),
    "",
    legendItems.map(({ v, label }) => `${EMOJI[v]} ${label}`).join(" · ") + ".",
    "",
    "</details>",
    `<!-- /comparison-table${tag} -->`,
  ];

  const source = readFileSync(README, "utf8");
  const nl = source.includes("\r\n") ? "\r\n" : "\n";
  const markers = new RegExp(`<!-- comparison-table${tag}:[^>]*-->[\\s\\S]*?<!-- /comparison-table${tag} -->`);
  if (!markers.test(source)) throw new Error(`README.md has no <!-- comparison-table${tag} --> markers`);
  writeFileSync(README, source.replace(markers, () => block.join(nl)));
}

for (const name of tables) build(name);
