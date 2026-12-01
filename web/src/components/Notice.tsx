import type { ReactNode } from "react";
import { useT } from "../lib/i18n";
import { dismissNotice, useNoticeDismissed } from "../lib/notice";
import { IconClose } from "./navGlyphs";

/** Notice is a warning inside a card that somebody reads once and may then
 *  dismiss. Dismissed, it stays away in this browser under its key. */
export function Notice({ dismissKey, action, children }: { dismissKey: string; action?: ReactNode; children: ReactNode }) {
  const { t } = useT();
  const dismissed = useNoticeDismissed(dismissKey);
  if (dismissed) return null;
  return (
    <div role="note" className="flex items-start gap-2 rounded-card bg-statusWarnBgSoft px-3 py-2.5 text-sm leading-relaxed text-stone-text">
      <div className="flex min-w-0 flex-1 flex-col items-start gap-2">
        <p className="wrap-break-word">{children}</p>
        {action}
      </div>
      <button
        type="button"
        onClick={() => dismissNotice(dismissKey)}
        aria-label={t("common.close")}
        className="glim-btn-bare glim-notice-dismiss"
      >
        <IconClose />
      </button>
    </div>
  );
}
