import { useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import { ActivityLog } from "../../components/ActivityLog";
import { Badge } from "../../components/Badge";
import { RunAnomalyBadge } from "../../components/RunAnomalyBadge";
import { RunDays } from "../../components/RunDays";
import { RunFigureLine } from "../../components/RunFigureLine";
import { SelectField } from "../../components/SelectField";
import { CopyWaitsLink } from "../../components/storage/CopyDecision";
import { Selector } from "../../components/Selector";
import type { AnomalyView, Run } from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { formatClockTime, formatDuration } from "../../lib/reltime";
import { runTargetText, statusLabel, statusTone } from "../../lib/runDisplay";
import { runKindLabel } from "../../lib/runKind";
import { RunReasonLine } from "../../components/RunReasonLine";
import { useOpenAnomalies } from "../../lib/useAnomalies";
import { Card } from "./Card";
import { dateLocale } from "../../lib/dateLocale";
import { EmptyArt } from "../../components/emptyArt";

type T = ReturnType<typeof useT>["t"];

export type HistoryView = "runs" | "log";

/** The word a run's dot stands for, for a reader who cannot see the colour. */
const RESULT: Record<string, "run.statusSuccess" | "run.statusFailed"> = {
  success: "run.statusSuccess",
  failed: "run.statusFailed",
};

const DOT: Record<string, string> = {
  success: "bg-statusOkSolid",
  failed: "bg-statusFailSolid",
  running: "bg-accent",
  deferred: "bg-statusWarnSolid",
};

function RunRow({
  t,
  run,
  anomalies,
  onOpen,
}: {
  t: T;
  run: Run;
  /** Open findings raised on this run. */
  anomalies?: AnomalyView[];
  onOpen: () => void;
}) {
  const kind = runKindLabel(t, run.kind);
  const target = runTargetText(t, run);
  const flagged = !!anomalies && anomalies.length > 0;
  const length = run.finishedAt == null ? "" : formatDuration(run.finishedAt - run.startedAt);
  // The dot says how it went. A run still going, held or left out says it in words too.
  const result = RESULT[run.status];
  const word = result ? null : statusLabel(run.status, t);
  const dot = flagged && run.status === "success" ? "bg-statusWarnSolid" : (DOT[run.status] ?? "bg-stone-surface3");
  return (
    <li
      className="relative flex flex-wrap items-center gap-x-4 gap-y-0.5 px-4 py-2 hover:bg-hover sm:grid sm:min-h-11 sm:grid-cols-[auto_minmax(6rem,16rem)_minmax(0,1fr)_4.5rem_3.5rem]"
    >
      <span aria-hidden="true" className={`h-[7px] w-[7px] flex-none rounded-full ${dot}${run.status === "running" ? " glim-live" : ""}`} />
      {result && <span className="sr-only">{t(result)}</span>}
      <span className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2 text-sm">
        {/* The button's box is stretched over the row, so the whole row
            opens the run while a screen reader hears one named button. */}
        <button
          type="button"
          onClick={onOpen}
          className="min-w-0 truncate text-start font-semibold text-stone-text after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:outline-solid focus-visible:after:outline-2 focus-visible:after:outline-(--focus-ring)"
        >
          {target}
        </button>
        <span className="flex-none text-stone-textMuted">{kind}</span>
      </span>
      <span className="flex min-w-0 flex-col gap-0.5 text-subline max-sm:order-last max-sm:basis-full max-sm:ps-[calc(7px+1rem)]">
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          {run.status !== "failed" && <RunFigureLine run={run} flagged={flagged} />}
          {word && <Badge tone={statusTone(run.status)} size="small">{word}</Badge>}
          <span className="relative z-10">
            <RunAnomalyBadge findings={anomalies} t={t} />
          </span>
        </span>
        {/* The reason's link and details have to stay above the stretched button. */}
        <span className="[&_a]:relative [&_a]:z-10 [&_details]:relative [&_details]:z-10">
          <RunReasonLine t={t} run={run} />
        </span>
        {run.copyWaits && (
          <span className="relative z-10 flex flex-wrap items-baseline gap-x-2 text-statusWarn">
            {t("copyDecision.runNote")}
            <CopyWaitsLink run={run} />
          </span>
        )}
      </span>
      <span className="text-end text-subline tabular-nums text-stone-textSub">{length}</span>
      <span className="text-end text-subline font-medium tabular-nums text-stone-text">{formatClockTime(run.startedAt, false)}</span>
    </li>
  );
}

const dayOf = (run: Run, lang: string) => new Date(run.startedAt * 1000).toLocaleDateString(dateLocale(lang));

function RunList({
  t,
  lang,
  runs,
  day,
  loading,
  failed,
  onOpenRun,
}: {
  t: T;
  lang: string;
  runs: Run[];
  /** The day the list is narrowed to, as dayOf writes it, or "all". */
  day: string;
  loading: boolean;
  failed: boolean;
  onOpenRun: (run: Run) => void;
}) {
  const { byRunId } = useOpenAnomalies();
  const shown = day === "all" ? runs : runs.filter((run) => dayOf(run, lang) === day);

  if (loading) return <p className="text-sm text-stone-textMuted">{t("dashboard.checking")}</p>;
  // A list that never arrived must not read as an empty history.
  if (failed && runs.length === 0) return <p className="text-sm text-statusFail">{t("dashboard.loadRunsFailed")}</p>;
  if (runs.length === 0) return <EmptyState nested glyph={<EmptyArt name="runs" />} title={t("dashboard.noRuns")} />;
  return (
    <div className="glim-content-fade max-h-[34rem] overflow-y-auto pe-1 [[data-sized]_&]:max-h-none">
      <RunDays
        runs={shown}
        renderRun={(run) => <RunRow key={run.id} t={t} run={run} anomalies={byRunId.get(run.id)} onOpen={() => onOpenRun(run)} />}
      />
    </div>
  );
}

/**
 * HistoryCard holds every run twice: as a list that reads at a glance and
 * opens a run, and as the log with each line and its time. A day or a run
 * picked elsewhere opens the log.
 */
export function HistoryCard({
  t,
  lang,
  hueIndex,
  runs,
  loading,
  failed,
  view,
  onView,
  logDay,
  onClearLogDay,
  logRun,
  onClearLogRun,
  onOpenRun,
}: {
  t: T;
  lang: string;
  hueIndex?: number;
  /** The page's polled runs, newest first. */
  runs: Run[];
  loading: boolean;
  failed: boolean;
  view: HistoryView;
  onView: (view: HistoryView) => void;
  /** The local day (YYYY-MM-DD) the log is narrowed to, or null. */
  logDay: string | null;
  onClearLogDay: () => void;
  /** The one run the log is narrowed to, or null. */
  logRun: string | null;
  onClearLogRun: () => void;
  onOpenRun: (run: Run) => void;
}) {
  const [day, setDay] = useState("all");
  // Runs arrive newest first, so the days come out in that order too.
  const days = [...new Set(runs.map((run) => dayOf(run, lang)))];
  return (
    <Card title={t("overview.history.title")} hint={t("overview.history.hint")} hueIndex={hueIndex}>
      <div className="flex flex-wrap items-center justify-end gap-2">
      <Selector
        items={[
          { id: "runs", label: t("overview.history.runs") },
          { id: "log", label: t("mcp.log") },
        ]}
        label={t("overview.history.title")}
        select="one"
        active={view}
        onChange={(id) => onView(id as HistoryView)}
        variant="well"
      />
      {view === "runs" && runs.length > 0 && (
        <>
          <span className="text-xs text-stone-textMuted">{t("run.filterDay")}</span>
          <SelectField
            value={day}
            onChange={setDay}
            label={t("run.filterDay")}
            options={[{ value: "all", label: t("run.allDays") }, ...days.map((d) => ({ value: d, label: d }))]}
            className="rounded-control bg-stone-surface2 px-2 py-1 text-xs text-stone-text glim-field-focus"
          />
        </>
      )}
      </div>
      {view === "log" ? (
        <ActivityLog dayFilter={logDay} onClearDayFilter={onClearLogDay} runFilter={logRun} onClearRunFilter={onClearLogRun} />
      ) : (
        <RunList t={t} lang={lang} runs={runs} day={day} loading={loading} failed={failed} onOpenRun={onOpenRun} />
      )}
    </Card>
  );
}
