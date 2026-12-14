// The layers of a picture, as the motion engine reads them: the svg carries
// ART, and each Part comes in from its own depth, the higher its layer the
// nearer it stands. A part's payoff (glim-art-pop) sits on a group inside it,
// so the depth and the payoff never replace each other. At rest, and wherever
// motion is off, the picture is simply whole.
//
// The things a picture shows are drawn once, in kit/: from the front, in flat
// fills of the picture palette, each body split on its diagonal into a lit and
// a shaded half.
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

export type KitName = "computer" | "cylinder" | "drive" | "flash" | "folder" | "sheet";

interface Piece {
  box: number[];
  inner: string;
}

const pieces = new Map<string, Piece>();

function piece(name: KitName): Piece {
  const known = pieces.get(name);
  if (known) return known;
  const svg = new DOMParser().parseFromString(SOURCES[`./kit/${name}.svg`]!, "image/svg+xml").documentElement;
  const made = {
    box: svg.getAttribute("viewBox")!.split(" ").map(Number),
    inner: [...svg.children].map((el) => new XMLSerializer().serializeToString(el).replace(/ xmlns="[^"]*"/g, "")).join(""),
  };
  pieces.set(name, made);
  return made;
}

/** Kit draws a piece of the kit centred on x, y and `width` wide. */
export function Kit({ name, x, y, width }: { name: KitName; x: number; y: number; width: number }) {
  const id = useId().replace(/[^\w-]/g, "");
  const { box, inner } = piece(name);
  const scale = width / box[2]!;
  const height = box[3]! * scale;
  // A group rather than a nested svg: Firefox misplaces the box of a nested
  // svg, and a pop around the piece would swing about that box.
  return (
    <g
      transform={`translate(${x - width / 2} ${y - height / 2}) scale(${scale}) translate(${-box[0]!} ${-box[1]!})`}
      dangerouslySetInnerHTML={{ __html: inner.replaceAll("__ID__", id) }}
    />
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
