// The pictures on the Verify and Security pages. Each is drawn as its last
// frame and set in motion by the stylesheet, so it stands still wherever
// motion is off.
import type { CSSProperties } from "react";
import { ART, Kit, Lit, Panel, Part } from "../../components/art";
import { InfoBubble } from "../../components/InfoBubble";
import { useT } from "../../lib/i18n";

const PACKS = 100;
const COLUMNS = 20;

// A fixed shuffle of the packs. Raising the sample marks more squares and
// moves none.
const PACK_RANK = (() => {
  const order = Array.from({ length: PACKS }, (_, i) => i);
  const rank: number[] = [];
  let seed = 7;
  for (let i = PACKS - 1; i > 0; i--) {
    seed = (seed * 9301 + 49297) % 233280;
    const j = Math.floor((seed / 233280) * (i + 1));
    [order[i], order[j]] = [order[j], order[i]];
  }
  order.forEach((pack, k) => {
    rank[pack] = k;
  });
  return rank;
})();

const ROWS = Array.from({ length: PACKS / COLUMNS }, (_, row) => row);

function Tick({ x, y, size }: { x: number; y: number; size: number }) {
  const u = size / 8;
  return (
    <path
      className="glim-scene-cut-line"
      d={`M${x + 2 * u} ${y + 4.2 * u}l${1.5 * u} ${1.5 * u} ${2.6 * u}${-3 * u}`}
      strokeLinecap="round"
      strokeLinejoin="round"
    />
  );
}

/** PackGrid draws a backup as a hundred data packs and marks the share a
 *  check reads. */
export function PackGrid({ percent }: { percent: number }) {
  const { t } = useT();
  const sample = Math.max(0, Math.min(PACKS, Math.round(percent)));
  return (
    <figure className="glim-pic glim-scene flex min-w-0 flex-1 basis-64 flex-col gap-2">
      <svg viewBox="-2 -4 204 58" role="img" aria-label={t("tile.verify.packsAlt")} className={ART}>
        {ROWS.map((row) => (
          <Part key={row} name={`row-${row + 1}`} layer={row + 1}>
            {PACK_RANK.slice(row * COLUMNS, (row + 1) * COLUMNS).map((rank, k) => {
              const x = k * 10 + 1;
              const y = row * 10 + 1;
              return (
                <g key={k}>
                  <rect data-pack={k} className="glim-art-fill-stone" x={x} y={y} width="8" height="8" rx="1.5" />
                  {rank < sample && (
                    <g className="glim-pack-hit" style={{ "--pack-at": (x / 200).toFixed(3) } as CSSProperties}>
                      <Lit tone="accent" shape={{ x, y, width: 8, height: 8, rx: 1.5 }} />
                      <Tick x={x} y={y} size={8} />
                    </g>
                  )}
                </g>
              );
            })}
          </Part>
        ))}
        <Part name="scan" layer={6}>
          <g className="glim-art-pop">
            <rect className="glim-pack-scan" x="200" y="-3" width="3" height="56" rx="1.5" />
          </g>
        </Part>
      </svg>
      <figcaption className="flex items-center justify-center gap-1.5 text-xs text-stone-textSub">
        <span className="tabular-nums">{t("tile.verify.packs").replace("{n}", String(sample))}</span>
        <InfoBubble tip={t("tile.verify.packsHint")} />
      </figcaption>
    </figure>
  );
}

const PICKED: [number, number][] = [
  [6, 40],
  [18, 40],
  [6, 52],
  [18, 52],
];

function FileIcon({ x, turn }: { x: number; turn: number }) {
  return (
    <g className="glim-sandbox-file" style={{ "--file-turn": turn } as CSSProperties}>
      <Kit name="sheet" x={x + 8} y={55} width={17} />
    </g>
  );
}

/** SandboxPicture shows where a trial restore lands: in a sealed-off folder,
 *  and with the start test, a container started there once. */
