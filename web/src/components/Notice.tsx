import type { ReactNode } from "react";
import { componentText } from "@glimstone/core";
import { Notice as GlimNotice } from "@glimstone/react/Notice";
import { useDismissed } from "@glimstone/react/useDismissed";
import { useT } from "../lib/i18n";

/** Notice is a warning inside a card that somebody reads once and may then
 *  dismiss. Dismissed, it stays away in this browser under its key. */
export function Notice({ dismissKey, action, children }: { dismissKey: string; action?: ReactNode; children: ReactNode }) {
  const { lang } = useT();
  const [dismissed, setDismissed] = useDismissed(dismissKey);
  if (dismissed) return null;
  return (
    <GlimNotice tone="warn" action={action} onDismiss={() => setDismissed(true)} text={componentText(lang).notice}>
      {children}
    </GlimNotice>
  );
}
