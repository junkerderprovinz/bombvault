// The pictures of empty lists, in the slot GlimStone's EmptyState keeps for
// one (.glim-empty-art): each shows the place where something will be, with a
// faint flat shape for what is not there yet, drawn like GlimStone's own empty
// pictures but with more weight, since they stand on dark cards at 6rem.
import { useId, type CSSProperties, type ReactNode } from "react";
import { ART, Kit, Lit, Part } from "./art";

// At 6rem GlimStone's reach would move a bead less than half a pixel a frame.
// A bead circles a point below it, so none sits lower than the reach allows.
const REACH = { "--art-orbit-r": "18px" } as CSSProperties;

/** A small accent bead that pops in and keeps circling at an even speed,
 *  as GlimStone's round sparks do. */
function Mote({ name, x, y, r, layer }: { name: string; x: number; y: number; r: number; layer: number }) {
  return (
    <Part name={name} layer={layer}>
      <g className="glim-art-pop">
        <g className="glim-art-orbit" style={REACH}>
          <Lit tone="accent" shape={{ cx: x, cy: y, r }} />
        </g>
      </g>
    </Part>
  );
}

function Motes({ at }: { at: readonly [number, number, number][] }) {
  return (
    <>
      {at.map(([x, y, r], i) => (
        <Mote key={i} name={`mote-${i + 1}`} x={x} y={y} r={r} layer={4 + i * 2} />
      ))}
    </>
  );
}

/** The faint shape of a thing that is not there yet. */
function Ghost({ x, y, width, height, rx = 6 }: { x: number; y: number; width: number; height: number; rx?: number }) {
  return <rect className="glim-empty-ghost" x={x} y={y} width={width} height={height} rx={rx} />;
}

type Outline =
  | { x: number; y: number; width: number; height: number; rx: number }
  | { cx: number; cy: number; r: number }
  | { d: string; box: readonly [number, number, number, number] };

/** A body in the lighter stone, the accent or the green for a good state,
 *  with one shade band across its lower right corner, so it stands out on a
 *  dark card. */
function Body({ shape, tone = "stone" }: { shape: Outline; tone?: "stone" | "ok" | "accent" }) {
  const id = useId().replace(/[^\w-]/g, "");
  const [x, y, w, h] =
    "d" in shape ? shape.box : "r" in shape ? [shape.cx - shape.r, shape.cy - shape.r, 2 * shape.r, 2 * shape.r] : [shape.x, shape.y, shape.width, shape.height];
  const outline = "d" in shape ? <path d={shape.d} /> : "r" in shape ? <circle {...shape} /> : <rect {...shape} />;
  return (
    <>
      <defs>
        <clipPath id={id}>{outline}</clipPath>
      </defs>
      <g clipPath={`url(#${id})`}>
        <rect x={x} y={y} width={w} height={h} className={`glim-art-fill-${tone}`} />
        <path d={`M${x + w} ${y + h * 0.3}V${y + h}H${x + w * 0.3}Z`} className={`glim-art-fill-${tone}-shade`} />
      </g>
    </>
  );
}

/** The faint shape of a key, its bow on the left. */
function GhostKey() {
  return (
    <>
      <circle className="glim-empty-ghost" cx={62} cy={75} r={20} />
      <Ghost x={78} y={70} width={70} height={10} rx={5} />
      <Ghost x={138} y={74} width={10} height={20} rx={4} />
      <Ghost x={123} y={74} width={10} height={16} rx={4} />
    </>
  );
}

