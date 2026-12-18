import type { ReactNode } from "react";

// Stands in for GlimStone's SpaceMeter.

/** SpaceMeter is how full a place is: a bar that turns warm from three
 *  quarters and red from nine tenths, with what is used and what is free under
 *  it. */
export function SpaceMeter({
  share,
  label,
  usedText,
  freeText,
  info,
}: {
  /** The used part of the whole, from 0 to 1. */
  share: number;
  label: string;
  usedText: string;
  freeText: string;
  /** Sits after the free room, such as an (i) with the forecast. */
  info?: ReactNode;
}) {
  const percent = Math.round(share * 100);
  const tone = share >= 0.9 ? "bg-statusFailSolid" : share >= 0.75 ? "bg-statusWarnSolid" : "bg-accent";
  return (
    <span className="flex w-full max-w-[26rem] flex-col gap-1.5">
      <span
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="block h-2 w-full overflow-hidden rounded-full bg-[color-mix(in_srgb,var(--stone-text-muted)_18%,transparent)]"
      >
        <span className={`glim-slosh-edge block h-full rounded-full ${tone}`} style={{ width: `${Math.max(percent, 2)}%` }}>
          <span className="glim-slosh-pop-bar" />
          <span className="glim-slosh-pop-bar" />
        </span>
      </span>
      <span className="glim-num flex items-center justify-between gap-4 text-meta tabular-nums text-stone-textSub">
        <span>{usedText}</span>
        <span className="flex items-center gap-1.5">
          {freeText}
          {info}
        </span>
      </span>
    </span>
  );
}
