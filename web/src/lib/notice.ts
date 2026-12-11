// Which notices were dismissed in this browser, kept by GlimStone under
// BombVault's storage prefix, so the notices GlimStone's own cards dismiss
// come back with the rest. They are not synced with the display preferences:
// a new browser is a fresh look at the same server, and a warning is worth
// reading there once more.

import { useSyncExternalStore } from "react";
import { dismissedNoticeCount, subscribeNotices } from "@glimstone/core";

export { dismissedNoticeCount, restoreNotices } from "@glimstone/core";

export function useDismissedNoticeCount(): number {
  return useSyncExternalStore(subscribeNotices, dismissedNoticeCount);
}
