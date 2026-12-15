// RestoreProgress is the inline banner shared by every restore control: the
// started hint, progress bar and cancel button while a restore runs, then a
// success, cancelled or error line. It only displays; the caller owns the
// useBackupWatch cycle and passes the same cancelledRef that useBackupWatch
// received, so a cancel reports "cancelled" instead of success.
//
// The outcome lines stay inline instead of becoming toasts: a restore result
// has to stay visible, an error is often raw backend output worth copying, and
// a success message can carry the restored-to path.

import type { MutableRefObject, ReactNode } from "react";
import type { BackupWatchState } from "../../lib/backupWatch";
import { humanBytes } from "../../lib/forecast";
import type { ProgressState } from "../../lib/progress";
import type { useT } from "../../lib/i18n";
import { CONTAINERS_NOT_BACK, RESTORE_NO_RUNTIME, restoreNotes, RunReasonText } from "../../lib/runReason";
import { ErrorExplanation } from "../ErrorExplanation";
import { Button } from "../Button";
import { InfoBubble } from "../InfoBubble";
import { ProgressBar } from "../ProgressBar";
import { RestoreCancelButton } from "../RestoreCancelButton";

type T = ReturnType<typeof useT>["t"];

// restoreProgressCaption is the "Restoring… NN%" caption, or undefined (an
// indeterminate bar) until the first percentage arrives, as on the backup bars.
// Saving and importing a dump have no percentage, only the bytes moved so far.
function restoreProgressCaption(t: T, prog: ProgressState | undefined, name: string): string | undefined {
  if (!prog || prog.phase !== "restore") return undefined;
  if ((prog.stage === "dbdumpsave" || prog.stage === "dbimport") && prog.bytes) {
    const key = prog.stage === "dbdumpsave" ? "activityLog.lineSavingDumpItem" : "activityLog.lineImportingItem";
    return t(key).replace("{name}", name).replace("{bytes}", humanBytes(prog.bytes));
  }
  if (prog.percent <= 0) return undefined;
  return t("restore.progress").replace("{pct}", String(Math.round(prog.percent)));
}

interface RestoreProgressProps {
  /** State of the caller's useBackupWatch; picks the outcome line. */
  state: BackupWatchState;
  isPending: boolean;
  /** This target's live progress entry, if any. */
  prog: ProgressState | undefined;
  /** The progress key the backend registered this restore under. */
  cancelKey: string;
  /** True for a destructive in-place restore (hard cancel warning); false for a
   *  restore to a folder (light warning). */
  inPlace: boolean;
  /** Name shown in the in-place cancel warning. */
  name: string;
  /** The ref the caller's useBackupWatch received, passed on to
   *  RestoreCancelButton. */
  cancelledRef?: MutableRefObject<boolean>;
  /** Passed to the cancel button where the standing warning does not fit. */
  cancelConfirm?: string;
  /** False where the backend offers no cancel, so no button promises one.
   *  Default true. */
  cancellable?: boolean;
  /** Localized success text. */
  successMessage: ReactNode;
  /** Shows the success text in the warning tone. */
  successWarn?: boolean;
  /** Shows the restore.started and restore.bgHint lines. Default true. */
  showStartedHint?: boolean;
  /** Offered when Docker refused the container's GPU or runtime: restores it
   *  again without them. */
  onRestoreWithoutRuntime?: () => void;
  t: T;
}

export function RestoreProgress({
  state,
  isPending,
  prog,
  cancelKey,
  inPlace,
  name,
  cancelledRef,
  cancelConfirm,
  cancellable = true,
  successMessage,
  successWarn = false,
  showStartedHint = true,
  onRestoreWithoutRuntime,
  t,
}: RestoreProgressProps) {
  const refusal = state.phase === "error" ? runtimeRefusal(state.message) : undefined;
  const left = state.phase === "success" ? restoreNotes(state.note) : undefined;
  return (
    <>
      {isPending && (
        <div className="flex flex-col gap-1">
          {showStartedHint && (
            <>
              <p className="text-xs text-stone-textSub">{t("restore.started")}</p>
              <p className="text-caption text-stone-textMuted">{t("restore.bgHint")}</p>
            </>
          )}
          {prog?.phase === "restore" && prog.active && (
            <ProgressBar percent={prog.percent} active inline label={restoreProgressCaption(t, prog, name)} />
          )}
          {cancellable && (
            <RestoreCancelButton
              cancelKey={cancelKey}
              inPlace={inPlace}
              name={name}
              confirmText={cancelConfirm}
              t={t}
              cancelledRef={cancelledRef}
            />
          )}
        </div>
      )}
      {state.phase === "success" && (
        <p className={`text-xs wrap-break-word ${successWarn ? "text-statusWarn" : "text-statusOk"}`}>{successMessage}</p>
      )}
      {left?.withoutRuntime && (
        <p className="text-xs text-statusWarn wrap-break-word">{t("restore.withoutRuntimeDone").replace("{name}", name)}</p>
      )}
      {left && left.unlinked.length > 0 && (
        <p className="text-xs text-statusWarn wrap-break-word">
          {t("restore.withoutLinksDone").replace("{name}", name).replace("{links}", left.unlinked.join(", "))}
        </p>
      )}
      {left && left.notBack.length > 0 && (
        <p className="text-xs text-statusWarn wrap-break-word">
          <RunReasonText reason={`${CONTAINERS_NOT_BACK}: ${left.notBack.join(", ")}`} t={t} />
        </p>
      )}
      {left?.leftOut && (
        <p className="text-xs text-statusWarn wrap-break-word">
          <RunReasonText reason={left.leftOut} t={t} />
        </p>
      )}
      {state.phase === "cancelled" && (
        <p className="text-xs text-stone-textSub wrap-break-word">{t("restore.cancelled")}</p>
      )}
      {refusal !== undefined && (
        <div className="flex flex-col items-start gap-2">
          <p className="flex items-center gap-1.5 text-xs text-statusFail wrap-break-word">
            {t("restore.noRuntime").replace("{name}", name)}
            {refusal && <InfoBubble tip={refusal} />}
          </p>
          {onRestoreWithoutRuntime && (
            <Button
              label={t("restore.withoutRuntime")}
              labelKey="restore.withoutRuntime"
              tone="accent"
              onClick={onRestoreWithoutRuntime}
              hint={t("restore.withoutRuntimeHint")}
            />
          )}
        </div>
      )}
      {state.phase === "error" && refusal === undefined && (
        <ErrorExplanation as="p" className="text-xs text-statusFail wrap-break-word" reason={state.message} code={state.code} />
      )}
    </>
  );
}

/** Docker's own words when a restore failed for a GPU or runtime the host
 *  lacks, "" when the reason carries none, and undefined for any other
 *  failure. */
function runtimeRefusal(message: string): string | undefined {
  if (message === RESTORE_NO_RUNTIME) return "";
  return message.startsWith(RESTORE_NO_RUNTIME + ": ") ? message.slice(RESTORE_NO_RUNTIME.length + 2) : undefined;
}