const PICTURES = {
  /** A calendar with not one day marked. */
  calendar: () => (
    <>
      <Part name="sheet" layer={1}>
        <Lit tone="accent" shape={{ x: 28, y: 20, width: 144, height: 36, rx: 14 }} />
        <Body shape={{ x: 28, y: 42, width: 144, height: 100, rx: 14 }} />
      </Part>
      <Part name="days" layer={2}>
        {[0, 1, 2].flatMap((row) =>
          [0, 1, 2, 3].map((col) => <rect key={`${row}${col}`} className="glim-art-fill-deep" x={44 + col * 30} y={58 + row * 26} width={22} height={16} rx={4} />),
        )}
        <rect className="glim-art-fill-stone-shade" x={60} y={8} width={13} height={28} rx={6.5} />
        <rect className="glim-art-fill-stone-shade" x={127} y={8} width={13} height={28} rx={6.5} />
      </Part>
      <Motes at={[[16, 64, 5], [186, 30, 6]]} />
    </>
  ),
  /** A shelf with room for a place to keep backups and nothing on it. */
  shelf: () => (
    <>
      <Part name="shelf" layer={1}>
        <Body shape={{ x: 30, y: 10, width: 140, height: 132, rx: 14 }} />
        <rect className="glim-art-fill-deep" x={42} y={22} width={116} height={52} rx={8} />
        <rect className="glim-art-fill-deep" x={42} y={84} width={116} height={46} rx={8} />
      </Part>
      <Part name="room" layer={3}>
        <Ghost x={74} y={30} width={52} height={36} />
      </Part>
      <Motes at={[[66, 104, 5], [138, 102, 6]]} />
    </>
  ),
  /** A container yard with its bays marked and none taken, and the arrows
   *  of an order that has nothing to sort. */
  yard: () => (
    <>
      <Part name="yard" layer={1}>
        <Body shape={{ x: 8, y: 102, width: 156, height: 42, rx: 12 }} />
        <rect className="glim-art-fill-deep" x={20} y={115} width={62} height={16} rx={5} />
        <rect className="glim-art-fill-deep" x={90} y={115} width={62} height={16} rx={5} />
      </Part>
      <Part name="bays" layer={2}>
        <Ghost x={18} y={58} width={66} height={36} rx={5} />
        <Ghost x={88} y={58} width={66} height={36} rx={5} />
        <Ghost x={53} y={12} width={66} height={36} rx={5} />
      </Part>
      <Part name="sort" layer={3}>
        <path className="glim-empty-sort" d="M176 52V100M164 64L176 50L188 64M164 88L176 102L188 88" />
      </Part>
      <Motes at={[[14, 30, 5], [146, 18, 6]]} />
    </>
  ),

  /** A screen with no virtual machine on it, and the arrows of an order that
   *  has nothing to sort. */
  screens: () => (
    <>
      <Part name="screen" layer={1}>
        <Kit name="vm" x={84} y={76} width={136} only={["vm-body"]} />
      </Part>
      <Part name="room" layer={2}>
        <Ghost x={42} y={46} width={84} height={56} />
      </Part>
      <Part name="sort" layer={3}>
        <path className="glim-empty-sort" d="M176 52V100M164 64L176 50L188 64M164 88L176 102L188 88" />
      </Part>
      <Motes at={[[10, 30, 5], [186, 104, 6]]} />
    </>
  ),

  /** A stopwatch that has not run yet. */
  runs: () => (
    <>
      <Part name="watch" layer={1}>
        <Body shape={{ x: 87, y: 6, width: 26, height: 20, rx: 6 }} />
        <Body shape={{ cx: 100, cy: 84, r: 60 }} />
        <circle className="glim-art-fill-deep" cx={100} cy={84} r={46} />
      </Part>
      <Part name="face" layer={2}>
        {[0, 90, 180, 270].map((turn) => (
          <rect key={turn} className="glim-art-fill-detail" x={96} y={42} width={8} height={14} rx={4} transform={`rotate(${turn} 100 84)`} />
        ))}
        <path className="glim-empty-hand" d="M100 84V54" />
        <circle className="glim-art-fill-accent" cx={100} cy={84} r={8} />
      </Part>
      <Motes at={[[26, 36, 5], [176, 104, 6]]} />
    </>
  ),
  /** A shield with its check: nothing is waiting. */
  clear: () => (
    <>
      <Part name="shield" layer={1}>
        <Body tone="ok" shape={{ box: [36, 8, 128, 136], d: "M100 8L164 28V80C164 114 136 134 100 144C64 134 36 114 36 80V28Z" }} />
      </Part>
      <Part name="check" layer={3}>
        <g className="glim-art-pop">
          <path className="glim-empty-check" d="M72 78L94 100L130 60" />
        </g>
      </Part>
      <Motes at={[[18, 54, 5], [184, 104, 6]]} />
    </>
  ),
  /** A list searched through without a hit. */
  search: () => (
    <>
      <Part name="list" layer={1}>
        <Kit name="sheet" x={80} y={75} width={106} only={["sheet-body"]} />
        <Ghost x={46} y={44} width={58} height={10} rx={5} />
        <Ghost x={46} y={68} width={44} height={10} rx={5} />
        <Ghost x={46} y={92} width={52} height={10} rx={5} />
      </Part>
      <Part name="lens" layer={3}>
        <path className="glim-empty-handle" d="M152 116L178 142" />
        <Body shape={{ cx: 128, cy: 92, r: 37 }} />
        <circle className="glim-empty-lens" cx={128} cy={92} r={28} />
      </Part>
      <Motes at={[[18, 28, 5], [184, 46, 6]]} />
    </>
  ),
  /** A database with no dump beside it. */
  dumps: () => (
    <>
      <Part name="database" layer={1}>
        <Kit name="cylinder" x={72} y={80} width={116} />
      </Part>
      <Part name="room" layer={3}>
        <Ghost x={136} y={38} width={52} height={70} />
      </Part>
      <Motes at={[[16, 24, 5], [184, 104, 6]]} />
    </>
  ),
  /** A flash drive with an empty slot where a plugin would sit. */
  plugins: () => (
    <>
      <Part name="drive" layer={1}>
        <Kit name="flash" x={88} y={104} width={166} />
      </Part>
      <Part name="room" layer={3}>
        <Ghost x={122} y={10} width={56} height={56} rx={10} />
      </Part>
      <Motes at={[[30, 36, 5], [190, 86, 6]]} />
    </>
  ),
  /** A pool with no snapshot taken of it yet. */
  snapshots: () => (
    <>
      <Part name="room" layer={1}>
        <Ghost x={36} y={6} width={128} height={36} />
      </Part>
      <Part name="pool" layer={2}>
        <Kit name="zfs" x={100} y={98} width={172} />
      </Part>
      <Motes at={[[14, 28, 5], [188, 22, 6]]} />
    </>
  ),
  /** A pool that waits for what another server will send it. */
  replica: () => (
    <>
      <Part name="pool" layer={1}>
        <Kit name="zfs" x={116} y={82} width={156} />
      </Part>
      <Part name="way" layer={3}>
        <path className="glim-empty-way" d="M6 82H32M24 70L36 82L24 94" />
      </Part>
      <Motes at={[[20, 34, 5], [180, 104, 6]]} />
    </>
  ),
  /** A disk with no image taken of it yet. */
  disk: () => (
    <>
      <Part name="disk" layer={1}>
        <Body shape={{ x: 22, y: 12, width: 104, height: 132, rx: 14 }} />
        <circle className="glim-art-fill-deep" cx={74} cy={64} r={36} />
        <circle className="glim-art-fill-accent" cx={74} cy={64} r={9} />
      </Part>
      <Part name="room" layer={3}>
        <Ghost x={138} y={36} width={50} height={74} />
      </Part>
      <Motes at={[[162, 20, 5], [178, 104, 6]]} />
    </>
  ),
  /** A vault and the faint shape of a key no one keeps yet. */
  keys: () => (
    <>
      <Part name="vault" layer={1}>
        <Kit name="vault" x={58} y={80} width={100} />
      </Part>
      <Part name="key" layer={3}>
        <g transform="translate(86 28) scale(.68)">
          <GhostKey />
        </g>
      </Part>
      <Motes at={[[152, 26, 5], [180, 104, 6]]} />
    </>
  ),
  /** A key board with an empty hook and the faint shape of the key to come. */
  key: () => (
    <>
      <Part name="board" layer={1}>
        <Body shape={{ x: 22, y: 12, width: 156, height: 44, rx: 12 }} />
        {[60, 100, 140].map((x) => (
          <circle key={x} className="glim-art-fill-deep" cx={x} cy={34} r={7} />
        ))}
      </Part>
      <Part name="key" layer={3}>
        <circle className="glim-empty-ghost" cx={100} cy={82} r={20} />
        <Ghost x={95} y={98} width={10} height={46} rx={5} />
        <Ghost x={100} y={117} width={20} height={10} rx={4} />
        <Ghost x={100} y={131} width={16} height={9} rx={4} />
      </Part>
      <Motes at={[[44, 102, 5], [158, 104, 6]]} />
    </>
  ),
  /** A log with no line written in it. */
  log: () => (
    <>
      <Part name="log" layer={1}>
        <Body shape={{ x: 38, y: 8, width: 124, height: 136, rx: 14 }} />
      </Part>
      <Part name="lines" layer={2}>
        {[0, 1, 2, 3].map((k) => (
          <g key={k}>
            <circle className="glim-art-fill-deep" cx={60} cy={36 + k * 28} r={6} />
            <Ghost x={74} y={31 + k * 28} width={k % 2 ? 52 : 70} height={10} rx={5} />
          </g>
        ))}
      </Part>
      <Motes at={[[20, 50, 5], [180, 104, 6]]} />
    </>
  ),
  /** A bell that has nowhere to ring yet. */
  bell: () => (
    <>
      <Part name="bell" layer={1}>
        <Body tone="accent" shape={{ cx: 100, cy: 14, r: 11 }} />
        <Body tone="accent" shape={{ box: [34, 18, 132, 104], d: "M100 18C66 18 54 44 54 74V98L34 120H166L146 98V74C146 44 134 18 100 18Z" }} />
        <Body shape={{ cx: 100, cy: 134, r: 13 }} />
      </Part>
      <Part name="waves" layer={3}>
        <path className="glim-empty-wave" d="M172 42C188 62 188 94 172 114M28 42C12 62 12 94 28 114" />
      </Part>
      <Motes at={[[188, 22, 5], [12, 104, 6]]} />
    </>
  ),

  /** A registry in the cloud with no image in it. */
  registry: () => (
    <>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={100} y={64} width={184} />
      </Part>
      <Part name="room" layer={3}>
        <Ghost x={60} y={112} width={80} height={34} rx={5} />
      </Part>
      <Motes at={[[14, 104, 5], [188, 104, 6]]} />
    </>
  ),

  /** A padlock and the faint shape of a sign-in not kept yet. */
  signin: () => (
    <>
      <Part name="lock" layer={1}>
        <Kit name="padlock" x={58} y={78} width={88} />
      </Part>
      <Part name="card" layer={3}>
        <Ghost x={110} y={46} width={80} height={58} rx={10} />
      </Part>
      <Motes at={[[150, 24, 5], [184, 104, 6]]} />
    </>
  ),
  /** A switch that stands off. */
  switch: () => (
    <>
      <Part name="track" layer={1}>
        <Body shape={{ x: 10, y: 30, width: 180, height: 92, rx: 46 }} />
        <rect className="glim-art-fill-deep" x={24} y={44} width={152} height={64} rx={32} />
      </Part>
      <Part name="knob" layer={2}>
        <Body tone="accent" shape={{ cx: 56, cy: 76, r: 36 }} />
      </Part>
      <Motes at={[[172, 16, 5], [28, 104, 6]]} />
    </>
  ),

  /** A place in the cloud that could not be read. */
  unreadable: () => (
    <>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={90} y={84} width={176} only={["cloud-body"]} />
      </Part>
      <Part name="badge" layer={3}>
        <g className="glim-art-pop">
          <circle className="glim-empty-warn" cx={160} cy={38} r={26} />
          <rect className="glim-art-fill-deep" x={156} y={22} width={8} height={20} rx={4} />
          <circle className="glim-art-fill-deep" cx={160} cy={52} r={4.5} />
        </g>
      </Part>
      <Motes at={[[16, 36, 5], [188, 104, 6]]} />
    </>
  ),
  /** Two servers that are not joined yet: the line between them is dashed
   *  and its plugs hang apart. */
  connections: () => (
    <>
      <Part name="servers" layer={1}>
        <Kit name="server" x={34} y={78} width={60} />
        <Kit name="server" x={166} y={78} width={60} />
      </Part>
      <Part name="line" layer={2}>
        <path className="glim-empty-way" d="M66 78H84M116 78H134" />
        <Body tone="accent" shape={{ x: 82, y: 66, width: 16, height: 24, rx: 5 }} />
        <Body tone="accent" shape={{ x: 102, y: 66, width: 16, height: 24, rx: 5 }} />
      </Part>
      <Motes at={[[100, 34, 5], [100, 104, 6]]} />
    </>
  ),
  /** A cabinet with its drawer pulled out and nothing in it. */
  backups: () => (
    <>
      <Part name="cabinet" layer={1}>
        <Body shape={{ x: 46, y: 8, width: 108, height: 132, rx: 14 }} />
        <rect className="glim-art-fill-stone-shade" x={60} y={22} width={80} height={44} rx={8} />
        <rect className="glim-art-fill-detail" x={86} y={40} width={28} height={8} rx={4} />
        <rect className="glim-art-fill-deep" x={60} y={76} width={80} height={52} rx={8} />
      </Part>
      <Part name="drawer" layer={2}>
        <Body shape={{ x: 52, y: 106, width: 96, height: 40, rx: 10 }} />
        <rect className="glim-art-fill-detail" x={86} y={122} width={28} height={8} rx={4} />
      </Part>
      <Motes at={[[78, 92, 5], [124, 88, 6]]} />
    </>
  ),
  /** A rack with no server in it yet, and the plus that adds one. */
  server: () => (
    <>
      <Part name="rack" layer={1}>
        <Kit name="server" x={86} y={78} width={88} />
      </Part>
      <Part name="add" layer={3}>
        <g className="glim-art-pop">
          <Body tone="accent" shape={{ x: 148, y: 22, width: 14, height: 46, rx: 5 }} />
          <Body tone="accent" shape={{ x: 132, y: 38, width: 46, height: 14, rx: 5 }} />
        </g>
      </Part>
      <Motes at={[[20, 40, 5], [176, 104, 6]]} />
    </>
  ),
} satisfies Record<string, () => ReactNode>;

export type EmptyName = keyof typeof PICTURES;

/** EmptyArt is the picture of an empty list, for EmptyState's glyph. */
export function EmptyArt({ name }: { name: EmptyName }) {
  const Picture = PICTURES[name];
  return (
    <span className="glim-empty-art">
      <svg viewBox="0 0 200 150" className={`${ART} glim-empty-own`} aria-hidden="true">
        <Picture />
      </svg>
    </span>
  );
}
