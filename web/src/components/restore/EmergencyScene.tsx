// The emergency as one picture: the kit is read, the key opens, the storage
// locations are found and the entries come back. Each station is a vault
// whose round door swings open as it starts. The markup is the last frame,
// with every door open and every station done, and the stylesheet plays it.
import { useId, type CSSProperties, type ReactNode } from "react";
import { useT, type TranslationKey } from "../../lib/i18n";
import { ART, Kit, Lit, Part, type KitName } from "../art";
import { IconSearch } from "../glyphs";
import { IconRestore } from "../navGlyphs";

// When each station is done, as a share of the pass.
const DONE = [0.22, 0.44, 0.66, 0.9];
const WORDS: TranslationKey[] = ["emergency.scene.kit", "emergency.scene.key", "emergency.scene.find", "emergency.scene.back"];
const SPOTS: [number, number][] = [
  [-11, -8],
  [11, -8],
  [0, 11],
];
const Y = 46;
// How far the shackle rises before it swings, enough to free its right leg
// while the left one stays in the body.
const SHACKLE_LIFT = 2.2;

function centre(k: number): number {
  return 50 + k * 100;
}

function starts(k: number): number {
  return k === 0 ? 0.04 : DONE[k - 1] + 0.04;
}

function at(share: number, more: Record<string, number | string> = {}): CSSProperties {
  return { "--at": share, ...more } as CSSProperties;
}

function Glyph({ size, children }: { size: number; children: ReactNode }) {
  const scale = size / 16;
  return <g transform={`translate(${-size / 2} ${-size / 2}) scale(${scale})`}>{children}</g>;
}

/** Three small things that turn up one after the other in a station. */
function Found({ from, step, pieces }: { from: number; step: number; pieces: KitName[] }) {
  return (
    <>
      {pieces.map((name, i) => (
        <g key={name} transform={`translate(${SPOTS[i][0]} ${SPOTS[i][1]})`}>
          <g className="glim-rescue-glyph glim-clock-show glim-clock-pop" style={at(from + i * step)}>
            <Kit name={name} x={0} y={0} width={name === "containerend" ? 15 : 17} />
          </g>
        </g>
      ))}
    </>
  );
}

function RecoveryKit() {
  return <Kit name="recovery" x={0} y={0} width={36} />;
}

// The opening of a station's vault, and the part of it right of the keyhole,
// where the key shows once its tip is in.
const OPENING = 24.6;
const KEYHOLE = { x: 0, y: 3.32 };
const EDGE = Math.sqrt(OPENING ** 2 - KEYHOLE.x ** 2).toFixed(2);
const KEYWAY = `M${KEYHOLE.x} -${EDGE}A${OPENING} ${OPENING} 0 1 1 ${KEYHOLE.x} ${EDGE}Z`;

/** The grey key glides in from the vault's edge, slides into the keyhole and
 *  turns over, then the shackle springs up and swings open about its left
 *  leg and a glint settles on it. Everything stays inside the opening. */
function Lock() {
  const id = useId().replace(/[^\w-]/g, "");
  const still = { "--motion-scene-hop": "0px" };
  const lift = at(0.38, { "--land": 0.395, "--from-y": `${SHACKLE_LIFT}px`, ...still });
  const swing = { ...at(0.395, { "--land": 0.425, "--turn": "-28deg" }), transformBox: "view-box", transformOrigin: "-5.87px -2.3px" } as CSSProperties;
  const turn = { ...at(0.36, { "--land": 0.38, ...still }), transformBox: "fill-box", transformOrigin: "center" } as CSSProperties;
  return (
    <g className="glim-clock-dim" style={at(starts(1))}>
      <clipPath id={`${id}-in`}>
        <circle r={OPENING} />
      </clipPath>
      <clipPath id={`${id}-way`}>
        <path d={KEYWAY} />
      </clipPath>
      <g clipPath={`url(#${id}-in)`}>
        <g className="glim-clock-fly glim-clock-ease" style={lift}>
          <g transform={`translate(0 ${-SHACKLE_LIFT})`}>
            <g className="glim-clock-fly glim-clock-ease" style={swing}>
              <Kit name="padlock" x={0} y={0} width={24} only={["padlock-shackle"]} />
            </g>
          </g>
        </g>
        <Kit name="padlock" x={0} y={0} width={24} only={["padlock-body"]} />
      </g>
      <g clipPath={`url(#${id}-way)`}>
        <g transform={`translate(6 ${KEYHOLE.y})`}>
          <g className="glim-clock-fly glim-clock-ease" style={at(0.31, { "--land": 0.345, "--from-x": "20px", ...still })}>
            <g className="glim-clock-fly glim-clock-ease" style={at(0.345, { "--land": 0.36, "--from-x": "3px", ...still })}>
              <g className="glim-clock-fly glim-clock-ease glim-rescue-key-turn" style={turn}>
                <g className="glim-rescue-key" transform="scale(-1 1)">
                  <Kit name="key" x={0} y={0} width={18} />
                </g>
              </g>
            </g>
          </g>
        </g>
      </g>
      <g transform="translate(12 -13)">
        <g className="glim-clock-show glim-clock-pop" style={at(0.425, { "--until": 0.47 })}>
          <path className="glim-art-fill-accent" d="M0 -3.2Q.5 -.5 3.2 0Q.5 .5 0 3.2Q-.5 .5 -3.2 0Q-.5 -.5 0 -3.2Z" />
        </g>
      </g>
    </g>
  );
}

