import { ErrorExplanation } from "./ErrorExplanation";
import { RollbackLine } from "./zfs/replica/RollbackLine";
import type { Run } from "../lib/api";
import type { useT } from "../lib/i18n";
import { isWarningNote } from "../lib/runReason";
import { replicaRunSentence, zfsRollbackTargets } from "../lib/zfsCodes";

type T = ReturnType<typeof useT>["t"];

/** What a run has to add under its line: why it failed, was skipped or
 *  waits, or the note of a successful one. */
export function RunReasonLine({ t, run }: { t: T; run: Run }) {
  if (!run.error) return null;
  let tone: string;
  if (run.status === "failed") tone = "text-statusFail";
  else if (run.status === "skipped") tone = "text-stone-textMuted";
  else if (run.status === "deferred") tone = "text-statusWarn";
  else if (run.status === "success") tone = isWarningNote(run.error) ? "text-statusWarn" : "text-stone-textMuted";
  else return null;
  const replicaSentence = run.status === "failed" ? replicaRunSentence(t, run) : null;
  if (replicaSentence) {
    return (
      <span className={`block text-xs wrap-break-word ${tone}`}>
        {replicaSentence}
        {zfsRollbackTargets(run.error).map((snapshot) => (
          <RollbackLine key={snapshot} snapshot={snapshot} />
        ))}
      </span>
    );
  }
  return (
    <ErrorExplanation reason={run.error} code={run.errorCode} className={`block text-xs wrap-break-word text-start ${tone}`} />
  );
}
