import { Badge } from "../Badge";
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
        <Badge tone="ok" size="small">
          <CheckDraw />
          {word}
        </Badge>
      );
    case "failed":
      return <Badge tone="fail" size="small">{word}</Badge>;
    case "running":
      return <Badge tone="active" size="small">{word}</Badge>;
    default:
      return <Badge tone="neutral" size="small">{word}</Badge>;
  }
}

