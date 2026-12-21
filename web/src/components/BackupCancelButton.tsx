// Stops a running backup on a second press. Unlike RestoreCancelButton it asks
// in the normal tone: restic writes the snapshot last, so an aborted backup
// leaves only unreferenced data for the next prune and nothing on the host
// changes.
//
// It posts the backup's progress key ("files:<name>", "container:<name>",
// "vm:<name>", "flash", "config"). A key whose backup has finished answers
// cancelled:false, so a stale tab cannot cause an error.
//
// A container backup that has written its restore point and only starts its
// containers again cannot be cancelled, and the question would promise a run
// without a snapshot. The progress stream marks that phase and the button
// hides, as it does while the bar of a finished run lingers. A button that is
// asking at that moment goes with the answer the server would give.

import { useEffect, useRef, useState } from "react";
import { cancelBackup } from "../lib/api";
import type { useT } from "../lib/i18n";
import { useToast } from "../lib/toast";
import { useProgress } from "../lib/progress";
import { ConfirmButton } from "./ConfirmButton";

type T = ReturnType<typeof useT>["t"];

export function BackupCancelButton({
  cancelKey,
  name,
  t,
  onCancelled,
  compact = false,
}: {
  /** The exact progress key the backend registered this backup under. */
  cancelKey: string;
  /** Human name substituted into the question ({name}). */
  name: string;
  t: T;
  /** A square with the glyph alone, for a list row. */
  compact?: boolean;
  /** Called once the server accepted the cancellation, so the card can stop
   *  presenting the run as in progress before the next poll arrives. */
  onCancelled?: () => void;
}) {
  const [cancelling, setCancelling] = useState(false);
  const asking = useRef(false);
  const holder = useRef<HTMLSpanElement>(null);
  const { push } = useToast();
  const entry = useProgress()[cancelKey];
  const committed = entry?.committed === true;
  const cancellable = !committed && !entry?.finished;

  useEffect(() => {
    if (cancellable || !asking.current) return;
    asking.current = false;
    // The button that asked is gone, so focus would fall back to the top of
    // the page.
    holder.current?.focus();
    push(t(committed ? "backup.cancelTooLate" : "backup.cancelNotRunning").replace(/\{name\}/g, name), "warn");
  }, [cancellable, committed, push, t, name]);

  async function handle() {
    setCancelling(true);
    try {
      const res = await cancelBackup(cancelKey);
      if (res.cancelled) {
        onCancelled?.();
      } else {
        // The button stays on screen until the next poll, so without a word
        // the click would look ignored.
        const key = res.reason === "committed" ? "backup.cancelTooLate" : "backup.cancelNotRunning";
        push(t(key).replace(/\{name\}/g, name), "warn");
      }
    } catch {
      // The backup keeps running and the button stays usable; the run row
      // shows what happened.
    } finally {
      setCancelling(false);
    }
  }

  return (
    <span ref={holder} tabIndex={-1} className="inline-flex focus:outline-none">
      {cancellable && (
        <ConfirmButton
          label={t("backup.cancel")}
          labelKey="backup.cancel"
          question={t("backup.cancelAsk").replace(/\{name\}/g, name)}
          tone="neutral"
          variant={compact ? "icon" : "default"}
          glyphOnly={compact}
          onConfirm={() => void handle()}
          onArmedChange={(armed) => {
            asking.current = armed;
          }}
          disabled={cancelling}
          busy={cancelling}
          title={cancelling ? t("restore.cancelling") : undefined}
        />
      )}
    </span>
  );
}
