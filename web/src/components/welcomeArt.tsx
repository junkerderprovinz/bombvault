// The pictures of the first steps, one per step card, playing one scene in
// turn: each kind of thing to keep is switched on and flies off at once,
// across the cards, into the vault of the second card, whose door opens for
// them and shuts behind them, and the vault of the last card locks and says
// so. Each is drawn as the frame it rests on and set in motion by the
// stylesheet, so where motion is off the areas stand on and both vaults stand
// closed, the last one with its badge.
import type { CSSProperties, ReactNode } from "react";
import { hueVars } from "../lib/appearance";
import { ART, Glint, Kit, Part, TOP_LAYER, type KitName } from "./art";
import { IconCheck, IconFolder, IconLocal, IconNvme } from "./navGlyphs";

/** The three kinds of thing BombVault keeps, in a row across the first
 *  picture, each as tall as the others and centred on x, y in the pictures'
 *  own 240 by 140 units. The container shows its door end, so it stands as
 *  square as the VM's screen and the folder. Each switch sits under its
 *  thing. */
const ROW = [
  { kind: "containerend", x: 42, y: 70, width: 59 },
  { kind: "vm", x: 120, y: 70, width: 57 },
  { kind: "folder", x: 198, y: 70, width: 70 },
] as const satisfies readonly { kind: KitName; x: number; y: number; width: number }[];

const SWITCH_Y = 111;

/** Where each thing of the row sits and the vault's opening in the second
 *  picture, where the page sends the parcels from and to. */
export const TILE_AT = ROW.map(({ x, y }) => [x, y] as const);
export const VAULT_AT = [120, 79] as const;

const KINDS: KitName[] = ROW.map(({ kind }) => kind);

function Frame({ children }: { children: ReactNode }) {
  return (
    <svg viewBox="0 0 240 140" className={`glim-welcome-svg ${ART}`} aria-hidden="true">
      {children}
    </svg>
  );
}

// The vault of the kit, scaled so its door hangs from x 92.3 and its wheel
// turns about 120, 79.3, where the scene's keyframes expect them, its feet on
// the floor and its top clear of the badge above it.
const VAULT = { x: 120, y: 82.6, width: 76 } as const;

/** The door comes in with the vault and its wheel turns home once it has
 *  landed, ahead of whatever the scene does with it. */
function Door({ className, dial }: { className?: string; dial?: string }) {
  return (
    <Part name="door" layer={3}>
      <g className={className}>
        <Kit name="vault" {...VAULT} only={["vault-door", "vault-bolts"]} />
        <g className="glim-art-turn">
          <g className={dial}>
            <Kit name="vault" {...VAULT} only={["vault-wheel"]} />
          </g>
        </g>
      </g>
    </Part>
  );
}

function VaultGlints() {
  return (
    <Part name="glints" layer={TOP_LAYER}>
      <Glint x={168} y={40} size={11} />
      <Glint x={180} y={53} size={7} beat={1} />
    </Part>
  );
}

function Body() {
  return (
    <>
      <Part name="vault" layer={1}>
        <Kit name="vault" {...VAULT} only={["vault-body"]} />
      </Part>
      <Part name="well" layer={2}>
        <Kit name="vault" {...VAULT} only={["vault-hole"]} />
      </Part>
    </>
  );
}

/** AreasPicture is the first step: the three kinds in a row, each with a
 *  small switch under it that flips on in turn. */
export function AreasPicture() {
  return (
    <Frame>
      {ROW.map(({ kind, x, y, width }, i) => (
        <Part key={kind} name={`area-${i + 1}`} layer={i + 1}>
          <g className="glim-hue glim-pic" style={{ ...hueVars(i), "--turn": i } as CSSProperties}>
            <Kit name={kind} x={x} y={y} width={width} />
            <g transform={`translate(${x} ${SWITCH_Y}) scale(.8)`}>
              <g className="glim-art-pop">
                <rect className="glim-welcome-track" x="-13" y="-7" width="26" height="14" rx="7" />
                <circle className="glim-welcome-knob glim-welcome-switch" cx="6" cy="0" r="4.5" />
              </g>
            </g>
          </g>
        </Part>
      ))}
    </Frame>
  );
}

/** PlacePicture is the second step: the vault stands ready and opens its
 *  door when the parcels arrive. */
export function PlacePicture() {
  return (
    <Frame>
      <Body />
      <Door className="glim-welcome-opening" />
    </Frame>
  );
}

/** Where the confetti of the last card flies, around the seal. */
const CONFETTI = Array.from({ length: 16 }, (_, k) => {
  const dx = ((k * 37) % 150) - 75;
  return {
    "--peak-x": `${dx / 2}px`,
    "--peak-y": `${-18 - (k % 4) * 5}px`,
    "--fall-x": `${dx}px`,
    "--fall-y": `${24 + ((k * 53) % 60)}px`,
    "--spin": `${k % 2 ? 360 : -360}deg`,
  } as CSSProperties;
});

/** The badge that says the vault is backed up, nearest of all but the
 *  confetti. */
