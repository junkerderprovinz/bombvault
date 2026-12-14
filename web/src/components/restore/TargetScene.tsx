// What a restore does to the original, drawn per target: a copy lands next
// to it, it is replaced, files drop into a folder, or a ZIP leaves for the
// browser. The markup is the last frame and the stylesheet sets it in motion.
import type { CSSProperties, ReactNode } from "react";
import { useT } from "../../lib/i18n";
import type { RestoreWhere } from "../../lib/restorePlan";
import { ART, Kit, Lit, Part } from "../art";

/** What the server puts behind the name of a copy next to the original. */
export const COPY_SUFFIX = "-restored";

const VAULT = { x: 24, y: 30 };

function Box({ word, fresh = false }: { word: string; fresh?: boolean }) {
  return (
    <>
      {fresh ? (
        <rect className="glim-target-box glim-target-box-fresh" x="-41" y="-11" width="82" height="22" rx="5" />
      ) : (
        <Lit tone="stone" shape={{ x: -41, y: -11, width: 82, height: 22, rx: 6 }} />
      )}
      <text className={`glim-target-word${fresh ? " glim-target-word-fresh" : ""}`} y="3.4">
        {word}
      </text>
    </>
  );
}

/** A part that leaves the vault at `at` and reaches its place at `land`. */
function fromVault(x: number, y: number, at: number, land: number, turn = 0): CSSProperties {
  return {
    "--from-x": `${VAULT.x - x}px`,
    "--from-y": `${VAULT.y - y}px`,
    "--at": at,
    "--land": land,
    "--turn": `${turn}deg`,
  } as CSSProperties;
}

function span(at: number, land: number): CSSProperties {
  return { "--at": at, "--land": land } as CSSProperties;
}

const FILE_TURNS = [-16, -5, 5, 16];

export function TargetScene({
  where,
  playing,
  kept = false,
}: {
  where: RestoreWhere;
  /** Only the chosen target plays. The others hold their last frame. */
  playing: boolean;
  /** Replacing: the state of today is backed up before it goes. */
  kept?: boolean;
}) {
  const { t } = useT();
  const original = t("restoreWindow.original");
  let body: ReactNode;

  if (where === "beside" || where === "newDataset") {
    body = (
      <>
        <Part name="original" layer={2}>
          <g transform="translate(97 15)">
            <Box word={original} />
          </g>
        </Part>
        <Part name="copy" layer={3}>
          <g transform="translate(97 45)">
            <g className="glim-clock-show" style={{ "--at": 0.12 } as CSSProperties}>
              <g className="glim-clock-fly glim-clock-grow" style={fromVault(97, 45, 0.12, 0.5)}>
                <Box word={COPY_SUFFIX} fresh />
              </g>
            </g>
          </g>
        </Part>
      </>
    );
  } else if (where === "replace") {
    body = (
      <>
        <Part name="original" layer={2}>
          <g transform="translate(97 30)">
            <g className="glim-clock-fly glim-clock-fold" style={span(0.46, 0.56)}>
              <Box word={original} />
            </g>
            <g className="glim-clock-fly glim-clock-unfold" style={span(0.56, 0.66)}>
              <Box word={original} fresh />
            </g>
          </g>
        </Part>
        {kept && (
          <Part name="kept" layer={3}>
            <g transform={`translate(${VAULT.x} 26)`}>
              <g className="glim-clock-show" style={{ "--at": 0.06, "--until": 0.36 } as CSSProperties}>
                <circle
                  className="glim-target-dot glim-clock-fly"
                  r="4"
                  style={{ "--from-x": `${97 - VAULT.x - 41}px`, "--from-y": "4px", "--at": 0.06, "--land": 0.34 } as CSSProperties}
                />
              </g>
            </g>
            <g transform={`translate(${VAULT.x} ${VAULT.y})`}>
              <circle className="glim-scene-ring glim-clock-ring" r="23" style={span(0.34, 0.48)} />
            </g>
            <g transform={`translate(${VAULT.x + 19} 9)`} className="glim-clock-show" style={{ "--at": 0.35 } as CSSProperties}>
              <circle className="glim-target-kept" r="6" />
              <path className="glim-target-tick" d="M-2.8 .2l1.9 1.9 3.6-3.8" />
            </g>
          </Part>
        )}
      </>
    );
  } else if (where === "folder") {
    body = (
      <>
        <Part name="folder-back" layer={2}>
          <Kit name="folder" x={114} y={34} width={56} only={["folder-back"]} />
        </Part>
        <Part name="files" layer={3}>
          {FILE_TURNS.map((turn, k) => {
            const x = 102 + k * 8;
            const y = k % 3 ? 24 : 26;
            const at = 0.1 + k * 0.09;
            return (
              <g key={turn} transform={`translate(${x} ${y})`}>
                <g className="glim-clock-show" style={{ "--at": at } as CSSProperties}>
                  <g className="glim-clock-fly" style={fromVault(x, y, at, at + 0.28, turn)}>
                    <Kit name="sheet" x={0} y={0} width={13} />
                  </g>
                </g>
              </g>
            );
          })}
        </Part>
        <Part name="folder" layer={4}>
          <Kit name="folder" x={114} y={34} width={56} only={["folder-front"]} />
        </Part>
      </>
    );
  } else {
    // The archive and its zip fly out together, each from its own depth.
    body = (["zip-body", "zip-gold"] as const).map((piece, k) => (
      <Part key={piece} name={piece} layer={k + 2}>
        <g transform="translate(115 34)">
          <g className="glim-clock-show" style={{ "--at": 0.1 } as CSSProperties}>
            <g className="glim-clock-fly" style={fromVault(115, 34, 0.1, 0.55)}>
              <Kit name="zip" x={0} y={0} width={28} only={[piece]} />
            </g>
          </g>
        </g>
      </Part>
    ));
  }

  return (
    <svg
      viewBox="0 0 140 60"
      aria-hidden="true"
      data-testid={`target-scene-${where}`}
      className={`glim-pic ${ART} h-[60px] w-[140px] flex-none overflow-visible max-md:h-[52px] max-md:w-[120px] ${
        playing ? "glim-clock glim-clock-quick" : "opacity-45"
      }`}
    >
      <Part name="vault" layer={1}>
        <g className="glim-art-pop">
          <Kit name="vault" x={VAULT.x} y={VAULT.y} width={44} />
        </g>
      </Part>
      {body}
    </svg>
  );
}
