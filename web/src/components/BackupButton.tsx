import type { BackupItemKind } from "../lib/api";
import type { useT } from "../lib/i18n";

type T = ReturnType<typeof useT>["t"];

// Per-browser acknowledgement of the stop warning. Storage keys keep the bv-
// prefix, since renaming one resets every user's stored state.
export const STOP_ACK_KEY = "bv-container-stop-ack";

/**
 * stopAsk is the question the button that backs up an entry of this kind asks
 * first, that the container stops for its backup, which takes minutes on a
 * first full one. It asks once per browser: a warning on every press gets
 * clicked away unread, and it is about how backups work, not about one
 * container. Empty when the button asks nothing.
 */
export function stopAsk(kind: BackupItemKind, t: T): { question?: string; warning?: string } {
  if (kind !== "container") return {};
  try {
    if (localStorage.getItem(STOP_ACK_KEY) === "1") return {};
  } catch {
    // Without storage it asks every time.
  }
  return { question: t("containers.stopAsk"), warning: t("containers.stopWarn") };
}

/** acknowledgeStop remembers that a container was backed up, so stopAsk asks no more. */
export function acknowledgeStop(): void {
  try {
    localStorage.setItem(STOP_ACK_KEY, "1");
  } catch {
    // It asks again next time.
  }
}
