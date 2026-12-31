// The pictures on the Verify and Security pages. Each is drawn as its last
// frame and set in motion by the stylesheet, so it stands still wherever
// motion is off.
import type { CSSProperties, ReactNode } from "react";
import { ART, Kit, Lit, Part } from "../../components/art";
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

type StepKind = "damage" | "start" | "offsite" | "delete";

const STEP_ART: Record<StepKind, ReactNode> = {
  damage: (
    <>
      <Part name="sheet" layer={1}>
        <Kit name="sheet" x={62} y={46} width={54} />
      </Part>
      <Part name="lens" layer={2}>
        <g className="glim-step-lens">
          <g transform="rotate(45 42 56)">
            <Lit tone="accent" shape={{ x: 54, y: 53, width: 18, height: 6, rx: 3 }} />
          </g>
          <Lit tone="accent" shape={{ cx: 42, cy: 56, r: 15 }} />
          <circle className="glim-art-fill-detail" cx="42" cy="56" r="10" />
        </g>
      </Part>
      <Part name="tick" layer={3}>
        <g className="glim-art-pop">
          <g className="glim-step-pop">
            <Lit tone="ok" shape={{ cx: 88, cy: 70, r: 15 }} />
            <Tick x={76} y={58} size={24} />
          </g>
        </g>
      </Part>
    </>
  ),
  start: (
    <>
      <Part name="server" layer={1}>
        <Kit name="server" x={60} y={50} width={62} />
      </Part>
      <Part name="copy" layer={2}>
        <g className="glim-step-drop">
          <Kit name="container" x={60} y={34} width={76} />
        </g>
      </Part>
      <Part name="play" layer={3}>
        <circle className="glim-step-ring" cx="92" cy="62" r="17" />
        <g className="glim-art-pop">
          <g className="glim-step-pop">
            <Kit name="play" x={92} y={62} width={34} />
          </g>
        </g>
      </Part>
    </>
  ),
  offsite: (
    <>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={38} y={26} width={66} />
      </Part>
      <Part name="sheet" layer={2}>
        <g className="glim-step-travel">
          <Kit name="sheet" x={82} y={48} width={32} />
        </g>
      </Part>
      <Part name="folder" layer={3}>
        <g className="glim-art-pop">
          <Kit name="folder" x={82} y={66} width={60} />
        </g>
      </Part>
    </>
  ),
  delete: (
    <>
      <Part name="copy" layer={1}>
        <g className="glim-step-fall">
          <Kit name="sheet" x={60} y={32} width={36} />
        </g>
      </Part>
      <Part name="bin" layer={2}>
        <Kit name="bin" x={60} y={52} width={58} only={["bin-body"]} />
      </Part>
      <Part name="lid" layer={3}>
        <g transform="rotate(-14 34 22)">
          <g className="glim-art-pop">
            <g className="glim-step-lid">
              <Kit name="bin" x={60} y={48} width={58} only={["bin-lid"]} />
            </g>
          </g>
        </g>
      </Part>
    </>
  ),
};

/** PackGrid draws the backed-up data as a hundred packs and marks the share a
 *  check reads. */
function PackGrid({ percent }: { percent: number }) {
  const sample = Math.max(0, Math.min(PACKS, Math.round(percent)));
  return (
    <svg viewBox="-2 -4 204 58" aria-hidden="true" className={`h-[72px] w-64 max-w-full flex-none ${ART}`}>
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
  );
}

/** CheckSteps lists what one run of the trial restore does, in its order. The
 *  switches above it add their steps. */
