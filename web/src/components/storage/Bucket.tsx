import { useId, type CSSProperties, type ReactNode } from "react";

// The bucket stands in a 34 by 40 box: its handle arcs over an open rim seen
// a little from above, and the body narrows from the rim to a rounded floor.
const RIM = { cx: 17, cy: 12, rx: 13.8, ry: 3.6 };
const OPENING = { cx: 17, cy: 12.3, rx: 11.6, ry: 2.5 };
const TOP = { y: 12, half: 13 };
const BASE = { y: 36, half: 9, sag: 2 };
const BODY = `M${17 - TOP.half} ${TOP.y}L${17 - BASE.half} ${BASE.y}A${BASE.half} ${BASE.sag} 0 0 0 ${17 + BASE.half} ${BASE.y}L${17 + TOP.half} ${TOP.y}Z`;
// The body's shaded half lies below its diagonal, from the rim's right end
// to the floor's left one.
const DIAGONAL = { x0: 17 + TOP.half, y0: TOP.y, x1: 17 - BASE.half, y1: BASE.y + BASE.sag };
const SHADE = `M${DIAGONAL.x0} ${DIAGONAL.y0}L${DIAGONAL.x1} ${DIAGONAL.y1}H34V${DIAGONAL.y0}Z`;
const HANDLE = "M2.6 13A14.4 12 0 0 1 31.4 13H29.8A12.8 10.6 0 0 0 4.2 13Z";

/** Where the surface stands when the bucket is full, and when it is empty. */
const BRIM = OPENING.cy;
const FLOOR = BASE.y;
// Where the contents stand in a bucket nobody knows the size of.
const UNSIZED_LEVEL = 28;

// A wave running up a wall, drawn at the left one and mirrored at the right.
const CREST = "M-5 .6V-1H0C.9 -.55 2.7 -.03 6 0V.6z";
// The quiet bubbles and the ones that burst above the surface, as x and
// radius. The stylesheet times each by its place among its siblings.
const BUBBLES = [
  [10.5, 0.5],
  [16.5, 0.45],
  [24.5, 0.7],
];
const POPS = [
  [13.5, 0.7],
  [19, 0.6],
  [21, 0.65],
];

const n = (v: number) => +v.toFixed(2);

function ellipse(cx: number, cy: number, rx: number, ry: number): string {
  return `M${n(cx - rx)} ${n(cy)}a${n(rx)} ${n(ry)} 0 1 0 ${n(2 * rx)} 0a${n(rx)} ${n(ry)} 0 1 0 ${n(-2 * rx)} 0z`;
}

/** The body's outer edge at height y, as the distance from the middle. */
function halfWidth(y: number): number {
  return TOP.half - ((TOP.half - BASE.half) * (y - TOP.y)) / (BASE.y - TOP.y);
}

function diagonalAt(y: number): number {
  return DIAGONAL.x0 + ((DIAGONAL.x1 - DIAGONAL.x0) * (y - DIAGONAL.y0)) / (DIAGONAL.y1 - DIAGONAL.y0);
}

/** The rising, sloshing contents, drawn with the surface at y 0. */
function Contents({ level, rise, children }: { level: number; rise: number; children: ReactNode }) {
  return (
    <g className="glim-bucket-rise" style={{ "--bucket-rise": `${rise}px` } as CSSProperties}>
      <g transform={`translate(0 ${level})`}>{children}</g>
    </g>
  );
}

/**
 * Bucket draws an open bucket with its contents standing at `share`, from 0
 * empty to 1 at the rim, where the rim turns to the warning colour. Without a
 * share the size is unknown and the contents stand low. `warn` colours the
 * contents for a bucket that fills soon.
 */