const BOLTS = Array.from({ length: 8 }, (_, i) => (i * Math.PI) / 4);

/** The round door of a station's vault, which swings open on its hinge at
 *  the left once the station starts and stays open. */
function Door({ k }: { k: number }) {
  const swing = { ...at(starts(k), { "--land": starts(k) + 0.05 }), transformBox: "view-box", transformOrigin: "-25px 0px" } as CSSProperties;
  return (
    <g className="glim-clock-fly glim-clock-swing" style={swing}>
      <Lit tone="stone" shape={{ cx: 0, cy: 0, r: 24 }} />
      {BOLTS.map((a) => (
        <circle key={a} className="glim-art-fill-detail" cx={(Math.cos(a) * 18).toFixed(2)} cy={(Math.sin(a) * 18).toFixed(2)} r="1.6" />
      ))}
      <circle r="8" strokeWidth="2.6" className="glim-art-stroke-accent fill-none" />
      <path d="M0 -8V8M-8 0H8" strokeWidth="2" className="glim-art-stroke-accent" />
      <circle r="3" className="glim-art-fill-detail" />
    </g>
  );
}

function Search({ from, step, waits, pieces }: { from: number; step: number; waits: () => ReactNode; pieces: KitName[] }) {
  const Waits = waits;
  return (
    <>
      <g className="glim-rescue-glyph-wait glim-clock-wait" style={at(from)}>
        <Glyph size={18}>
          <Waits />
        </Glyph>
      </g>
      <Found from={from} step={step} pieces={pieces} />
    </>
  );
}

const STATIONS: (() => ReactNode)[] = [
  RecoveryKit,
  Lock,
  () => <Search from={0.52} step={0.045} waits={IconSearch} pieces={["server", "cloud", "zfs"]} />,
  () => <Search from={0.74} step={0.05} waits={IconRestore} pieces={["containerend", "vm", "folder"]} />,
];

export function EmergencyScene({ words = false }: { words?: boolean }) {
    const { t } = useT();

  return (
    <div className="glim-pic glim-clock glim-clock-long mx-auto flex w-full max-w-[520px] flex-col gap-1.5">
      <svg viewBox="0 0 400 92" role="img" aria-label={t("emergency.scene.alt")} className={`block h-auto w-full overflow-visible ${ART}`}>
        <Part name="tracks" layer={1}>
          {[0, 1, 2].map((k) => {
            const d = `M${centre(k) + 35} ${Y}H${centre(k + 1) - 35}`;
            return (
              <g key={k}>
                <path className="glim-rescue-track" d={d} />
                <path className="glim-rescue-track glim-rescue-track-lit glim-clock-show" d={d} style={at(DONE[k] + 0.03)} />
                <g transform={`translate(${centre(k + 1) - 35} ${Y})`}>
                  <g className="glim-clock-show" style={at(DONE[k], { "--until": DONE[k] + 0.04 })}>
                    <circle
                      className="glim-rescue-fill glim-clock-fly"
                      r="4"
                      style={at(DONE[k], { "--land": DONE[k] + 0.04, "--from-x": "-30px" })}
                    />
                  </g>
                </g>
              </g>
            );
          })}
        </Part>
        {STATIONS.map((Inside, k) => (
          <Part key={k} name={`station-${k + 1}`} layer={k + 2}>
            <g transform={`translate(${centre(k)} ${Y})`}>
              <g className="glim-art-pop">
                <circle className="glim-rescue-ring glim-clock-show" r="35" style={at(starts(k), { "--until": DONE[k] + 0.02 })} />
                <Lit tone="stone" shape={{ cx: 0, cy: 0, r: 30 }} />
                <circle r="25" className="glim-art-fill-deep" />
                <rect x="-33" y="-12" width="6" height="8" rx="2" className="glim-art-fill-detail" />
                <rect x="-33" y="4" width="6" height="8" rx="2" className="glim-art-fill-detail" />
                <Inside />
                <Door k={k} />
                <g transform="translate(22 -22)">
                  <g className="glim-clock-show glim-clock-pop" style={at(DONE[k])}>
                    <circle className="glim-rescue-ok" r="8" />
                    <path className="glim-rescue-tick" d="M-3.4 .2l2.4 2.4 4.4-4.8" />
                  </g>
                </g>
              </g>
            </g>
          </Part>
        ))}
      </svg>
      {words && (
        <div className="grid grid-cols-4" aria-hidden="true">
          {WORDS.map((key, k) => (
            <span
              key={key}
              className="glim-rescue-word flex flex-col items-center gap-1 px-1 text-center text-xs leading-tight"
              style={at(starts(k), { "--until": DONE[k] })}
            >
              <b className="inline-flex h-[18px] w-[18px] items-center justify-center rounded-full text-meta tabular-nums">{k + 1}</b>
              <span>{t(key)}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