function Seal({ done }: { done: string }) {
  return (
    <Part name="seal" layer={4}>
      <circle className="glim-scene-ring glim-welcome-ring" cx="120" cy="18" r="16" />
      <g className="glim-welcome-seal">
        <g transform="translate(120 18)">
          <rect className="glim-step-badge-ground" x="-46" y="-13" width="92" height="26" rx="13" />
          <g transform="translate(-35 -6) scale(.75)" className="glim-step-badge-ink">
            <IconCheck />
          </g>
          <text className="glim-step-badge-text" x="7" y="4.5" textAnchor="middle">
            {done}
          </text>
        </g>
      </g>
    </Part>
  );
}

/** BackupPicture is the third step: the dial turns home to lock what flew in,
 *  and the seal pops with a badge that says it is backed up. */
export function BackupPicture({ done }: { done: string }) {
  return (
    <Frame>
      <Body />
      <Door dial="glim-welcome-dial" />
      <VaultGlints />
      <Seal done={done} />
      <Part name="confetti" layer={5}>
        <g transform="translate(120 18)">
          {CONFETTI.map((flight, k) => (
            <g key={k} className="glim-welcome-confetti" style={flight}>
              <rect className={`glim-step-confetti-${k % 4}`} x="-2" y="-3.5" width="4" height="7" rx="1" />
            </g>
          ))}
        </g>
      </Part>
    </Frame>
  );
}

/** One thing on its way from its tile in the first card into the open vault
 *  of the second. It lives above the cards, so it crosses their edges. */
export function Parcel({ turn, style }: { turn: number; style: CSSProperties }) {
  return (
    <div className="glim-hue glim-pic glim-welcome-parcel" style={{ ...hueVars(turn), "--turn": turn, ...style } as CSSProperties} aria-hidden="true">
      <svg viewBox="-12 -12 24 24" className="glim-art">
        <Kit name={KINDS[turn]!} x={0} y={0} width={22} />
      </svg>
    </div>
  );
}

/** Where a drive sits on the screen of the computer in the desktop app's
 *  welcome, and where the vault beside it opens, in the picture's own units. */
const SCREEN_AT = [0, 1, 2].map((i) => [85 + i * 35, 56] as const);
const DESK_VAULT_AT = [320, 79] as const;

/** What a computer keeps, by the glyph the app names it with elsewhere: its
 *  hard disk, a folder and its NVMe drive. */
const DRIVES = [
  ["hdd", <IconLocal key="hdd" />],
  ["folder", <IconFolder key="folder" />],
  ["nvme", <IconNvme key="nvme" />],
] as const;

/** A glyph's 16-unit box centred on x,y at the given size. */
function placed(x: number, y: number, size: number) {
  return `translate(${x} ${y}) scale(${size / 16}) translate(-8 -8)`;
}

/**
 * DeskWelcomePicture is the desktop app's welcome: this computer, its drives
 * on the screen, and the vault beside it. While the screen's bar fills, each
 * one hops across into the open vault, the door shuts behind them, the dial
 * locks and the seal says so. At rest, or with motion off, the drives stay on
 * the screen and the vault stands locked with its seal.
 */
export function DeskWelcomePicture({ done }: { done: string }) {
  const [toX, toY] = DESK_VAULT_AT;
  return (
    <svg viewBox="0 -24 440 174" className={`glim-welcome-svg ${ART}`} aria-hidden="true">
      <svg x="0" y="0" width="240" height="140" viewBox="0 0 240 140" overflow="visible">
        <Part name="computer" layer={1}>
          <Kit name="computer" x={120} y={80} width={132} />
        </Part>
        <Part name="drives" layer={2}>
          {DRIVES.map(([name, glyph], i) => {
            const [x, y] = SCREEN_AT[i]!;
            return (
              <g key={name} className="glim-hue glim-pic" style={hueVars(i) as CSSProperties}>
                <rect className="glim-welcome-tile" x={x - 14} y={y - 13} width="28" height="26" />
                <g data-screen-glyph={name} className="glim-start-glyph" transform={placed(x, y, 16)}>
                  {glyph}
                </g>
              </g>
            );
          })}
        </Part>
        <Part name="progress" layer={3}>
          <rect className="glim-start-track" x="70" y="80" width="100" height="6" />
          <rect className="glim-start-progress" x="70" y="80" width="100" height="6" />
        </Part>
      </svg>
      <svg x="200" y="0" width="240" height="140" viewBox="0 0 240 140" overflow="visible">
        <Body />
        <Door className="glim-welcome-opening" dial="glim-welcome-dial" />
        <VaultGlints />
        <Seal done={done} />
      </svg>
      <Part name="parcels" layer={5}>
        {DRIVES.map(([name, glyph], i) => {
          const [x, y] = SCREEN_AT[i]!;
          const flight = { ...hueVars(i), "--turn": i, "--fly-from-x": `${x - toX}px`, "--fly-from-y": `${y - toY}px` } as CSSProperties;
          return (
            <g key={name} transform={`translate(${toX} ${toY})`}>
              <g className="glim-hue glim-pic glim-start-parcel glim-start-glyph" style={flight}>
                <g transform={placed(0, 0, 18)}>{glyph}</g>
              </g>
            </g>
          );
        })}
      </Part>
    </svg>
  );
}
