// The pictures on the action cards of BombVault Rescue: flat fills, each body
// split on its diagonal, the parts arriving from their own depth, then a small
// loop that shows what the task does.
import type { CSSProperties, ReactNode } from "react";
import { ART, Glint, Kit, Part } from "./art";
import "./art.css";

function Scene({ children, label }: { children: ReactNode; label: string }) {
  return (
    <span className="rescue-card-art" role="img" aria-label={label}>
      <svg viewBox="-12 -12 344 212" className={ART} aria-hidden="true">
        {children}
      </svg>
    </span>
  );
}

// A tick in the settled green, as a filled shape.
const TICK = "M-11 1L-5 -5L-2 -2L8 -11L14 -5L-2 10Z";

interface Flow {
  from: [number, number];
  to: [number, number];
  beat: number;
}

/** Packets leave one part and arrive at another, one after the other. */
function Flow({ from, to, beat, children }: Flow & { children: ReactNode }) {
  const style = { "--fx": `${to[0] - from[0]}px`, "--fy": `${to[1] - from[1]}px`, "--beat": beat } as CSSProperties;
  return (
    <g transform={`translate(${from[0]} ${from[1]})`}>
      <g className="rescue-flow" style={style}>
        {children}
      </g>
    </g>
  );
}

function Packet() {
  return <rect x={-7} y={-7} width={14} height={14} rx={4} className="glim-art-fill-accent" />;
}

/** The computer takes an image back: a disk stands beside it, packets run
 *  over to the screen and it answers with a tick. */
export function RestoreArt({ label }: { label: string }) {
  return (
    <Scene label={label}>
      <Part name="computer" layer={1}>
        <Kit name="computer" x={196} y={96} width={190} />
      </Part>
      <Part name="disk" layer={3}>
        <g className="glim-art-pop glim-art-idle">
          <Kit name="cylinder" x={72} y={132} width={92} />
        </g>
      </Part>
      <Part name="packets" layer={4}>
        {[0, 1, 2].map((i) => (
          <Flow key={i} from={[104, 112]} to={[170, 88]} beat={i}>
            <Packet />
          </Flow>
        ))}
      </Part>
      <Part name="tick" layer={5}>
        <g transform="translate(196 82)">
          <circle r={26} className="glim-art-fill-ok rescue-halo" />
          <g className="glim-art-pop rescue-beat">
            <circle r={24} className="glim-art-fill-ok-shade" />
            <path d="M-17 17A24 24 0 0 1 17 -17Z" className="glim-art-fill-ok" />
            <path d={TICK} className="glim-art-fill-deep" />
          </g>
        </g>
      </Part>
    </Scene>
  );
}

/** A folder gives up sheets, which fly over and land on a stick. */
export function FilesArt({ label }: { label: string }) {
  return (
    <Scene label={label}>
      <Part name="folder" layer={1}>
        <Kit name="folder" x={98} y={114} width={166} />
      </Part>
      <Part name="stick" layer={2}>
        <g className="rescue-receive">
          <Kit name="flash" x={250} y={146} width={116} />
        </g>
      </Part>
      <Part name="sheets" layer={4}>
        {[0, 1, 2].map((i) => (
          <Flow key={i} from={[110, 72]} to={[250, 116]} beat={i}>
            <Kit name="sheet" x={0} y={0} width={36} />
          </Flow>
        ))}
      </Part>
      <Part name="sheet" layer={5}>
        <g className="glim-art-pop glim-art-idle">
          <g transform="rotate(9 150 40)">
            <Kit name="sheet" x={150} y={40} width={50} />
          </g>
        </g>
      </Part>
      <Part name="glint" layer={6}>
        <Glint x={292} y={60} size={18} />
      </Part>
    </Scene>
  );
}

/** A disk is read whole onto the stick while nothing runs from it. */
export function BackupArt({ label }: { label: string }) {
  return (
    <Scene label={label}>
      <Part name="disk" layer={1}>
        <g className="glim-art-pop glim-art-idle">
          <Kit name="cylinder" x={88} y={104} width={116} />
        </g>
      </Part>
      <Part name="stick" layer={3}>
        <g className="rescue-receive">
          <Kit name="flash" x={236} y={120} width={140} />
        </g>
      </Part>
      <Part name="packets" layer={4}>
        {[0, 1, 2, 3].map((i) => (
          <Flow key={i} from={[134, 104]} to={[224, 114]} beat={i}>
            <Packet />
          </Flow>
        ))}
      </Part>
      <Part name="glints" layer={6}>
        <Glint x={276} y={50} size={18} />
        <Glint x={34} y={34} size={12} beat={1} />
      </Part>
    </Scene>
  );
}

/** One disk is copied onto a second one, packet by packet. */
export function CloneArt({ label }: { label: string }) {
  return (
    <Scene label={label}>
      <Part name="source" layer={1}>
        <g className="glim-art-pop glim-art-idle">
          <Kit name="cylinder" x={76} y={104} width={104} />
        </g>
      </Part>
      <Part name="target" layer={3}>
        <g className="rescue-receive">
          <Kit name="cylinder" x={248} y={104} width={104} />
        </g>
      </Part>
      <Part name="packets" layer={4}>
        {[0, 1, 2, 3].map((i) => (
          <Flow key={i} from={[120, 104]} to={[204, 104]} beat={i}>
            <Packet />
          </Flow>
        ))}
      </Part>
      <Part name="glints" layer={6}>
        <Glint x={290} y={46} size={16} />
      </Part>
    </Scene>
  );
}
