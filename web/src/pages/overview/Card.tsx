import type { CSSProperties } from "react";
import { hueVars } from "../../lib/appearance";
import { Badge } from "../../components/Badge";
import { InfoBubble } from "../../components/InfoBubble";
import { CardFoot } from "../settings/shared";

export function Card({
  id,
  title,
  hint,
  children,
  hueIndex,
  foot,
}: {
  /** An anchor other parts of the page can lead to. */
  id?: string;
  title: string;
  /** One-line explanation of the whole card, shown as an (i) bubble beside
   *  the title, as on the Settings cards. */
  hint?: string;
  children: React.ReactNode;
  /** Rainbow position of the heading notch, handed out by the page in the
   *  order the cards are rendered. Omit it for a card that stands alone. */
  hueIndex?: number;
  /** Buttons that act on the whole card, set in its CardFoot. */
  foot?: React.ReactNode;
}) {
  return (
    // The heading badge straddles the card's top edge, and the surface box
    // below clips its overflow (a progress bar's square ends have to follow
    // the rounded corners). So the badge is positioned against this unpadded
    // outer div, and insetStart restates the surface box's p-5 for it.
    // glim-notch-card lets a hover anywhere on the card reveal the heading's
    // hue in reactive mode, and glim-hue hands the same hue to the controls
    // inside. Both boxes grow, so the cards of one grid row end level.
    <div
      id={id}
      className={`relative flex min-h-0 min-w-0 flex-1 flex-col glim-notch-card${hueIndex !== undefined ? " glim-hue" : ""}`}
      style={hueIndex !== undefined ? (hueVars(hueIndex) as CSSProperties) : undefined}
    >
      <div className="flex items-center">
        <Badge as="div" tone="heading" size="heading" wrap hueIndex={hueIndex} insetStart={5}>
          <h2>{title}</h2>
          {hint && <InfoBubble tip={hint} onAccent />}
        </Badge>
      </div>
      {/* In a grid cell with a height of its own the box scrolls. The badge
          sits above the box's edge and would be cut off if the card scrolled
          as a whole. */}
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-hidden glim-card p-5 [[data-sized]_&]:overflow-y-auto">
        {children}
        {foot && <CardFoot>{foot}</CardFoot>}
      </div>
    </div>
  );
}
