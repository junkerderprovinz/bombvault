// The two pictures on a storage location's page that explain what a setting
// does: a copy that only carries the new packs across, and a delete that the
// lock refuses. Each is drawn as its last frame and set in motion by the
// stylesheet, so it stands still wherever motion is off.
import type { CSSProperties, ReactNode } from "react";
import type { StorageLocation } from "../../lib/api";
import { ART, Crate, Kit, Panel, Part } from "../art";
import { Badge } from "../Badge";
import { useT } from "../../lib/i18n";
import { ProviderMark } from "../destinations/providers";
import { brandOf, brandStyle } from "./brand";
import { LocationMark } from "./LocationMark";

type Marked = Pick<StorageLocation, "provider" | "kind" | "name">;

function Head({ x, width, place }: { x: number; width: number; place: Marked }) {
  return (
    <foreignObject x={x} y="0" width={width} height="26">
      <div className="flex h-full min-w-0 items-center justify-center gap-2 text-dense font-semibold text-stone-text">
        <LocationMark location={place} size="scene" />
        <span className="truncate">{place.name}</span>
      </div>
    </foreignObject>
  );
}

/** The cloud a place lies in, centred on x, y: in its provider's colour with
 *  the provider's logo on it where the provider has a brand. */
function PlaceCloud({ place, x, y, width }: { place: Marked; x: number; y: number; width: number }) {
  const brand = brandOf(place);
  if (!brand) return <Kit name="cloud" x={x} y={y} width={width} />;
  const size = width * 0.3;
  return (
    <g className="glim-art-brand" style={brandStyle(brand)}>
      <Kit name="cloud" x={x} y={y} width={width} only={["cloud-body"]} />
      <foreignObject x={x - size / 2} y={y + width * 0.08 - size / 2} width={size} height={size}>
        <span className="glim-scene-brand">
          <ProviderMark id={place.provider} />
        </span>
      </foreignObject>
    </g>
  );
}

function Pack({ kind, size = 16 }: { kind: "old" | "new" | "slot"; size?: number }) {
  const box = { x: -size / 2, y: -size / 2, width: size, height: size, rx: size / 4 };
  if (kind === "slot") return <rect className="glim-scene-pack glim-scene-pack-slot" data-pack="slot" {...box} />;
  return (
    <g data-pack={kind}>
      <Crate tone={kind === "new" ? "accent" : "stone"} x={0} y={0} size={size * 0.86} />
    </g>
  );
}

function At({ x, y, children }: { x: number; y: number; children: ReactNode }) {
  return <g transform={`translate(${x} ${y})`}>{children}</g>;
}

const PACKS = Array.from({ length: 15 }, (_, k) => k);
// The packs the last backup added, one in each row.
const FRESH = [3, 7, 11];
const SOURCE_X = 62;
const TARGET_X = 274;

function packAt(box: number, k: number): [number, number] {
  return [box + 18 + (k % 5) * 22, 48 + Math.floor(k / 5) * 22];
}

/**
 * CopyScene shows why a copy is quick after the first one: the packs already
 * at the storage location stay where they are and only the new ones travel.
 */
export function CopyScene({ target }: { target: Marked }) {
  const { t } = useT();
  const source: Marked = { provider: "", kind: "local", name: t("source.local") };
  return (
    <div className="glim-pic glim-scene flex flex-col items-center gap-2">
      <svg viewBox="0 0 486 118" role="img" aria-label={t("storage.copy.sceneAlt")} className={`w-full max-w-[592px] ${ART}`}>
        <Part name="places" layer={1}>
          <Panel x={SOURCE_X} y={30} width={124} height={80} />
          <Panel x={TARGET_X} y={30} width={124} height={80} />
          <Kit name="server" x={SOURCE_X - 30} y={76} width={44} />
          <PlaceCloud place={target} x={TARGET_X + 167} y={84.4} width={70} />
        </Part>
        <Part name="names" layer={2}>
          <Head x={SOURCE_X} width={124} place={source} />
          <Head x={TARGET_X} width={124} place={target} />
        </Part>
        <Part name="way" layer={2}>
          <path className="glim-scene-flow" d="M196 70H264" />
          <g className="glim-art-pop">
            <path className="glim-scene-arrow" d="M259 64l7 6-7 6" />
          </g>
        </Part>
        <Part name="packs" layer={3}>
          {PACKS.map((k) => {
            const [x, y] = packAt(SOURCE_X, k);
            return (
              <At key={k} x={x} y={y}>
                <Pack kind={FRESH.includes(k) ? "new" : "old"} />
              </At>
            );
          })}
        </Part>
        <Part name="copied" layer={4}>
          {PACKS.map((k) => {
            const [x, y] = packAt(TARGET_X, k);
            const turn = FRESH.indexOf(k);
            if (turn < 0) {
              return (
                <At key={k} x={x} y={y}>
                  <Pack kind="old" />
                </At>
              );
            }
            const flight = {
              "--parcel-from": `${SOURCE_X - TARGET_X}px`,
              "--parcel-turn": turn,
              "--parcel-hop": 1 + turn * 0.35,
            } as CSSProperties;
            return (
              <At key={k} x={x} y={y}>
                <Pack kind="slot" />
                <g style={flight}>
                  <g className="glim-parcel-fly">
                    <g className="glim-parcel-hop">
                      <Pack kind="new" />
                    </g>
                  </g>
                  <circle className="glim-scene-ring glim-parcel-ring" r="8" />
                </g>
              </At>
            );
          })}
        </Part>
      </svg>
      <div className="flex flex-col items-center gap-1.5 text-center">
        <b className="text-sm font-semibold text-stone-text">{t("storage.copy.sceneLine")}</b>
        <span className="flex flex-wrap justify-center gap-x-4 gap-y-1 text-xs text-stone-textMuted">
          <span className="inline-flex items-center gap-1.5">
            <i className="h-2.5 w-2.5 rounded-[calc(var(--radius-control)/4)] bg-stone-textMuted opacity-50" />
            {t("storage.copy.keyThere")}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <i className="h-2.5 w-2.5 rounded-[calc(var(--radius-control)/4)] bg-(--pic)" />
            {t("storage.copy.keyNew")}
          </span>
        </span>
      </div>
    </div>
  );
}