export function Bucket({ share, warn = false, className = "" }: { share?: number; warn?: boolean; className?: string }) {
  const id = useId();
  const measured = share !== undefined;
  const level = n(measured ? FLOOR - share * (FLOOR - BRIM) : UNSIZED_LEVEL);
  const full = measured && share >= 0.98;
  const rise = n(FLOOR - level + 3);
  const wall = n(17 - halfWidth(level));
  // The surface as seen through the opening, wide enough at the brim to fill it.
  const surface = (OPENING.rx * halfWidth(level)) / halfWidth(BRIM) + 0.3;
  // The contents' own shaded half, drawn with the surface at y 0.
  const liquidShade = `M${n(diagonalAt(level))} 0H54V45H${n(diagonalAt(level + 45))}Z`;

  return (
    <svg
      viewBox="0 0 34 40"
      width="34"
      height="40"
      aria-hidden="true"
      className={`glim-bucket overflow-visible ${warn ? "glim-bucket-warn" : ""} ${full ? "glim-bucket-full" : ""} ${className}`}
      style={{ "--liquid-depth": (FLOOR - level).toFixed(2) } as CSSProperties}
    >
      <clipPath id={`${id}-body`}>
        <path d={BODY} />
      </clipPath>
      <clipPath id={`${id}-opening`}>
        <path d={ellipse(OPENING.cx, OPENING.cy, OPENING.rx, OPENING.ry)} />
      </clipPath>
      <path className="glim-bucket-handle" d={HANDLE} />
      <path className="glim-bucket-body" d={BODY} />
      <g clipPath={`url(#${id}-body)`}>
        <path className="glim-bucket-shade" d={SHADE} />
        <Contents level={level} rise={rise}>
          <path className="glim-bucket-liquid glim-bucket-liquid-back glim-slosh-back" d="M-20 -.5H54V45H-20z" />
          <g className="glim-slosh">
            <path className="glim-bucket-liquid" d="M-20 0H54V45H-20z" />
            <path className="glim-bucket-liquid glim-slosh-hump" d="M11 .6V0C13 0 14.5 -1 17 -1S21 0 23 0V.6z" />
            <g transform={`translate(${wall} 0)`}>
              <path className="glim-bucket-liquid glim-slosh-crest glim-slosh-crest-left" d={CREST} />
            </g>
            <g transform={`translate(${n(34 - wall)} 0) scale(-1 1)`}>
              <path className="glim-bucket-liquid glim-slosh-crest glim-slosh-crest-right" d={CREST} />
            </g>
            <path className="glim-bucket-liquid-shade" d={liquidShade} />
          </g>
          <g>
            {BUBBLES.map(([cx, r]) => (
              <circle key={cx} className="glim-slosh-bubble" cx={cx} cy="0" r={r} />
            ))}
          </g>
          <g>
            {POPS.map(([cx, r]) => (
              <g key={cx} className="glim-slosh-pop">
                <circle className="glim-slosh-pop-bubble" cx={cx} cy="0" r={r} />
                <circle className="glim-slosh-pop-ring" cx={cx} cy="0" r={r} />
                <circle className="glim-slosh-pop-drop" cx={cx} cy="0" r=".3" />
                <circle className="glim-slosh-pop-drop" cx={cx} cy="0" r=".3" />
                <circle className="glim-slosh-pop-drop" cx={cx} cy="0" r=".3" />
              </g>
            ))}
          </g>
        </Contents>
      </g>
      <circle className="glim-bucket-handle" cx={n(17 - halfWidth(14.6) + 0.2)} cy="14.6" r="1.2" />
      <circle className="glim-bucket-handle" cx={n(17 + halfWidth(14.6) - 0.2)} cy="14.6" r="1.2" />
      <path className="glim-bucket-lip" d={ellipse(RIM.cx, RIM.cy + 1.2, RIM.rx, RIM.ry)} />
      <path className="glim-bucket-rim" d={ellipse(RIM.cx, RIM.cy, RIM.rx, RIM.ry)} />
      <path className="glim-bucket-inner" d={ellipse(OPENING.cx, OPENING.cy, OPENING.rx, OPENING.ry)} />
      <g clipPath={`url(#${id}-opening)`}>
        <path className="glim-bucket-opening" d={ellipse(OPENING.cx, OPENING.cy + 1.6, OPENING.rx, OPENING.ry)} />
        <Contents level={level} rise={rise}>
          <g className="glim-slosh">
            <path className="glim-bucket-liquid" d={ellipse(17, 0, surface, (surface * OPENING.ry) / OPENING.rx)} />
          </g>
        </Contents>
      </g>
    </svg>
  );
}
