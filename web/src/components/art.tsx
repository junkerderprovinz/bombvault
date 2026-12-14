// The layers of a picture, as GlimStone's motion engine reads them: the svg
// carries ART, and each Part comes in from its own depth, the higher its layer
// the nearer it stands. A part's payoff (glim-art-pop, -turn, -draw, -burst)
// sits on a group inside it, so the depth and the payoff never replace each
// other. At rest, and wherever motion is off, the picture is simply whole.
//
// The things a picture shows are drawn once, in kit/, as GlimStone's own
// pictures are: from the front, in flat fills of its picture palette, each body
// split on its diagonal into a lit and a shaded half, the vault and the
// server on their feet. Shapes drawn here in code take the same split through
// Lit.
import { useId, type CSSProperties, type ReactNode } from "react";

export const ART = "glim-art glim-art-scene";

/** The deepest layer the engine knows. */
export const TOP_LAYER = 7;

export function Part({ name, layer = 0, children }: { name: string; layer?: number; children: ReactNode }) {
  return (
    <g data-part={name} className={layer ? `glim-art-l${layer}` : undefined}>
      {children}
    </g>
  );
}

const SOURCES = import.meta.glob<string>("./kit/*.svg", { query: "?raw", import: "default", eager: true });

export type KitName =
  | "bin"
  | "box"
  | "cloud"
  | "computer"
  | "container"
  | "containerend"
  | "cylinder"
  | "eye"
  | "eyeoff"
  | "flash"
  | "folder"
  | "key"
  | "letter"
  | "padlock"
  | "phone"
  | "play"
  | "pointer"
  | "recovery"
  | "server"
  | "sheet"
  | "vault"
  | "vm"
  | "zfs"
  | "zip";

interface Piece {
  box: number[];
  inner: string;
}

const pieces = new Map<string, Piece>();

