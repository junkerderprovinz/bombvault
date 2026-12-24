// The pieces every settings card uses.

import { watchButtonRowFit } from "@glimstone/core";
import { Badge } from "../../components/Badge";
import { ConfirmToggle } from "../../components/ConfirmToggle";
import { InfoBubble } from "../../components/InfoBubble";
import { Toggle } from "../../components/Toggle";
import { hueVars } from "../../lib/appearance";
import { type CSSProperties, useId } from "react";
import { useNavigate } from "react-router-dom";

export type SaveState = "idle" | "saving" | "saved" | "error";

/** useOpenPasswordField opens the Security page, whose sign-in tile sets the
 *  password. The MCP and pairing cards send the operator there, because a key
 *  or a phrase made while the web interface has no password is handed to
 *  whoever can reach the page. */
export function useOpenPasswordField(): () => void {
  const navigate = useNavigate();
  return () => navigate("/settings/security");
}

/** hueCounter hands out palette positions in call order. A page makes one per
 *  render and calls it once for each card it draws, so the count starts at 0
 *  on every page and a hidden card leaves no gap. */
export function hueCounter(): () => number {
  let next = 0;
  return () => next++;
}

// Rows that follow each other in a card keep 12px of room above them, the
// rhythm of the storage cards' Rows.
const ROW_RULES =
  "[&>[data-search-row]:not(.glim-subcard)+[data-search-row]:not(.glim-subcard)]:-mt-1 [&>[data-search-row]:not(.glim-subcard)+[data-search-row]:not(.glim-subcard)]:pt-3";

export function Card({
  title,
  hint,
  children,
  hueIndex,
  nested,
  newId,
  foot,
}: {
  /** Without a title but with a hint the heading badge still renders, so the
   *  card keeps its hue notch. A card with neither renders no heading. */
  title?: string;
  /** One-line explanation of the whole card, shown as an (i) bubble beside
   *  the title (design-language.md rule 8). */
  hint?: string;
  children?: React.ReactNode;
  /** Rainbow position of the heading notch among the cards on the active
   *  tab. Call sites take it from their page's hueCounter(). */
  hueIndex?: number;
  /** Rendered inside another card that already provides the surface and the
   *  padding, as CloudCard and RcloneCard are in Recovery's step 3, so both
   *  are dropped and the content lines up with the parent's. pt-5 stays
   *  because the heading notch straddles the top edge and would otherwise
   *  sit on the first field. */
  nested?: boolean;
  /** The change in lib/whatsNew.ts the card is, which puts its dot on it. */
  newId?: string;
  /** The card's own buttons, in one row under its content, at the end. */
  foot?: React.ReactNode;
}) {
  return (
    // `relative` anchors the absolutely positioned heading badge; the hint
    // bubble rides inside the badge, on its solid fill, hence onAccent.
    // `glim-notch-card` is the hover zone the reactive rainbow mode keys on
    // in index.css. `.glim-hue` sets --accent and --focus-ring once for the
    // whole card, so no control inside has to repeat its card's hue.
    <div
      data-search-card={title}
      data-new={newId}
      className={`relative glim-notch-card flex flex-col gap-4 ${ROW_RULES} ${
        nested ? "pt-5" : "glim-card p-5"
      }${hueIndex !== undefined ? " glim-hue" : ""}`}
      style={hueIndex !== undefined ? (hueVars(hueIndex) as CSSProperties) : undefined}
    >
      {/* The h2 is for screen readers; what shows is the badge
          (design-language.md rule 11). */}
      {(title || hint) && (
        <h2 className="flex items-center">
          <Badge tone="heading" size="heading" wrap hueIndex={hueIndex}>
            {title}
            {hint && <InfoBubble tip={hint} onAccent />}
          </Badge>
        </h2>
      )}
      {children}
      {foot && <CardFoot>{foot}</CardFoot>}
    </div>
  );
}

/** CardFoot is the row of a card's own buttons, under its content at the end.
 *  Right after an empty state, glim-empty-foot centres it on a phone. mt-auto
 *  keeps it at the bottom of a card stretched to its grid row. */
export function CardFoot({ children, newId }: { children: React.ReactNode; newId?: string }) {
  return (
    <div ref={watchButtonRowFit} data-new={newId} className="glim-empty-foot mt-auto items-center gap-2">
      {children}
    </div>
  );
}

