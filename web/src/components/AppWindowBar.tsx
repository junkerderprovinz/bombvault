import { useEffect, useState } from "react";
import { WindowBar } from "@glimstone/react/WindowBar";

import {
  closeWindow,
  inAppWindow,
  isWindowMaximised,
  minimiseWindow,
  startWindowDrag,
  toggleMaximiseWindow,
  useEdgeResize,
} from "../lib/desktopWindow";
import { useT } from "../lib/i18n";

/** How long the page has to stop resizing before the window is asked whether
 *  it is maximised. */
const SETTLE_MS = 100;

/** useMaximised follows whether the window is maximised. Maximising and
 *  restoring resize the page whatever started them, this bar, a snap or the
 *  keyboard, so a resize that has settled is the cue to ask. */
function useMaximised(): boolean {
  const [maximised, setMaximised] = useState(false);
  useEffect(() => {
    if (!inAppWindow()) return;
    let timer: number | undefined;
    const ask = () => void isWindowMaximised().then(setMaximised, () => undefined);
    const settle = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(ask, SETTLE_MS);
    };
    ask();
    window.addEventListener("resize", settle);
    return () => {
      window.removeEventListener("resize", settle);
      window.clearTimeout(timer);
    };
  }, []);
  return maximised;
}

const quietly = (action: () => Promise<void>) => () => void action().catch(() => undefined);

/** AppWindowBar is the desktop app's title bar, GlimStone's WindowBar, where
 *  its window has no native one. The sidebar already shows the logo and the
 *  name, so the bar holds the strip to drag and the window's buttons. */
export function AppWindowBar() {
  const { t } = useT();
  const maximised = useMaximised();
  useEdgeResize(!maximised);
  return (
    <WindowBar
      appName="BombVault"
      maximised={maximised}
      text={{
        minimise: t("desk.windowMinimise"),
        maximise: t("desk.windowMaximise"),
        restore: t("desk.windowRestore"),
        close: t("desk.windowClose"),
      }}
      onMinimise={quietly(minimiseWindow)}
      onToggleMaximise={quietly(toggleMaximiseWindow)}
      onClose={quietly(closeWindow)}
      onDragStart={startWindowDrag}
    />
  );
}