// A piece drawn whole, or only the named groups of it, such as a vault's door
// without its body. Defs stay, so the clips of what is left still hold.
function piece(name: KitName, only?: readonly string[]): Piece {
  const key = only ? `${name}:${only.join(",")}` : name;
  const known = pieces.get(key);
  if (known) return known;
  const doc = new DOMParser().parseFromString(SOURCES[`./kit/${name}.svg`]!, "image/svg+xml");
  const svg = doc.documentElement;
  if (only) {
    const wanted = (el: Element) => only.includes(el.getAttribute("data-kit") ?? "");
    for (const el of [...svg.querySelectorAll("[data-kit]")]) {
      let up: Element | null = el;
      while (up && !wanted(up)) up = up.parentElement?.closest("[data-kit]") ?? null;
      const holds = [...el.querySelectorAll("[data-kit]")].some(wanted);
      if (!up && !holds) el.remove();
    }
  }
  const made = {
    box: svg.getAttribute("viewBox")!.split(" ").map(Number),
    inner: [...svg.children].map((el) => new XMLSerializer().serializeToString(el).replace(/ xmlns="[^"]*"/g, "")).join(""),
  };
  pieces.set(key, made);
  return made;
}

/** Kit draws a piece of the kit centred on x, y and `width` wide. */
export function Kit({ name, x, y, width, only }: { name: KitName; x: number; y: number; width: number; only?: readonly string[] }) {
  const id = useId().replace(/[^\w-]/g, "");
  const { box, inner } = piece(name, only);
  const scale = width / box[2]!;
  const height = box[3]! * scale;
  // A group rather than a nested svg: Firefox misplaces the box of a nested
  // svg, and a pop or a turn around the piece would swing about that box.
  return (
    <g
      transform={`translate(${x - width / 2} ${y - height / 2}) scale(${scale}) translate(${-box[0]!} ${-box[1]!})`}
      dangerouslySetInnerHTML={{ __html: inner.replaceAll("__ID__", id) }}
    />
  );
}

type Tone = "accent" | "stone" | "ok";

// The lit half of a rounded rectangle: the part above its diagonal from the
// top right corner to the bottom left one, which crosses both corners' arcs.
function litHalf(x: number, y: number, w: number, h: number, rx: number): string {
  const r = Math.min(rx, w / 2, h / 2);
  if (r <= 0) return `M${x} ${y}H${x + w}L${x} ${y + h}Z`;
  const t = (r * (w + h - Math.sqrt(2 * w * h))) / (w * w + h * h);
  const n = (v: number) => +v.toFixed(2);
  return (
    `M${n(x + w - t * w)} ${n(y + t * h)}A${r} ${r} 0 0 0 ${n(x + w - r)} ${y}H${n(x + r)}A${r} ${r} 0 0 0 ${x} ${n(y + r)}` +
    `V${n(y + h - r)}A${r} ${r} 0 0 0 ${n(x + t * w)} ${n(y + h - t * h)}Z`
  );
}

/** Lit draws a rectangle or a circle in a colour of the picture palette as
 *  GlimStone's pictures draw a body: flat, its upper left half in the colour
 *  and the rest in the colour's shade. */
export function Lit({
  tone,
  shape,
}: {
  tone: Tone;
  shape: { x: number; y: number; width: number; height: number; rx?: number } | { cx: number; cy: number; r: number };
}) {
  let half: string;
  if ("r" in shape) {
    const k = shape.r / Math.SQRT2;
    half = `M${shape.cx - k} ${shape.cy + k}A${shape.r} ${shape.r} 0 0 1 ${shape.cx + k} ${shape.cy - k}Z`;
  } else {
    half = litHalf(shape.x, shape.y, shape.width, shape.height, shape.rx ?? 0);
  }
  const Shape = "r" in shape ? "circle" : "rect";
  return (
    <>
      <Shape {...shape} className={`glim-art-fill-${tone}-shade`} />
      <path d={half} className={`glim-art-fill-${tone}`} />
    </>
  );
}

/** Crate is a small pack seen from the front, centred on x, y: its body, the
 *  seam under its lid and a label. */
export function Crate({ tone, x, y, size }: { tone: Tone; x: number; y: number; size: number }) {
  const left = x - size / 2;
  const top = y - size / 2;
  return (
    <>
      <Lit tone={tone} shape={{ x: left, y: top, width: size, height: size, rx: size * 0.18 }} />
      <rect className={`glim-art-fill-${tone}-shade`} x={left} y={top + size * 0.3} width={size} height={size * 0.09} />
      <rect
        className={tone === "accent" ? "glim-art-fill-cut" : "glim-art-fill-detail"}
        x={left + size * 0.28}
        y={top + size * 0.56}
        width={size * 0.44}
        height={size * 0.12}
        rx={size * 0.06}
      />
    </>
  );
}

/** Panel is a place things sit in: a stone tray with a deep well inside it. */
export function Panel({ x, y, width, height }: { x: number; y: number; width: number; height: number }) {
  const edge = Math.min(width, height) * 0.07;
  return (
    <>
      <Lit tone="stone" shape={{ x, y, width, height, rx: edge * 2.2 }} />
      <rect className="glim-art-fill-deep" x={x + edge} y={y + edge} width={width - 2 * edge} height={height - 2 * edge} rx={edge * 1.4} />
    </>
  );
}

/** A small four-pointed sparkle, as GlimStone's pictures light their last
 *  beat with. Once it has popped it twinkles on, swelling and settling on a
 *  beat; a glint beside others takes its own beat, so they never twinkle in
 *  step. */
export function Glint({ x, y, size = 10, beat = 0 }: { x: number; y: number; size?: number; beat?: number }) {
  const s = size / 2;
  const q = s * 0.1;
  return (
    <g className="glim-art-pop glim-art-twinkle" style={beat ? ({ "--layer": TOP_LAYER + beat } as CSSProperties) : undefined}>
      <path
        className="glim-art-fill-accent"
        d={`M${x} ${y - s}Q${x + q} ${y - q} ${x + s} ${y}Q${x + q} ${y + q} ${x} ${y + s}Q${x - q} ${y + q} ${x - s} ${y}Q${x - q} ${y - q} ${x} ${y - s}Z`}
      />
    </g>
  );
}
