import { useT } from "../../lib/i18n";
import { CheckDraw } from "../CheckDraw";

/** How one entry of a restore of several stands. */
export type Outcome =
  | { is: "waiting" }
  | { is: "running" }
  | { is: "done" }
  | { is: "failed"; error: string; code?: string }
  | { is: "cancelled" }
  | { is: "skipped" };

export function outcomeWord(outcome: Outcome, t: ReturnType<typeof useT>["t"]): string {
  switch (outcome.is) {
    case "done":
      return t("restoreMany.done");
    case "failed":
      return t("verdict.failed");
    case "cancelled":
      return t("run.statusCancelled");
    case "skipped":
      return t("restoreMany.skipped");
    case "running":
      return t("restoreMany.running");
    default:
      return t("restoreMany.waiting");
  }
}

export function OutcomeMark({ outcome }: { outcome: Outcome }) {
  const { t } = useT();
  const word = outcomeWord(outcome, t);
  switch (outcome.is) {
    case "done":
      return (
        <span className="flex items-center gap-1.5 text-xs text-statusOk [&_svg]:h-3.5 [&_svg]:w-3.5">
          <CheckDraw />
          {word}
        </span>
      );
    case "failed":
      return <span className="text-xs text-statusFail">{word}</span>;
    case "running":
      return <span className="text-xs text-accentText">{word}</span>;
    default:
      return <span className="text-xs text-stone-textMuted">{word}</span>;
  }
}

