// The pictures that lead a window that asks: each shows what a yes sets off,
// with the backup in question as a crate in the accent. The markup is the last
// frame and the stylesheet sets it in motion.
import type { CSSProperties, ReactNode } from "react";
import { ART, Crate, Glint, Kit, Part } from "./art";
import { TargetScene } from "./restore/TargetScene";

/** A crate that rests at x, y and gets there from `from`, measured from its place. */
function Travelling({ x, y, size, from, at = 0.08 }: { x: number; y: number; size: number; from: [number, number]; at?: number }) {
  const way = { "--at": at, "--land": at + 0.22, "--from-x": `${from[0]}px`, "--from-y": `${from[1]}px` } as CSSProperties;
  return (
    <g transform={`translate(${x} ${y})`}>
      <g className="glim-clock-show" style={{ "--at": at } as CSSProperties}>
        <g className="glim-clock-fly" style={way}>
          <Crate tone="accent" x={0} y={0} size={size} />
        </g>
      </g>
    </g>
  );
}

/** A bin with its lid swung open, and what falls into it behind its front. */
function OpenBin({ x, y, width, layer, children }: { x: number; y: number; width: number; layer: number; children: ReactNode }) {
  const hinge = `${x + width * 0.48} ${y - width * 0.46}`;
  return (
    <>
      <Part name="lid" layer={layer}>
        <g className="glim-art-pop">
          <g transform={`rotate(62 ${hinge})`}>
            <Kit name="bin" x={x} y={y} width={width} only={["bin-lid"]} />
          </g>
        </g>
      </Part>
      <Part name="backup" layer={layer + 1}>
        {children}
      </Part>
      <Part name="bin" layer={layer + 2}>
        <Kit name="bin" x={x} y={y} width={width} only={["bin-body"]} />
      </Part>
    </>
  );
}

const PICTURES = {
  /** A backup falls into the bin. */
  delete: () => (
    <OpenBin x={64} y={62} width={50} layer={1}>
      <Travelling x={60} y={38} size={24} from={[0, -30]} />
    </OpenBin>
  ),
  /** The server and the cloud give up their backups at once. */
  everywhere: () => (
    <>
      <Part name="places" layer={1}>
        <Kit name="server" x={18} y={60} width={40} />
        <Kit name="cloud" x={116} y={68} width={54} />
      </Part>
      <OpenBin x={64} y={64} width={44} layer={2}>
        <Travelling x={56} y={43} size={17} from={[-36, 8]} />
        <Travelling x={73} y={41} size={17} from={[40, 14]} at={0.18} />
      </OpenBin>
    </>
  ),
  /** The copy in the cloud goes, whatever is kept at home. */
  offsite: () => (
    <>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={48} y={38} width={96} />
      </Part>
      <OpenBin x={106} y={66} width={42} layer={2}>
        <Travelling x={104} y={45} size={20} from={[-48, -12]} />
      </OpenBin>
    </>
  ),
  /** A backup goes from the server to another place. */
  move: () => (
    <>
      <Part name="from" layer={1}>
        <Kit name="server" x={22} y={50} width={44} />
      </Part>
      <Part name="way" layer={2}>
        <path className="glim-scene-flow" d="M52 48H76" />
        <g className="glim-art-pop">
          <path className="glim-scene-arrow" d="M71 42l7 6-7 6" />
        </g>
      </Part>
      <Part name="to" layer={3}>
        <Kit name="vault" x={108} y={48} width={56} />
      </Part>
      <Part name="backup" layer={4}>
        <Travelling x={124} y={76} size={24} from={[-96, 0]} />
      </Part>
    </>
  ),
  /** The history goes up to a place that is new to it. */
  upload: () => (
    <>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={68} y={32} width={96} only={["cloud-body"]} />
      </Part>
      <Part name="history" layer={2}>
        <Crate tone="stone" x={38} y={84} size={20} />
        <Crate tone="stone" x={98} y={84} size={20} />
        <path className="glim-scene-flow" d="M68 92V72" />
      </Part>
      <Part name="backup" layer={3}>
        <Travelling x={68} y={42} size={24} from={[0, 42]} />
      </Part>
      <Part name="new" layer={5}>
        <Glint x={122} y={12} size={16} />
      </Part>
    </>
  ),
} satisfies Record<string, () => ReactNode>;

export type AskName = keyof typeof PICTURES | "restore";

/** AskArt is the picture a question shows of what a yes does. */
export function AskArt({ name }: { name: AskName }) {
  if (name === "restore") {
    return (
      <span className="grid place-items-center">
        <TargetScene where="folder" playing />
      </span>
    );
  }
  const Picture = PICTURES[name];
  return (
    <span className="glim-pic glim-clock">
      <svg viewBox="0 0 136 96" className={ART} aria-hidden="true">
        <Picture />
      </svg>
    </span>
  );
}
