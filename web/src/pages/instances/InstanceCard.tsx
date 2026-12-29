import type { CSSProperties, ReactNode } from "react";
import { componentText } from "@glimstone/core";
import { InstanceCard as GlimInstanceCard, type InstanceCardProps, type InstanceFigure } from "@glimstone/react/InstanceCard";
import { InstanceGroup } from "@glimstone/react/InstanceGroup";

import { Badge } from "../../components/Badge";
import { InfoBubble } from "../../components/InfoBubble";
import type { DomainStatus } from "../../lib/api";
import { withinBase } from "../../lib/base";
import { useT, type TranslationKey } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useIsDesktop } from "../../lib/useMediaQuery";
import { protectionFigures } from "./instancesModel";

/** InstanceMark is the BombVault logo on the tile of a card or a row, in the one ink that reads on it. */
export function InstanceMark({ className = "" }: { className?: string }) {
  const maskImage = `url("${withinBase("/logo-mono.png")}")`;
  return (
    <span
      aria-hidden="true"
      className={`block h-(--instance-logo) w-(--instance-logo) bg-current forced-color-adjust-none ${className}`}
      style={{ maskImage, maskSize: "contain", maskPosition: "center", maskRepeat: "no-repeat" }}
    />
  );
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
  return <span className="flex [&>svg]:h-(--instance-logo) [&>svg]:w-(--instance-logo)">{children}</span>;
}

/** What each kind of card says it is, in the caption under its name. */
const CARD_KIND = {
  self: "nodes.kindServer",
  member: "nodes.kindServer",
  phone: "fleet.kindAndroid",
  zfs: "instances.kindZfs",
  node: "nodes.kindServer",
  shared: "shared.title",
} as const satisfies Record<string, TranslationKey>;

export type CardKind = keyof typeof CARD_KIND;

interface CardProps extends Pick<InstanceCardProps, "name" | "system" | "badges" | "facts" | "figures" | "problem" | "actions" | "onOpen" | "children"> {
  /** What the card stands for: "self", a member id, a ZFS server's id or a shared repository. */
  cardKey: string;
  kind: CardKind;
  /** What an instance says it is, in place of the kind's own word. */
  caption?: string;
  mark?: ReactNode;
  /** Rainbow position by place in the grid. */
  index: number;
  /** The pointer is on this instance in the net picture. */
  hot?: boolean;
  /** Marks the card as a way to a change. */
  "data-new-way"?: string;
  "data-new"?: string;
}

/** InstanceCard is one card of the instances grid. On a phone the whole card
 *  opens the instance where it has a page or a window to open. */
export function InstanceCard({ cardKey, kind, caption, system, mark, index, hot = false, children, ...card }: CardProps) {
  const { t, lang } = useT();
  const phone = !useIsDesktop();
  return (
    <GlimInstanceCard
      data-new="instances-full-names"
      {...card}
      data-instance={cardKey}
      data-net={cardKey}
      logo={
        <span data-new="instances-card-logo" className="flex">
          {mark ?? <InstanceMark />}
        </span>
      }
      eyebrow={caption || t(CARD_KIND[kind])}
      system={system}
      text={componentText(lang).instanceCard}
      lit={hot}
      opensWhole={phone}
      hueIndex={index}
      className="glim-stagger-row [&_.glim-instance-figures>div]:min-w-0 [&_dd]:wrap-anywhere"
      style={{ "--row-i": String(index) } as CSSProperties}
    >
      {children && <div className="@container flex min-w-0 flex-col gap-4">{children}</div>}
    </GlimInstanceCard>
  );
}

// Where the narrow grid has an odd number of columns, spans of two would leave a
// hole in every row, so the wide cards share the room evenly from 37rem on.
const WIDE_GRID =
  "auto-rows-auto grid-cols-[repeat(auto-fill,minmax(min(100%,37rem),1fr))] @min-[75rem]/instance-room:auto-rows-fr";

/** CardGrid holds the cards of a page, each for itself beside the sidebar and
 *  together on one card on a phone. Cards side by side share the height of the
 *  tallest, and in a single column each is as tall as what it holds. With
 *  several groups on the page `headed` shows the title over the cards, which
 *  beside the sidebar is otherwise there for a screen reader alone. The cards
 *  of instances hold the most and are `wide`: each takes two columns. */
export function CardGrid({
  title,
  hint,
  headed = false,
  wide = false,
  hueIndex,
  children,
}: {
  title: string;
  hint?: string;
  headed?: boolean;
  wide?: boolean;
  hueIndex: number;
  children: ReactNode;
}) {
  const desktop = useIsDesktop();
  if ((headed || wide) && desktop) {
    return (
      <section aria-label={title} className="flex min-w-0 flex-col gap-4">
        {headed ? (
          <div className="flex items-center gap-1.5">
            <h2 className="text-title font-semibold text-stone-text">{title}</h2>
            {hint && <InfoBubble tip={hint} />}
          </div>
        ) : (
          <h2 className="glim-sr-only">{title}</h2>
        )}
        <div className="glim-instance-room">
          <div className={`glim-instance-grid ${wide ? WIDE_GRID : ""}`}>{children}</div>
        </div>
      </section>
    );
  }
  return (
    <InstanceGroup title={title} hint={hint} hueIndex={hueIndex} sidebar={desktop}>
      {children}
    </InstanceGroup>
  );
}

/** useProtectionFigures gives an instance's sections protected, its anomalies
 *  and its newest backup, as the figures of its card. */
export function useProtectionFigures(domains: DomainStatus[], anomalies?: number): InstanceFigure[] {
  const { t } = useT();
  const { protectedCount, total, lastBackup } = protectionFigures(domains);
  const figures: InstanceFigure[] = [];
  if (total > 0) figures.push({ value: `${protectedCount} / ${total}`, label: t("fleet.protection.green") });
  if (anomalies !== undefined) figures.push({ value: String(anomalies), label: t("nav.anomalies") });
  if (lastBackup > 0) figures.push({ value: relativeTime(t, lastBackup), label: t("containers.lastBackup") });
  return figures;
}

/** Joins the facts of a line with the app's middle dot. */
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
