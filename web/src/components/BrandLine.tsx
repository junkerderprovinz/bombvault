import type { CSSProperties, ReactNode } from "react";
import { isTileMark, type TileMark } from "@glimstone/core";
import { BrandMark } from "@glimstone/react/ReadmeButton";

/** BrandLine is the picked brand's mark and name in one line, above the fields
 *  of a picker window's form. A glyph of our own stands on a quiet tile. */
export function BrandLine({ mark, name, sub, end }: { mark: TileMark | ReactNode; name: string; sub?: string; end?: ReactNode }) {
  const box = "flex h-12 w-12 shrink-0 items-center justify-center rounded-control [&_svg]:h-7 [&_svg]:w-7";
  return (
    <div className="flex items-center gap-3">
      {isTileMark(mark) ? (
        <span
          aria-hidden="true"
          className={box}
          style={{ backgroundColor: mark.tile, color: mark.ink, "--mark-ink": mark.ink } as CSSProperties}
        >
          <BrandMark svg={mark.hover ?? mark.svg} />
        </span>
      ) : (
        <span aria-hidden="true" className={`${box} bg-stone-surface2 text-stone-textSub`}>
          {mark}
        </span>
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-sm font-semibold text-stone-text wrap-anywhere">{name}</span>
        {sub && <span className="text-xs text-stone-textMuted wrap-anywhere">{sub}</span>}
      </div>
      {end}
    </div>
  );
}
