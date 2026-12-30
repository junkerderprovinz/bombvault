import type { ReactNode } from "react";
import { InfoBubble } from "../InfoBubble";

/** StepSection is one step of a picker window's form: its title over its
 *  fields, with no card around it, since the window is the frame. */
export function StepSection({ title, tip, children }: { title: string; tip?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3">
      <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-widest text-stone-textSub">
        <h3>{title}</h3>
        {tip && <InfoBubble tip={tip} />}
      </div>
      {children}
    </section>
  );
}