export function CheckSteps({ percent, startTest, offsite }: { percent: number; startTest: boolean; offsite: boolean }) {
  const { t } = useT();
  const steps: ["read" | StepKind, string][] = [
    ["read", t("verify.steps.read").replace("{n}", String(percent))],
    ["damage", t("verify.steps.damage")],
  ];
  if (startTest) steps.push(["start", t("verify.steps.start")]);
  if (offsite) steps.push(["offsite", t("verify.steps.offsite")]);
  if (startTest || offsite) steps.push(["delete", t("verify.steps.delete")]);
  return (
    <figure className="glim-pic glim-scene flex flex-col gap-3">
      <figcaption className="text-sm font-semibold text-stone-text">{t("verify.steps.title")}</figcaption>
      <ol className="flex flex-col gap-4 lg:flex-row lg:items-start lg:gap-1">
        {steps.map(([kind, words], i) => (
          <li
            key={kind}
            style={{ "--step": i } as CSSProperties}
            className={`flex min-w-0 items-center gap-1 lg:items-start ${kind === "read" ? "lg:flex-none" : "lg:max-w-48 lg:flex-1"}`}
          >
            {i > 0 && (
              <svg viewBox="0 0 24 90" aria-hidden="true" className="hidden h-[72px] w-5 flex-none lg:block rtl:-scale-x-100">
                <path className="glim-scene-arrow" d="M3 45h17M13 38l7 7-7 7" />
              </svg>
            )}
            <span
              className={`flex min-w-0 flex-1 lg:flex-col lg:items-center lg:gap-1.5 ${kind === "read" ? "flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3" : "items-center gap-3"}`}
            >
              {kind === "read" ? (
                <PackGrid percent={percent} />
              ) : (
                <svg viewBox="0 0 120 90" aria-hidden="true" className={`h-[72px] w-24 flex-none ${ART}`}>
                  {STEP_ART[kind]}
                </svg>
              )}
              <span className="min-w-0 text-sm text-stone-textSub wrap-break-word lg:text-center">{words}</span>
            </span>
          </li>
        ))}
      </ol>
    </figure>
  );
}

// The packs land under the storage location, each a little after the last one.
const PACKS_AT = [340, 392, 444];
const PACK_Y = 116;
const VAULT_X = 84;

/**
 * CryptScene shows what a backup leaves at a storage location: sealed packs
 * when it is encrypted, readable files when it is not. The key stays beside
 * the vault and never travels with them.
 */
export function CryptScene({ sealed }: { sealed: boolean }) {
  const { t } = useT();
  return (
    <div className={`glim-pic glim-scene mx-auto w-full max-w-[680px] ${sealed ? "" : "glim-crypt-open"}`}>
      <svg viewBox="0 0 480 164" role="img" aria-label={t(sealed ? "tile.crypt.sceneAlt" : "tile.crypt.sceneAltOpen")} className={ART}>
        <Part name="places" layer={1}>
          <text className="glim-crypt-caption" x={VAULT_X} y="156" textAnchor="middle">
            {t("tile.crypt.atHome")}
          </text>
          <text className="glim-crypt-caption" x="392" y="156" textAnchor="middle">
            {t("tile.crypt.location")}
          </text>
        </Part>
        <Part name="way" layer={1}>
          <path className="glim-scene-flow" fill="none" d="M140 72C196 32 256 32 316 60" />
        </Part>
        <Part name="location" layer={2}>
          <Kit name="cloud" x={392} y={52} width={124} />
        </Part>
        {/* Both faces of a pack are drawn, so a flip of the toggle fades one
            into the other. */}
        <Part name="packs" layer={3}>
          {PACKS_AT.map((x, turn) => (
            <g key={x} transform={`translate(${x} ${PACK_Y})`}>
              <g style={{ "--parcel-from": `${VAULT_X - x}px`, "--parcel-turn": turn, "--parcel-hop": 5 } as CSSProperties}>
                <g className="glim-parcel-fly">
                  <g className="glim-parcel-hop">
                    <g className="glim-crypt-sealed">
                      <Kit name="box" x={0} y={0} width={44} />
                      <Kit name="padlock" x={0} y={4.4} width={19} />
                    </g>
                    <g className="glim-crypt-readable">
                      <Kit name="sheet" x={0} y={0} width={29} />
                    </g>
                  </g>
                </g>
              </g>
            </g>
          ))}
        </Part>
        <Part name="vault" layer={4}>
          <Kit name="vault" x={VAULT_X} y={78} width={96} />
        </Part>
        <Part name="key" layer={5}>
          <g className="glim-art-pop">
            <Kit name="key" x={160} y={112} width={40} />
          </g>
        </Part>
      </svg>
    </div>
  );
}
