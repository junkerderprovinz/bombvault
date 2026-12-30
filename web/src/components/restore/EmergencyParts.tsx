// What the steps of the emergency window are laid out with.
import type { ReactNode } from "react";
import { InfoBubble } from "../InfoBubble";

export const EMERGENCY_FIELD =
  "rounded-control bg-stone-surface2 px-3 py-2 text-start font-mono text-sm text-stone-text glim-field-focus";

export function Section({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-widest text-stone-textSub">
        <h3>{title}</h3>
        {hint && <InfoBubble tip={hint} />}
      </div>
      {children}
    </section>
  );
}

export function Note({ tone, children }: { tone: "ok" | "warn" | "fail" | "neutral"; children: ReactNode }) {
  const look = {
    ok: "bg-statusOkBg text-statusOk",
    warn: "bg-statusWarnBg text-statusWarn",
    fail: "bg-statusFailBgSoft text-statusFail",
    neutral: "bg-stone-surface2 text-stone-text",
  }[tone];
  return <div className={`rounded-card px-3 py-2.5 text-sm leading-relaxed wrap-break-word ${look}`}>{children}</div>;
}
