import { Card } from "@glimstone/react/Card";
import type { AndroidRun } from "../../lib/api";
import { useT } from "../../lib/i18n";

/** RunLine shows the app run that is going or just ended, and what failed. */
export function RunLine({ run }: { run: AndroidRun }) {
  const { t } = useT();
  const line = run.running
    ? t("android.run.working").replace("{name}", () => run.current ?? "").replace("{done}", String(run.done)).replace("{total}", String(run.total))
    : t("android.run.done").replace("{total}", String(run.total));
  return (
    <Card hueIndex={1}>
      <p className="text-sm text-stone-text" role="status">
        {line}
      </p>
      {run.fresh > 0 && <p className="text-sm text-stone-textMuted">{t("android.run.fresh").replace("{n}", String(run.fresh))}</p>}
      {(run.installs ?? 0) > 0 && <p className="text-sm text-stone-text">{t("android.run.installs").replace("{n}", String(run.installs))}</p>}
      {(run.notes ?? []).length > 0 && (
        <ul className="mt-2 flex flex-col gap-1 text-sm text-stone-textMuted">
          {(run.notes ?? []).map((n) => (
            <li key={n}>{n}</li>
          ))}
        </ul>
      )}
      {run.errors.length > 0 && (
        <ul className="mt-2 flex flex-col gap-1 text-sm text-danger">
          {run.errors.map((e) => (
            <li key={e}>{e}</li>
          ))}
        </ul>
      )}
    </Card>
  );
}
