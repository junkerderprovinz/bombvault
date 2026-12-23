import type { CSSProperties, ReactNode } from "react";

import { Badge } from "../../components/Badge";
import type { DomainStatus } from "../../lib/api";
import { hueVars } from "../../lib/appearance";
import { withinBase } from "../../lib/base";
import { useT, type TranslationKey } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { protectionFigures } from "./instancesModel";

/** The box every card's mark fills, the logo or a glyph, so the marks of a
 *  grid stand the same size. A narrow card takes a smaller one. */
const MARK_BOX = "h-12 w-12 shrink-0 @max-[30rem]/card:h-10 @max-[30rem]/card:w-10";

/** The tile the mark stands on, the card's whole height at its start and
 *  filled with the card's accent. Contrast themes would drop the fill and the
 *  mark with it, so the tile keeps its own colours there. */
const TILE =
  "col-start-1 row-span-3 row-start-1 flex w-[5.5rem] items-center justify-center self-stretch bg-accent px-5 py-3 text-accentContrast forced-color-adjust-none @max-[30rem]/card:w-[4.5rem] @max-[30rem]/card:px-4";

/** InstanceMark is the BombVault logo on the start edge of a card, in the one ink that reads on the tile. */
export function InstanceMark() {
  const maskImage = `url("${withinBase("/logo-mono.png")}")`;
  return (
    <span aria-hidden="true" className={`block bg-current ${MARK_BOX}`} style={{ maskImage, maskSize: "contain", maskPosition: "center", maskRepeat: "no-repeat" }} />
  );
}

/** LogoMark is another app's logo in the same place, from the data URI its
 *  status carries. An image runs nothing that might hide in the SVG. */
export function LogoMark({ src }: { src: string }) {
  return <img src={src} alt="" aria-hidden="true" draggable={false} className={`block object-contain ${MARK_BOX}`} />;
}

/** LogoImage is the same logo inside a picture, in user units. */
export function LogoImage({ x, y, size }: { x: number; y: number; size: number }) {
  return <image href={withinBase("/logo.svg")} x={x.toFixed(1)} y={y.toFixed(1)} width={size} height={size} />;
}

/** The outline of a phone on a 16 unit grid, with its screen and button cut out. */
export const PHONE_PATH =
  "M5 .8h6a1.6 1.6 0 0 1 1.6 1.6v11.2a1.6 1.6 0 0 1-1.6 1.6H5a1.6 1.6 0 0 1-1.6-1.6V2.4A1.6 1.6 0 0 1 5 .8Zm.6 2.2v8.6h4.8V3Zm2.4 9.6a.8.8 0 1 0 0 1.6.8.8 0 0 0 0-1.6Z";

/** GlyphMark stands where the logo would for something that is no BombVault. */
export function GlyphMark({ children }: { children: ReactNode }) {
  return (
    <span className={`grid place-items-center [&>svg]:h-full [&>svg]:w-full ${MARK_BOX}`}>
      {children}
    </span>
  );
}

export function Figure({ value, label }: { value: ReactNode; label: string }) {
  return (
    <div className="flex min-w-0 flex-col">
      <b className="glim-num min-w-0 text-sm font-semibold text-stone-text">{value}</b>
      <span className="text-dense uppercase tracking-[.14em] text-stone-textMuted wrap-break-word">{label}</span>
    </div>
  );
}

/** What each kind of card says it is, in the caption under its name. */
const CARD_KIND = {
  self: "nodes.kindServer",
  member: "nodes.kindServer",
  phone: "fleet.kindAndroid",
  zfs: "instances.kindZfs",
  node: "nodes.kindServer",
  app: "instances.kindApp",
} as const satisfies Record<string, TranslationKey>;

export type CardKind = keyof typeof CARD_KIND;

/** InstanceCard is one tile of the instances grid, built as a connected
 *  service is: the mark on a tile at its start, and beside it the name with
 *  its badges, what kind it is, a line of facts and the figures, then what the
 *  instance does, and the actions at the foot. The grid gives cards side by
 *  side one height, so the actions sit on one line across a row. */
