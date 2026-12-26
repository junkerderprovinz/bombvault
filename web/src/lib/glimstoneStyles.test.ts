import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

// The app keeps its own stylesheet instead of GlimStone's tokens.css, so a
// component taken from the package stands there bare until its rules come over.
const web = resolve(__dirname, "../..");
const dist = join(web, "node_modules/@glimstone/react/dist");

/** Parts the app never makes these components draw. */
const NOT_DRAWN: Record<string, string[]> = {
  Card: ["glim-panel-action"],
  ConfirmDialog: ["glim-modal-close", "glim-modal-extra"],
  IconButton: ["glim-icon-btn-gap"],
  Meter: ["glim-meter-row", "glim-meter-value", "glim-slosh-edge", "glim-slosh-pop-bar"],
  RateField: ["glim-rate--timetable", "glim-rate-timetable", "glim-rate-timetable-said"],
  Select: ["glim-select-group"],
  useTipBubble: ["glim-bubble-key"],
};
/** Folders are picked in the app's own FolderPicker. */
const NOT_OPENED = new Set(["FolderWindow"]);

function styled(css: string): Set<string> {
  return new Set([...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/\.(glim-[a-z0-9-]+)/g)].map((m) => m[1]));
}

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? sources(join(dir, e.name)) : /\.tsx?$/.test(e.name) && !e.name.includes(".test") ? [join(dir, e.name)] : [],
  );
}

function drawnComponents(): string[] {
  const seen = new Set<string>();
  const visit = (name: string) => {
    if (seen.has(name) || NOT_OPENED.has(name) || !existsSync(join(dist, `${name}.js`))) return;
    seen.add(name);
    for (const m of readFileSync(join(dist, `${name}.js`), "utf8").matchAll(/from "\.\/(\w+)\.js"/g)) visit(m[1]);
  };
  for (const file of sources(join(web, "src")))
    for (const m of readFileSync(file, "utf8").matchAll(/@glimstone\/react\/(\w+)/g)) visit(m[1]);
  return [...seen].sort();
}

describe("the styles of GlimStone's components", () => {
  const theirs = styled(readFileSync(join(web, "node_modules/@glimstone/core/tokens.css"), "utf8"));
  const ours = styled(readFileSync(join(web, "src/index.css"), "utf8"));

  it.each(drawnComponents())("%s has a rule in index.css for every class GlimStone styles", (name) => {
    const drawn = new Set(readFileSync(join(dist, `${name}.js`), "utf8").match(/glim-[a-z0-9]+(?:-{1,2}[a-z0-9]+)*/g));
    const bare = [...drawn].filter((c) => theirs.has(c) && !ours.has(c) && !NOT_DRAWN[name]?.includes(c));
    expect(bare).toEqual([]);
  });
});

describe("the sizes every app shares", () => {
  const theirs = readFileSync(join(web, "node_modules/@glimstone/core/tokens.css"), "utf8");
  const ours = readFileSync(join(web, "src/index.css"), "utf8");
  const value = (css: string, token: string) => css.match(new RegExp(`^\\s*${token}:\\s*([^;]+);`, "m"))?.[1];
  const shape = (css: string, name: string) =>
    css.match(new RegExp(`:root\\[data-shape="${name}"\\] \\{([^}]*)\\}`))?.[1] ?? "";

  it.each(["soft", "round", "square", "leaf"])("the corners of %s are GlimStone's", (name) => {
    for (const token of ["--radius-card", "--radius-control", "--radius-pill"]) {
      const wanted = value(shape(theirs, name), token);
      expect(wanted).toBeTruthy();
      expect(value(shape(ours, name), token)).toBe(wanted);
    }
  });

  it.each(["--nav-row-h", "--seg-pinned-h", "--btn-h", "--radius-nested"])("%s is GlimStone's", (token) => {
    expect(value(theirs, token)).toBeTruthy();
    expect(value(ours, token)).toBe(value(theirs, token));
  });
});
