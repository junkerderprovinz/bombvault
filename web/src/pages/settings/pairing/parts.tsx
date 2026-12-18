// The small pieces the pairing cards share, drawn as BombVault's settings rows.
import type { ReactNode } from "react";
import { clock } from "./pairStage";

/** A list of rows with a hairline between them. */
export function Rows({ children, label }: { children: ReactNode; label?: string }) {
  return (
    <ul aria-label={label} className="flex flex-col divide-y divide-stone-border/60">
      {children}
    </ul>
  );
}

/** One instance of the group: a glyph, its name with a line under it, and what to say or do about it at the end. */
export function Row({ glyph, name, note, children }: { glyph: ReactNode; name: string; note?: string; children?: ReactNode }) {
  return (
    <li data-instance-row className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3 first:pt-0 last:pb-0">
      <div className={`flex min-w-0 flex-col gap-0.5 ${note ? "flex-1 basis-56" : ""}`}>
        <span className="flex items-center gap-1.5 text-body text-stone-text">
          <span className="inline-flex flex-none text-accentText [&_svg]:h-4.5 [&_svg]:w-4.5">{glyph}</span>
          <span className="min-w-0 [overflow-wrap:anywhere]">{name}</span>
        </span>
        {note && <span className="text-xs text-stone-textMuted [overflow-wrap:anywhere]">{note}</span>}
      </div>
      {children && <div className="flex min-w-0 max-w-full flex-wrap items-center justify-end gap-2">{children}</div>}
    </li>
  );
}

/** A quiet word beside a name, such as what kind of instance it is. */
export function Mark({ children }: { children: ReactNode }) {
  return <span className="text-xs text-stone-textSub">{children}</span>;
}

/** A line under the group that says it is still waiting, with three breathing dots. */
export function WaitRow({ text, seconds }: { text: string; seconds?: number }) {
  return (
    <div data-testid="wait-row" className="flex items-center gap-3 border-t border-stone-border/60 pt-3 text-stone-textSub">
      <span className="flex shrink-0 gap-1" aria-hidden="true">
        {[0, 1, 2].map((i) => (
          <span key={i} className="glim-wait-dot h-1.5 w-1.5 rounded-full bg-accentText" style={{ animationDelay: `${i * 200}ms` }} />
        ))}
      </span>
      <span className="text-sm">{text}</span>
      {seconds !== undefined && <span className="ms-auto text-xs tabular-nums text-stone-textMuted">{clock(seconds)}</span>}
    </div>
  );
}
