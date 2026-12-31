// The pictures on the Verify and Security pages. Each is drawn as its last
// frame and set in motion by the stylesheet, so it stands still wherever
// motion is off.
import type { CSSProperties, ReactNode } from "react";
import { ART, Kit, Lit, Part } from "../../components/art";
import { useT } from "../../lib/i18n";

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

type StepKind = "read" | "damage" | "start" | "offsite" | "delete";

const STEP_ART: Record<StepKind, ReactNode> = {
  read: (
    <>
      <Part name="vault" layer={1}>
        <Kit name="vault" x={46} y={45} width={66} />
      </Part>
      <Part name="sheet" layer={2}>
        <Kit name="sheet" x={82} y={50} width={36} />
      </Part>
      <Part name="lens" layer={3}>
        <g className="glim-art-pop">
          <g transform="rotate(45 90 54)">
            <Lit tone="accent" shape={{ x: 102, y: 51, width: 18, height: 6, rx: 3 }} />
          </g>
          <Lit tone="accent" shape={{ cx: 90, cy: 54, r: 15 }} />
          <circle className="glim-art-fill-detail" cx="90" cy="54" r="10" />
        </g>
      </Part>
    </>
  ),
  damage: (
    <>
      <Part name="back" layer={1}>
        <Kit name="sheet" x={44} y={42} width={46} />
      </Part>
      <Part name="front" layer={2}>
        <Kit name="sheet" x={64} y={50} width={46} />
      </Part>
      <Part name="tick" layer={3}>
        <g className="glim-art-pop">
          <Lit tone="ok" shape={{ cx: 86, cy: 68, r: 15 }} />
          <Tick x={74} y={56} size={24} />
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
        <Kit name="container" x={60} y={34} width={76} />
      </Part>
      <Part name="play" layer={3}>
        <g className="glim-art-pop">
          <Kit name="play" x={92} y={62} width={34} />
        </g>
      </Part>
    </>
  ),
  offsite: (
    <>
      <Part name="cloud" layer={1}>
        <Kit name="cloud" x={48} y={34} width={76} />
      </Part>
      <Part name="folder" layer={2}>
        <Kit name="folder" x={76} y={64} width={62} />
      </Part>
      <Part name="way" layer={3}>
        <g className="glim-art-pop">
          <path className="glim-scene-arrow" d="M76 42v26M66 59l10 10 10-10" />
        </g>
      </Part>
    </>
  ),
  delete: (
    <>
      <Part name="copy" layer={1}>
        <Kit name="sheet" x={60} y={32} width={36} />
      </Part>
      <Part name="bin" layer={2}>
        <Kit name="bin" x={60} y={52} width={58} only={["bin-body"]} />
      </Part>
      <Part name="lid" layer={3}>
        <g transform="rotate(-14 34 22)">
          <g className="glim-art-pop">
            <Kit name="bin" x={60} y={48} width={58} only={["bin-lid"]} />
          </g>
        </g>
      </Part>
    </>
  ),
};

/** CheckSteps lists what one run of the trial restore does, in its order. The
 *  switches above it add their steps. */
export function CheckSteps({ percent, startTest, offsite }: { percent: number; startTest: boolean; offsite: boolean }) {
  const { t } = useT();
  const steps: [StepKind, string][] = [
    ["read", t("verify.steps.read").replace("{n}", String(percent))],
    ["damage", t("verify.steps.damage")],
  ];
  if (startTest) steps.push(["start", t("verify.steps.start")]);
  if (offsite) steps.push(["offsite", t("verify.steps.offsite")]);
  if (startTest || offsite) steps.push(["delete", t("verify.steps.delete")]);
  return (
    <figure className="glim-pic glim-scene flex flex-col gap-3">
      <figcaption className="text-sm font-semibold text-stone-text">{t("verify.steps.title")}</figcaption>
      <ol className="flex flex-col gap-3 sm:flex-row sm:items-start sm:gap-1">
        {steps.map(([kind, words], i) => (
          <li key={kind} className="flex min-w-0 items-center gap-1 sm:max-w-48 sm:flex-1 sm:items-start">
            {i > 0 && (
              <svg viewBox="0 0 24 90" aria-hidden="true" className="hidden h-[72px] w-5 flex-none sm:block rtl:-scale-x-100">
                <path className="glim-scene-arrow" d="M3 45h17M13 38l7 7-7 7" />
              </svg>
            )}
            <span className="flex min-w-0 flex-1 items-center gap-3 sm:flex-col sm:gap-1.5">
              <svg viewBox="0 0 120 90" aria-hidden="true" className={`h-[72px] w-24 flex-none ${ART}`}>
                {STEP_ART[kind]}
              </svg>
              <span className="min-w-0 text-sm text-stone-textSub wrap-break-word sm:text-center">{words}</span>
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
