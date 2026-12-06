import type { CSSProperties, ReactNode } from "react";

import { hueVars } from "../../lib/appearance";
import { withinBase } from "../../lib/base";
import { useT, type TranslationKey } from "../../lib/i18n";

/** The box every card's mark fills, the logo or a glyph, so the marks of a
 *  grid stand the same size. */
const MARK_BOX = "h-20 w-20 shrink-0 md:h-[104px] md:w-[104px]";

/** InstanceMark is the BombVault logo on the start edge of a card, as in the sidebar. */
export function InstanceMark() {
  return <img src={withinBase("/logo.svg")} alt="" aria-hidden="true" draggable={false} className={`block object-contain ${MARK_BOX}`} />;
}

/** LogoMark is another app's logo in the same place, from the data URI its
 *  status carries. An image runs nothing that might hide in the SVG. */
export function LogoMark({ src }: { src: string }) {
  return <img src={src} alt="" aria-hidden="true" draggable={false} className={`block object-contain ${MARK_BOX}`} />;
}

/** LogoImage is the same logo inside a picture, in user units. */
export function LogoImage({ x, y, size }: { x: number; y: number; size: number }) {
  return <image href={withinBase("/logo.svg")} x={x.toFixed(1)} y={y.toFixed(1)} width={size} height={size} className="glim-logo-image" />;
}

/** The outline of a phone on a 16 unit grid, with its screen and button cut out. */
export const PHONE_PATH =
  "M5 .8h6a1.6 1.6 0 0 1 1.6 1.6v11.2a1.6 1.6 0 0 1-1.6 1.6H5a1.6 1.6 0 0 1-1.6-1.6V2.4A1.6 1.6 0 0 1 5 .8Zm.6 2.2v8.6h4.8V3Zm2.4 9.6a.8.8 0 1 0 0 1.6.8.8 0 0 0 0-1.6Z";

/** DeviceMark is the logo of BombVault on a computer, with the kind of
 *  computer in a round badge at its lower end corner, as the net picture
 *  marks what an instance is. */
export function DeviceMark({ children }: { children: ReactNode }) {
  return (
    <span className={`relative block ${MARK_BOX}`}>
      <InstanceMark />
      <span className="absolute start-[63%] top-[63%] grid h-[38%] w-[38%] place-items-center rounded-full bg-accent text-accentContrast ring-[3px] ring-stone-surface [&>svg]:h-[54%] [&>svg]:w-[54%]">
        {children}
      </span>
    </span>
  );
}

/** GlyphMark stands where the logo would for something that is no BombVault:
 *  a glyph on the card's accent. */
export function GlyphMark({ children }: { children: ReactNode }) {
  return (
    <span className={`grid place-items-center rounded-card bg-accent text-accentContrast [&>svg]:h-[42%] [&>svg]:w-[42%] ${MARK_BOX}`}>
      {children}
    </span>
  );
}

export function Figure({ value, label }: { value: ReactNode; label: string }) {
  return (
    <div className="flex flex-col">
      <b className="glim-num text-sm font-semibold text-stone-text">{value}</b>
      <span className="text-dense uppercase tracking-[.14em] text-stone-textMuted">{label}</span>
    </div>
  );
}

/** What each kind of card says it is, in the caption under its name. */
const CARD_KIND = {
  self: "instances.thisInstance",
  member: "instances.kindMember",
  phone: "fleet.kindAndroid",
  zfs: "instances.kindZfs",
  node: "nodes.kind",
  app: "instances.kindApp",
} as const satisfies Record<string, TranslationKey>;

export type CardKind = keyof typeof CARD_KIND;

/** InstanceCard is one tile of the instances grid: the mark beside the name
 *  with its badges, what kind it is, a line of facts and the figures, then
 *  what the instance does, and the actions along the foot. The grid gives
 *  cards side by side one height, so the actions sit on one line across a row.
 *  A card with nothing under its text keeps the actions beside the mark, so it
 *  stays as tall as the mark. */
export function InstanceCard({
  cardKey,
  name,
  kind,
  caption,
  os,
  mark,
  badges,
  facts,
  figures,
  children,
  actions,
  index,
  hot = false,
}: {
  /** What the card stands for: "self", a member id or a ZFS server's id. */
  cardKey: string;
  name: string;
  kind: CardKind;
  /** What another app says it is, in place of the kind's own word. */
  caption?: string;
  /** The system it runs on, such as Unraid 7.2 or Windows 11, after its name. */
  os?: string;
  mark?: ReactNode;
  badges?: ReactNode;
  facts?: ReactNode;
  figures?: ReactNode;
  children?: ReactNode;
  actions?: ReactNode;
  /** Rainbow position by place in the grid. */
  index: number;
  /** The pointer is on this instance in the net picture. */
  hot?: boolean;
}) {
  const { t } = useT();
  const footBeside = !children && !figures;
  const foot = (className: string) => actions && <div className={`flex flex-wrap items-center justify-end gap-2 ${className}`}>{actions}</div>;
  return (
    <div
      data-instance={cardKey}
      data-net={cardKey}
      style={{ ...hueVars(index), "--row-i": String(index) } as CSSProperties}
      className={`relative flex h-full flex-col overflow-hidden glim-card glim-hue glim-stagger-row glim-net-entry${
        hot ? " glim-net-entry-hot" : ""
      }`}
    >
      <div className="flex items-start">
        {/* Level with the name rather than centred, so the mark stands in one
            place on every card whatever the card holds. Its padding below
            matches the text's, so a card without figures keeps the same room
            above what follows. */}
        <div data-new="instances-card-logo" className="flex shrink-0 ps-4 py-5 md:py-7">
          {mark ?? <InstanceMark />}
        </div>
        <div data-instance-text className="flex min-w-0 flex-1 flex-col gap-4 p-5 md:p-7">
          <div className="flex flex-col gap-1">
            {/* The name is never cut short: the badges move under it when the
                two do not fit one line, and the system moves under the name
                whole rather than break. */}
            <div data-new="instances-full-names" className="flex flex-wrap items-start gap-x-2.5 gap-y-1.5">
              <span className="min-w-0 max-w-full font-semibold text-stone-text wrap-anywhere">
                <span>{name}</span>
                {os && (
                  <>
                    {" "}
                    <span data-instance-os className="whitespace-nowrap font-normal text-stone-textMuted">
                      · <bdi>{os}</bdi>
                    </span>
                  </>
                )}
              </span>
              {badges && <span className="ms-auto flex flex-wrap items-center gap-2">{badges}</span>}
            </div>
            <span data-card-kind={kind} className="text-dense uppercase tracking-[.14em] text-stone-textMuted">
              {caption || t(CARD_KIND[kind])}
            </span>
            {facts && <p className="text-xs text-stone-textMuted wrap-anywhere">{facts}</p>}
          </div>
          {figures && <div className="flex flex-wrap items-baseline gap-x-7 gap-y-3 empty:hidden">{figures}</div>}
          {footBeside && foot("")}
        </div>
      </div>
      {children && <div className="@container flex flex-col gap-4 px-4 pb-4 md:px-5">{children}</div>}
      {!footBeside && foot("mt-auto px-4 pb-4 md:px-5 md:pb-5")}
    </div>
  );
}

/** Joins the facts of a card's second line with the app's middle dot. */
export function Facts({ items }: { items: ReactNode[] }) {
  const shown = items.filter(Boolean);
  return (
    <>
      {shown.map((fact, i) => (
        <span key={i}>
          {i > 0 && " · "}
          {fact}
        </span>
      ))}
    </>
  );
}
