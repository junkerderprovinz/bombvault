import type { ReactNode } from "react";
import { componentText } from "@glimstone/core";
import { Notice } from "@glimstone/react/Notice";
import { useDismissed } from "@glimstone/react/useDismissed";
import { useT } from "../lib/i18n";
import { Card } from "../pages/settings/shared";

/** AppImageCard stands in the Flatpak where the AppImage has a function the
 *  sandbox rules out. Dismissed, it stays away in this browser. */
export function AppImageCard({ dismissKey, title, hueIndex, children }: { dismissKey: string; title: string; hueIndex: number; children: ReactNode }) {
  const { lang } = useT();
  const [dismissed, setDismissed] = useDismissed(dismissKey);
  if (dismissed) return null;
  return (
    <Card title={title} hueIndex={hueIndex}>
      <Notice tone="neutral" onDismiss={() => setDismissed(true)} text={componentText(lang).notice}>
        {children}
      </Notice>
    </Card>
  );
}