export function SandboxPicture({ startTest }: { startTest: boolean }) {
  const { t } = useT();
  return (
    <figure className="glim-pic glim-scene flex min-w-0 flex-1 basis-64 flex-col gap-2">
      <svg viewBox="0 0 240 100" role="img" aria-label={t("tile.verify.sandboxAlt")} className={ART}>
        <Part name="sandbox" layer={1}>
          <Panel x={76} y={6} width={160} height={88} />
          <text className="glim-sandbox-word" x="88" y="24">
            {t("tile.verify.sandboxWord")}
          </text>
        </Part>
        <Part name="packs" layer={2}>
          {PICKED.map(([x, y]) => (
            <g key={`${x}:${y}`}>
              <Lit tone="accent" shape={{ x, y, width: 10, height: 10, rx: 2 }} />
              <Tick x={x} y={y} size={10} />
            </g>
          ))}
          <path className="glim-scene-flow" d="M34 51H70" />
          <path className="glim-scene-arrow" d="M66 46.5l5 4.5-5 4.5" />
        </Part>
        <Part name="files" layer={3}>
          <FileIcon x={90} turn={0} />
          <FileIcon x={114} turn={1} />
          <FileIcon x={138} turn={2} />
        </Part>
        <Part name="start" layer={4}>
          <g transform="translate(196 55)">
            <g className="glim-art-pop">
              {startTest && <circle className="glim-scene-ring glim-sandbox-pulse" r="15" />}
              {startTest ? (
                <Kit name="play" x={0} y={0} width={30} />
              ) : (
                <>
                  <circle className="glim-sandbox-idle" r="15" />
                  <path className="glim-sandbox-idle-mark" d="M-4.5 -7.5v15l12-7.5Z" />
                </>
              )}
            </g>
          </g>
          <text className="glim-sandbox-caption" x="196" y="86" textAnchor="middle">
            {startTest ? t("settings.startTest") : t("tile.verify.startTestOff")}
          </text>
        </Part>
      </svg>
      <figcaption className="flex items-center justify-center gap-1.5 text-xs text-stone-textSub">
        <span>{t("tile.verify.sandbox")}</span>
        <InfoBubble tip={t("tile.verify.sandboxHint")} />
      </figcaption>
    </figure>
  );
}

const SEALED: [number, number][] = [
  [379, 39],
  [403, 39],
  [379, 63],
  [403, 63],
];
// Where the packs leave from, next to the file they were cut from.
const DESK_X = 56;

/**
 * CryptScene shows what a backup leaves at a storage location: sealed packs
 * when it is encrypted, readable ones when it is not. The key never travels
 * with them and stays in the recovery kit.
 */
export function CryptScene({ sealed }: { sealed: boolean }) {
  const { t } = useT();
  return (
    <div className={`glim-pic glim-scene mx-auto w-full max-w-[680px] ${sealed ? "" : "glim-crypt-open"}`}>
      <svg viewBox="0 0 480 120" role="img" aria-label={t(sealed ? "tile.crypt.sceneAlt" : "tile.crypt.sceneAltOpen")} className={ART}>
        <Part name="places" layer={1}>
          <Panel x={8} y={8} width={200} height={86} />
          <text className="glim-sandbox-caption" x="108" y="112" textAnchor="middle">
            {t("tile.crypt.atHome")}
          </text>
          <Panel x={272} y={8} width={200} height={86} />
          <text className="glim-sandbox-caption" x="372" y="112" textAnchor="middle">
            {t("tile.crypt.location")}
          </text>
        </Part>
        <Part name="file" layer={2}>
          <Kit name="sheet" x={36} y={51} width={26} />
        </Part>
        <Part name="kit" layer={3}>
          <g className="glim-art-pop">
            <Kit name="recovery" x={98} y={46} width={50} />
          </g>
          <text className="glim-crypt-kit-word" x="130" y="50">
            {t("recovery.title")}
          </text>
        </Part>
        {/* Both faces of the eye and of each pack are drawn, so a flip of
            the toggle fades one into the other. */}
        <Part name="looker" layer={4}>
          <g className="glim-crypt-looker">
            <g className="glim-crypt-sealed">
              <Kit name="eyeoff" x={341} y={51} width={30} />
            </g>
            <g className="glim-crypt-readable">
              <Kit name="eye" x={341} y={51} width={30} />
            </g>
          </g>
        </Part>
        <Part name="packs" layer={5}>
          {SEALED.map(([x, y], turn) => (
            <g key={turn} transform={`translate(${x} ${y})`}>
              <g
                style={
                  {
                    "--parcel-from": `${DESK_X - x}px`,
                    "--parcel-turn": turn,
                    "--parcel-hop": 1 + turn * 0.35,
                  } as CSSProperties
                }
              >
                <g className="glim-parcel-fly">
                  <g className="glim-parcel-hop">
                    <g className="glim-crypt-sealed">
                      <Kit name="padlock" x={0} y={0} width={15} />
                    </g>
                    <g className="glim-crypt-readable">
                      <Kit name="sheet" x={0} y={0} width={13} />
                    </g>
                  </g>
                </g>
                <circle className="glim-scene-ring glim-parcel-ring" r="8" />
              </g>
            </g>
          ))}
        </Part>
      </svg>
    </div>
  );
}