const SLOT_Y = 58;
// The pack the pointer goes for.
const HIT = 2;

function slotX(k: number): number {
  return 86 + k * 32;
}

/**
 * LockScene plays a delete against this location's own setting: with delete
 * protection it bounces off and the backup stays, without it the backup is
 * gone.
 */
export function LockScene({ place, locked }: { place: Marked; locked: boolean }) {
  const { t } = useT();
  const hit: [number, number] = [slotX(HIT) + 4, SLOT_Y + 4];
  // Where the pointer ends up: backed off from a locked pack, still on the
  // slot of a deleted one.
  const rest: [number, number] = locked ? [180, 74] : hit;
  const hand = {
    "--hand-from-x": `${236 - rest[0]}px`,
    "--hand-from-y": `${104 - rest[1]}px`,
    "--hand-hit-x": `${hit[0] - rest[0]}px`,
    "--hand-hit-y": `${hit[1] - rest[1]}px`,
  } as CSSProperties;
  return (
    <div className="glim-pic glim-scene flex flex-col items-center gap-2">
      <svg
        viewBox="-4 0 260 104"
        role="img"
        aria-label={t(locked ? "storage.lock.sceneRefused" : "storage.lock.sceneDeleted")}
        className={`w-full max-w-[528px] ${ART}`}
      >
        <Part name="place" layer={1}>
          <Panel x={62} y={30} width={176} height={56} />
          <PlaceCloud place={place} x={28} y={66} width={56} />
          <Head x={62} width={176} place={place} />
        </Part>
        <Part name="packs" layer={2}>
          {[0, 1, 3, 4].map((k) => (
            <At key={k} x={slotX(k)} y={SLOT_Y}>
              <Pack kind="old" size={22} />
            </At>
          ))}
        </Part>
        <Part name="backup" layer={3}>
          <At x={slotX(HIT)} y={SLOT_Y}>
            <g className="glim-art-pop">
              {locked ? (
                <g className="glim-lock-shake">
                  <Pack kind="old" size={22} />
                  <g className="glim-lock-badge">
                    <g className="glim-lock-badge-pop">
                      <g data-lock="held">
                        <Kit name="padlock" x={0} y={-2} width={15} />
                      </g>
                    </g>
                  </g>
                  <circle className="glim-scene-ring glim-lock-ring" r="9" />
                </g>
              ) : (
                <>
                  <Pack kind="slot" size={22} />
                  <g className="glim-lock-gone">
                    <Pack kind="old" size={22} />
                  </g>
                  <circle className="glim-scene-ring glim-scene-ring-gone glim-lock-ring" r="9" />
                </>
              )}
            </g>
          </At>
        </Part>
        <Part name="pointer" layer={5}>
          <At x={rest[0]} y={rest[1]}>
            <g className="glim-lock-hand" style={hand}>
              <g className="glim-lock-press">
                <Kit name="pointer" x={5} y={9} width={13} />
                <Kit name="bin" x={18} y={22} width={18} />
              </g>
            </g>
          </At>
        </Part>
      </svg>
      <div className="flex flex-wrap items-center justify-center gap-2 text-center text-sm text-stone-textSub">
        <Badge tone={locked ? "ok" : "warn"}>{t(locked ? "storage.lock.refused" : "storage.lock.deleted")}</Badge>
        <span>{t(locked ? "storage.lock.stays" : "storage.lock.gone")}</span>
      </div>
    </div>
  );
}
