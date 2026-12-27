import type { ReactNode } from "react";
import { InfoBubble } from "./InfoBubble";

/** WindowLead is the head of a window that asks, as GlimStone draws it: the
 *  picture on its band, the question under it with its (i), and one quieter
 *  line. The window and the phone sheet share it. A picture that spells the
 *  title out (`named`) leaves the heading to screen readers and the (i) to the
 *  line. */
export function WindowLead({
  id,
  subId,
  picture,
  named,
  title,
  sub,
  hint,
}: {
  id: string;
  subId?: string;
  picture: ReactNode;
  named?: boolean;
  title: ReactNode;
  sub?: string;
  hint?: string;
}) {
  return (
    <>
      <div className="glim-window-picture" aria-hidden="true">
        {picture}
      </div>
      <div className="glim-window-ask">
        <div className="glim-window-question-row">
          <h2 id={id} className={`glim-window-question${named ? " glim-window-question--drawn" : ""}`}>
            {title}
          </h2>
          {hint && !named && <InfoBubble tip={hint} />}
        </div>
        {sub && (
          <p id={subId} className="glim-window-sub">
            {sub}
            {hint && named && (
              <span className="glim-window-sub-hint">
                <InfoBubble tip={hint} />
              </span>
            )}
          </p>
        )}
      </div>
    </>
  );
}
