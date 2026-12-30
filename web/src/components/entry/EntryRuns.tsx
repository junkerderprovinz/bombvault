import { useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";
import type { Run, ZFSDatasetView } from "../../lib/api";
import { bottleneckText } from "../../lib/bottleneck";
import { humanBytes } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { formatClockTime, formatDuration, formatRecent } from "../../lib/reltime";
import { runKindLabel } from "../../lib/runKind";
import { dataMissing, dataOutsideHost, imageNotSaved, RunReasonText } from "../../lib/runReason";
import { snapshotFallbackText, snapshotWindowText } from "../../lib/snapshotRead";
import { useOpenAnomalies } from "../../lib/useAnomalies";
import { AnomalyWindow } from "../anomalies/AnomalyWindow";
import { Badge } from "../Badge";
import { RunDetailSheet } from "../mobile/RunDetailSheet";
import { statusDotClass } from "../RecentRunsList";
import { RunAnomalyBadge } from "../RunAnomalyBadge";
import { CopyWaitsLink } from "../storage/CopyDecision";
import { Rows } from "../storage/rows";
import { ZFSRunDetailView } from "../zfs/ZFSDatasetRow";
import { EmptyArt } from "../emptyArt";

const SHOWN = 8;

// An import leaves a restore point just as a backup does.
const LISTED = new Set(["backup", "import"]);

/** From when to when a run went, or since when it has been going. */
function useSpan(): (run: Run) => string {
  const { t, lang } = useT();
  return (run) => {
    const start = formatRecent(run.startedAt, lang);
    if (run.finishedAt == null) return start;
    return t("entry.runs.span").replace("{start}", start).replace("{end}", formatClockTime(run.finishedAt, false));
  };
}

/**
 * EntryRuns lists the entry's latest backups and imports with how long each
 * took and what it added. A run opens with everything recorded about it. A
 * ZFS run opens on what happened to each dataset of its tree.
 */
export function EntryRuns({
  runs,
  dataset,
  onRestore,
}: {
  runs: Run[];
  dataset?: ZFSDatasetView;
  /** Opens the restore window on the backup a run wrote. */
  onRestore?: (run: Run) => void;
}) {
  const { t } = useT();
  const { byRunId } = useOpenAnomalies();
  const span = useSpan();
  const [openId, setOpenId] = useState<string | null>(null);
  const listed = runs.filter((run) => LISTED.has(run.kind)).slice(0, SHOWN);
  const open = listed.find((run) => run.id === openId);

  if (listed.length === 0) return <EmptyState nested glyph={<EmptyArt name="runs" />} title={t("dashboard.noRuns")} />;

  return (
    <>
      <Rows as="ul">
        {listed.map((run) => (
          <li key={run.id} className="flex items-center gap-2 py-1 first:pt-0 last:pb-0">
            <button
              type="button"
              data-testid="entry-run"
              onClick={() => setOpenId(run.id)}
              className="flex min-w-0 flex-1 items-center gap-3 rounded-control px-1.5 py-1.5 text-start text-sm hover:bg-hover pointer-coarse:min-h-11"
            >
              <span className={`h-2 w-2 flex-none rounded-full ${statusDotClass(run.status)}`} />
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="tabular-nums text-stone-text first-letter:uppercase">{span(run)}</span>
                  {run.kind === "import" && (
                    <Badge tone="neutral" size="small">
                      {runKindLabel(t, run.kind)}
                    </Badge>
                  )}
                  {run.status === "failed" && (
                    <Badge tone="fail" size="small">
                      {t("run.statusFailed")}
                    </Badge>
                  )}
                  {run.status === "cancelled" && (
                    <Badge tone="neutral" size="small">
                      {t("run.statusCancelled")}
                    </Badge>
                  )}
                  {run.snapshotWindowMs != null && (
                    <Badge tone="active" size="small">
                      {t("run.snapshot")}
                    </Badge>
                  )}
                </span>
                {run.snapshotWindowMs != null && (
                  <span className="text-xs text-stone-textMuted">{snapshotWindowText(t, run.snapshotWindowMs)}</span>
                )}
                {run.snapshotFallback && (
                  <span className="text-xs text-stone-textMuted">{snapshotFallbackText(t, run.snapshotFallback)}</span>
                )}
                {run.status === "success" && (dataOutsideHost(run.error) || dataMissing(run.error) || imageNotSaved(run.error)) && (
                  <span className="text-xs text-statusWarn"><RunReasonText reason={run.error} t={t} /></span>
                )}
                {run.bottleneck && (
                  <span className="text-xs text-statusWarn">{bottleneckText(run.bottleneck, t)}</span>
                )}
                {run.copyWaits && <span className="text-xs text-statusWarn">{t("copyDecision.runNote")}</span>}
              </span>
              {run.finishedAt != null && (
                <span className="flex-none text-xs tabular-nums text-stone-textMuted">
                  {formatDuration(run.finishedAt - run.startedAt)}
                </span>
              )}
              <span className="w-20 flex-none text-end text-xs tabular-nums text-stone-textMuted max-md:w-16">
                {run.snapshotId !== "" && humanBytes(run.bytes)}
              </span>
            </button>
            {/* The badge has a bubble button of its own and the link leads
                elsewhere, so both stand beside the row's button. */}
            <RunAnomalyBadge findings={byRunId.get(run.id)} t={t} />
            <CopyWaitsLink run={run} />
          </li>
        ))}
      </Rows>
      {open &&
        (dataset ? (
          <AnomalyWindow title={span(open)} onClose={() => setOpenId(null)}>
            <ZFSRunDetailView run={open} item={dataset} t={t} />
          </AnomalyWindow>
        ) : (
          <RunDetailSheet
            run={open}
            open
            windowed
            onClose={() => setOpenId(null)}
            onRestore={
              onRestore &&
              (() => {
                setOpenId(null);
                onRestore(open);
              })
            }
          />
        ))}
    </>
  );
}
