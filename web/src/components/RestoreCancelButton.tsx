// Cancels a running restore on a second press. What the asking button warns of
// depends on where the restore writes: in place, the target is left partly
// restored and has to be restored again; into a chosen folder, the partial
// output stays there.
//
// It posts the restore's progress key ("container:<name>", "vm:<name>",
// "stack:<project>"). A cancelled restore is recorded as cancelled, not as a
// failure.

import { useState, type MutableRefObject } from "react";
import { cancelRestore } from "../lib/api";
import type { useT } from "../lib/i18n";
import { ConfirmButton } from "./ConfirmButton";

type T = ReturnType<typeof useT>["t"];

export function RestoreCancelButton({
  cancelKey,
  inPlace,
  name,
  warning,
  t,
  cancelledRef,
}: {
  /** The exact progress key the backend registered this restore under. */
  cancelKey: string;
  /** True for a destructive in-place restore (hard warning); false for a
   *  restore-to-a-folder (light warning). */
  inPlace: boolean;
  /** Human name substituted into the in-place warning ({name}). */
  name: string;
  /** Replaces the warning where cancelling leaves something else behind than a
   *  half-written folder. */
  warning?: string;
  t: T;
  /** Paired watch's cancelled flag: set true on a successful cancel so a no-run
   *  restore finishes "cancelled", not a green "Restored". */
  cancelledRef?: MutableRefObject<boolean>;
}) {
  const [cancelling, setCancelling] = useState(false);

  async function handle() {
    setCancelling(true);
    try {
      await cancelRestore(cancelKey);
      if (cancelledRef) cancelledRef.current = true;
    } catch {
      // The restore keeps running and the button stays usable; the watch
      // reports the outcome.
    } finally {
      setCancelling(false);
    }
  }

  return (
    <ConfirmButton
      label={t("restore.cancel")}
      labelKey="restore.cancel"
      question={t("restore.cancelAsk")}
      warning={warning ?? (inPlace ? t("restore.cancelWarnInPlace").replace(/\{name\}/g, name) : t("restore.cancelWarnSafe"))}
      tone="neutral"
      onConfirm={() => void handle()}
      disabled={cancelling}
      busy={cancelling}
      title={cancelling ? t("restore.cancelling") : undefined}
      className="self-start"
    />
  );
}
