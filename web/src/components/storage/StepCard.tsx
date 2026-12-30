import type { ReactNode } from "react";
import { InfoBubble } from "../InfoBubble";

/** StepCard is one step of the window that adds a storage location. */
export function StepCard({ title, tip, children }: { title: string; tip?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3 rounded-card bg-stone-surface2 p-4">
      <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-widest text-stone-textSub">
        <h3>{title}</h3>
        {tip && <InfoBubble tip={tip} />}
      </div>
      {children}
    </section>
  );
}
