import type { Run } from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { tLtr } from "../../lib/ltrFragments";
import { dataOutsideHost } from "../../lib/runReason";
import { RecreateButton } from "./RecreateButton";

type T = ReturnType<typeof useT>["t"];

/**
 * DefinitionOnly stands in for the backups of a container whose backup saved
 * its definition and no data, which no storage location lists. A container
 * that is gone can be recreated from it, one still installed is told why
 * there is no snapshot.
 */
export function DefinitionOnly({ name, gone, newest, t }: { name: string; gone: boolean; newest?: Run; t: T }) {
  if (gone) return <RecreateButton name={name} source="local" t={t} />;
  return (
    <p className="text-sm text-stone-textMuted">
      {dataOutsideHost(newest?.error) ? tLtr(t, "snapshots.outsideHostHint") : t("snapshots.configOnlyHint")}
    </p>
  );
}