/** SubCard is GlimStone's titled group inside a card, so related rows stay in
 *  view instead of hiding behind a click. */
export function SubCard({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  const id = useId();
  return (
    <section data-search-row={title} className="glim-subcard glim-subcard--titled" aria-labelledby={id}>
      <div className="glim-subcard-head">
        <h3 className="glim-subcard-title">
          <span id={id}>{title}</span>
          {hint && <InfoBubble tip={hint} />}
        </h3>
      </div>
      {children}
    </section>
  );
}

export function ToggleRow({
  label,
  accessibleName,
  hint,
  checked,
  onChange,
  disabled,
  resting,
  refused,
  shakeNonce,
  pulseNonce,
  hueIndex,
  newId,
  asksOff,
}: {
  label: string;
  /** What a screen reader hears for the switch, when the visible label
   *  leans on a heading above it for the rest of its meaning. */
  accessibleName?: string;
  /** Optional (i) bubble beside the label, same contract as Card's hint. */
  hint?: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  /** Dims a switch that has no effect right now but keeps its state, and its
   *  click, for when it does. */
  resting?: boolean;
  /** Why the switch cannot be flipped right now; see Toggle. */
  refused?: string;
  /** Bump to replay the .glim-shake error animation once. It becomes part of
   *  the Toggle's key, so a new value remounts the switch and the animation
   *  restarts even when the same row fails twice in a row. */
  shakeNonce?: number;
  /** Bump to replay .glim-confirm, the success counterpart of shakeNonce. */
  pulseNonce?: number;
  /** Rainbow position of this row's switch, as its 0-based index among the
   *  ToggleRows rendered together in one group. Omit it only for a lone row
   *  with no siblings of its kind on screen. */
  hueIndex?: number;
  /** The change in lib/whatsNew.ts the row is, which puts its dot on it. */
  newId?: string;
  /** Makes switching off ask first, beside the switch; see ConfirmToggle. */
  asksOff?: { question: string; warning?: string };
}) {
  // No hooks: Settings.toggleRow.test.ts calls ToggleRow as a plain function,
  // outside a React renderer. hueVars is a plain function.
  //
  // The switch dims itself (Toggle.tsx), so only the label needs `dim`. A
  // plain <div> rather than <fieldset disabled>: around a single control a
  // fieldset only adds an unnamed group to the accessibility tree.
  const dim = disabled || resting ? "opacity-50" : "";
  const hueOn = hueIndex !== undefined;
  // shakeNonce and pulseNonce count independently, so the key combines both;
  // either alone would stop changing once the other one fired. It stays
  // undefined until one has fired, so a plain render remounts nothing.
  const feedbackKey = shakeNonce || pulseNonce ? `${shakeNonce ?? 0}:${pulseNonce ?? 0}` : undefined;
  const switchClass = `mt-0.5 ${resting ? "opacity-50" : ""} ${shakeNonce ? "glim-shake" : pulseNonce ? "glim-confirm" : ""}`;
  return (
    <div
      data-search-row={label}
      data-new={newId}
      className={`flex items-start justify-between gap-4 ${hueOn ? "glim-hue" : ""}`}
      style={hueOn ? (hueVars(hueIndex) as CSSProperties) : undefined}
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        {/* The dimming goes on the label, not on the span that holds the
            bubble: a child cannot be less transparent than its parent, and
            on a disabled row the bubble is what explains why. */}
        <span className="flex items-center gap-1.5 text-sm">
          <span className={`min-w-0 wrap-break-word text-stone-text ${dim}`}>{label}</span>
          {hint && <InfoBubble tip={hint} />}
        </span>
      </div>
      {asksOff ? (
        <ConfirmToggle
          key={feedbackKey}
          label={accessibleName ?? label}
          checked={checked}
          onChange={onChange}
          disabled={disabled}
          question={asksOff.question}
          warning={asksOff.warning}
          className={switchClass}
        />
      ) : (
        <Toggle
          key={feedbackKey}
          hideLabel
          label={accessibleName ?? label}
          checked={checked}
          onChange={onChange}
          disabled={disabled}
          refused={refused}
          className={switchClass}
        />
      )}
    </div>
  );
}