export function InstanceCard({
  cardKey,
  name,
  kind,
  caption,
  os,
  line,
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
  /** The system it runs on, such as Unraid 7.2 or Windows 11, after its kind. */
  os?: string;
  /** What the instance says about itself, as one line under its name in
   *  place of the kind and the system. */
  line?: string;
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
  return (
    <div
      data-instance={cardKey}
      data-net={cardKey}
      style={{ ...hueVars(index), "--row-i": String(index) } as CSSProperties}
      className={`@container/card relative grid h-full grid-cols-[auto_minmax(0,1fr)] grid-rows-[auto_auto_1fr] overflow-hidden glim-card glim-hue glim-stagger-row glim-net-entry${
        hot ? " glim-net-entry-hot" : ""
      }`}
    >
      <div data-new="instances-card-logo" className={TILE}>
        {mark ?? <InstanceMark />}
      </div>
      <div data-instance-text className="@container/text col-start-2 row-start-1 flex min-w-0 flex-col gap-4 p-5 md:p-7">
        <div className="flex flex-col gap-1">
          {/* The status stays in the top corner and moves under the name
              whole when both do not fit. The name is never cut short. */}
          <div data-new="instances-full-names" className="flex flex-wrap items-start gap-x-2.5 gap-y-1.5">
            <span className="min-w-0 flex-auto font-semibold text-stone-text wrap-anywhere">{name}</span>
            {badges && (
              <span className="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-1.5 whitespace-nowrap">{badges}</span>
            )}
          </div>
          {/* The system moves to a line of its own whole rather than break. */}
          {line ? (
            <span data-card-kind={kind} data-instance-about className="text-xs text-stone-textMuted wrap-anywhere">
              {line}
            </span>
          ) : (
            <span data-card-kind={kind} className="text-dense uppercase tracking-[.14em] text-stone-textMuted">
              {caption || t(CARD_KIND[kind])}
              {os && (
                <>
                  <Dot />
                  <span data-instance-os className="whitespace-nowrap">
                    <bdi>{os}</bdi>
                  </span>
                </>
              )}
            </span>
          )}
          {facts && <p className="text-xs text-stone-textMuted wrap-anywhere">{facts}</p>}
        </div>
        {/* One grid on every card, so the figures of cards side by side
            stand in the same columns. */}
        {figures && (
          <div className="grid grid-cols-2 items-start gap-x-6 gap-y-3 empty:hidden @min-[26rem]/text:grid-cols-[repeat(3,minmax(0,12rem))]">{figures}</div>
        )}
      </div>
      {children && <div className="@container col-start-2 row-start-2 flex min-w-0 flex-col gap-4 px-4 pb-4 md:px-5">{children}</div>}
      {actions && (
        <div className="col-start-2 row-start-3 flex flex-wrap items-center justify-end gap-2 self-end px-4 pb-4 md:px-5 md:pb-5">{actions}</div>
      )}
    </div>
  );
}

/** ProtectionFigures are an instance's sections protected, its anomalies and
 *  its newest backup, the figures under a card's name. */
export function ProtectionFigures({ domains, anomalies }: { domains: DomainStatus[]; anomalies?: number }) {
  const { t } = useT();
  const { protectedCount, total, lastBackup } = protectionFigures(domains);
  return (
    <>
      {total > 0 && <Figure value={`${protectedCount} / ${total}`} label={t("fleet.protection.green")} />}
      {anomalies !== undefined && <Figure value={anomalies} label={t("nav.anomalies")} />}
      {lastBackup > 0 && <Figure value={relativeTime(t, lastBackup)} label={t("containers.lastBackup")} />}
    </>
  );
}

/** Joins the facts of a card's second line with the app's middle dot. */
export function Facts({ items }: { items: ReactNode[] }) {
  const shown = items.filter(Boolean);
  return (
    <>
      {shown.map((fact, i) => (
        <span key={i}>
          {i > 0 && <Dot />}
          {fact}
        </span>
      ))}
    </>
  );
}

/** Dot separates two parts of a line and stays at the end of the first
 *  when the line wraps, so no line starts with it. */
function Dot() {
  return (
    <>
      <span className="whitespace-nowrap"> ·</span>{" "}
    </>
  );
}

/** ThisInstanceBadge marks the card of the instance the page belongs to,
 *  where the other cards say whether they are connected. */
export function ThisInstanceBadge() {
  const { t } = useT();
  return (
    <Badge tone="neutral" size="large">
      {t("instances.thisInstance")}
    </Badge>
  );
}
