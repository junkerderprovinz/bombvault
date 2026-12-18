import type { Run } from "../lib/api";
import { humanBytes } from "../lib/forecast";
import { useT } from "../lib/i18n";
import { isQuiet, runFigures } from "../lib/runDays";
import { snapshotWindowText } from "../lib/snapshotRead";

/**
 * What a run did, naming only the figures that are not zero. A new amount an
 * open finding was raised on reads in the warning colour.
 */
export function RunFigureLine({ run, flagged = false }: { run: Run; flagged?: boolean }) {
  const { t } = useT();
  const { fresh, read, stoppedMs } = runFigures(run);
  const parts: { text: string; warn?: boolean }[] = [];
  if (fresh) parts.push({ text: t("runsBand.newData").replace("{size}", humanBytes(fresh)), warn: flagged });
  if (read) parts.push({ text: t("runsBand.readData").replace("{size}", humanBytes(read)) });
  if (stoppedMs) parts.push({ text: snapshotWindowText(t, stoppedMs) });
  if (parts.length === 0) {
    return isQuiet(run) ? <span className="text-stone-textSub">{t("runsBand.noNewData")}</span> : null;
  }
  return (
    <span className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-stone-textSub">
      {parts.map((part, i) => (
        <span key={part.text} className="whitespace-nowrap">
          {i > 0 && <span aria-hidden="true">· </span>}
          <span className={part.warn ? "font-semibold text-statusWarn" : undefined}>{part.text}</span>
        </span>
      ))}
    </span>
  );
}
