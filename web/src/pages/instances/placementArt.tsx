// The pictures in the choices of where a node's backups go: a backup leaves
// the node and lands where the choice sends it. Each is drawn as the frame it
// rests on and set in motion by the stylesheet while its choice is taken, so
// it stands still wherever motion is off. They draw with the theme's own
// tokens, like the storage location pictures whose parcel they borrow.
import type { CSSProperties, ReactNode } from "react";
import type { NodePlaceKind } from "../../lib/api";
import { ART, Kit, Lit, Part } from "../../components/art";

const NODE_X = 16;
const TARGET_X = 92;
const MID_Y = 20;

function At({ x, y, className, children }: { x: number; y: number; className?: string; children: ReactNode }) {
  return (
    <g transform={`translate(${x} ${y})`} className={className}>
      {children}
    </g>
  );
}

function Pack() {
  return <Lit tone="accent" shape={{ x: -4.5, y: -4.5, width: 9, height: 9, rx: 2.25 }} />;
}

/** A round mark on a corner of what it belongs to. */
function Corner({ x, children }: { x: number; children: ReactNode }) {
  return <At x={x + 11} y={MID_Y + 10}>{children}</At>;
}

const PICTURE = "glim-pic glim-scene glim-place block w-28 sm:w-36";

const FLIGHT = { "--parcel-from": `${NODE_X - TARGET_X}px`, "--parcel-hop": 0.35 } as CSSProperties;

/**
 * PlacementPicture shows where a node's backups go: into this instance's
 * receiving server, which keeps what arrives under lock; to a storage
 * location the node signs in to with a key of its own; or to this instance as
 * a copy it fetches, while the node keeps the backup.
 */
export function PlacementPicture({ kind, on }: { kind: NodePlaceKind; on: boolean }) {
  return (
    <span data-placement-picture={kind} className={on ? `${PICTURE} glim-place-on` : PICTURE}>
      <svg viewBox="0 0 112 40" aria-hidden="true" className={ART}>
        <Part name="way" layer={1}>
          <path className="glim-scene-flow" d={`M34 ${MID_Y}H70`} />
          <path className="glim-scene-arrow" d={`M67 ${MID_Y - 4}l4 4-4 4`} />
        </Part>
        {/* The parcel travels under both ends, so it leaves from inside the
            node and goes into where it lands. */}
        <Part name="parcel" layer={4}>
          <At x={TARGET_X} y={MID_Y}>
            <g style={FLIGHT}>
              <g className="glim-parcel-fly">
                <g className="glim-parcel-hop">
                  <Pack />
                </g>
              </g>
            </g>
          </At>
          <At x={52} y={MID_Y} className="glim-place-parked">
            <Pack />
          </At>
        </Part>
        <Part name="node" layer={2}>
          <Kit name="server" x={NODE_X} y={MID_Y} width={24} />
        </Part>
        <Part name="target" layer={3}>
          {kind === "location" ? <Kit name="cylinder" x={TARGET_X} y={MID_Y} width={24} /> : <Kit name="vault" x={TARGET_X} y={MID_Y} width={26} />}
          <At x={TARGET_X} y={MID_Y}>
            <circle className="glim-scene-ring glim-parcel-ring" r="8" />
          </At>
        </Part>
        <Part name="mark" layer={5}>
          <g className="glim-art-pop">
            {kind === "receiver" && (
              <Corner x={TARGET_X}>
                <Kit name="padlock" x={0} y={0} width={12} />
              </Corner>
            )}
            {kind === "location" && (
              <Corner x={NODE_X}>
                <Kit name="key" x={0} y={0} width={15} />
              </Corner>
            )}
            {kind === "node" && (
              <At x={NODE_X + 11} y={MID_Y + 10}>
                <Pack />
              </At>
            )}
          </g>
        </Part>
      </svg>
    </span>
  );
}
