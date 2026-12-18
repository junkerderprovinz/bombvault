import type { ReactNode } from "react";
import { Link } from "react-router-dom";

import { KIND_LABEL, KindGlyph } from "../../components/backups/kinds";
import { IconCheck, IconCloud, IconSchedules } from "../../components/navGlyphs";
import type { Run } from "../../lib/api";
import { kindOfDomain } from "../../lib/backupEntry";
import type { TranslationKey, useT } from "../../lib/i18n";
import { lastBackupOf, type Tally } from "../../lib/protectionTally";
import { formatClockTime, formatRecent } from "../../lib/reltime";
import { relativeDay } from "../../lib/relativeDay";
import { runTargetText } from "../../lib/runDisplay";
import type { Section } from "./protectionChecks";
import { STATIONS, firstGapOf, passShare, type Headline, type LiveRun, type Pass, type Station, type Tiles } from "./headState";

type T = ReturnType<typeof useT>["t"];

const RADIUS = 27;
const ROUND = 2 * Math.PI * RADIUS;

const HEADLINE: Record<Exclude<Headline, "needs">, TranslationKey> = {
  waiting: "backups.status.waiting",
  partly: "overview.head.partly",
  notes: "overview.head.notes",
  allGood: "overview.head.allGood",
};

const STATION_LABEL: Record<Station, TranslationKey> = {
  stop: "overview.station.stop",
  read: "overview.station.read",
  start: "overview.station.start",
  copy: "common.copy",
};

function RingFrame({ children, centre, tone }: { children: ReactNode; centre: ReactNode; tone: string }) {
  return (
    <span data-new="overview-head" className="relative block h-16 w-16 flex-none">
      {/* A circle's stroke starts at three o'clock; the turn puts the first
          part at the top. */}
      <svg viewBox="0 0 64 64" aria-hidden="true" className="block h-full w-full -rotate-90 overflow-visible fill-none stroke-[6]">
        {children}
      </svg>
      <span className={`absolute inset-0 flex items-center justify-center [&_svg]:h-6 [&_svg]:w-6 ${tone}`}>{centre}</span>
    </span>
  );
}

function ProgressRing({ percent, onOpen, t }: { percent: number; onOpen: () => void; t: T }) {
  const shown = Math.min(100, Math.max(0, Math.round(percent)));
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label={t("overview.head.viewRun")}
      className="flex-none rounded-pill focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-[3px] focus-visible:outline-(--focus-ring)"
    >
      <RingFrame centre={<b className="text-sm font-semibold tabular-nums">{shown} %</b>} tone="text-stone-text">
        <circle cx="32" cy="32" r={RADIUS} className="stroke-stone-surface2" />
        <circle
          cx="32"
          cy="32"
          r={RADIUS}
          strokeLinecap="round"
          strokeDasharray={ROUND.toFixed(2)}
          strokeDashoffset={(ROUND * (1 - shown / 100)).toFixed(2)}
          className="glim-ring-progress stroke-accent"
        />
      </RingFrame>
    </button>
  );
}

const TILE = "flex min-w-0 flex-col gap-1 rounded-card p-4 max-sm:flex-row max-sm:items-center max-sm:gap-3 max-sm:py-3";
const TILE_LINK =
  "rounded-control text-start text-sm font-semibold hover:underline focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-(--focus-ring)";

function Tile({
  tone,
  value,
  label,
  link,
}: {
  tone: string;
  value: ReactNode;
  label: string;
  /** What the tile leads to. A tile without one has nothing to lead to. */
  link?: ReactNode;
}) {
  return (
    <div className={`${TILE} ${tone}`}>
      <b className="text-status font-bold leading-none tabular-nums max-sm:min-w-[2.5rem]">{value}</b>
      <span className="text-sm font-semibold text-stone-text max-sm:flex-1">{label}</span>
      {link}
    </div>
  );
}

/**
 * NeedTiles counts what needs the person in three tiles, each leading to the
 * place that deals with it. A tile at zero stays, quiet and without a link.
 */
function NeedTiles({
  tiles,
  onFailures,
  onDecisions,
  t,
}: {
  tiles: Tiles;
  onFailures: () => void;
  onDecisions: () => void;
  t: T;
}) {
  const quiet = "bg-stone-surface2 text-stone-textMuted";
  return (
    <div data-testid="need-tiles" className="grid grid-cols-3 gap-3 max-sm:grid-cols-1 max-md:w-full md:min-w-[26rem]">
      <Tile
        tone={tiles.failed > 0 ? "bg-statusFailBg text-statusFail" : quiet}
        value={tiles.failed}
        label={t("run.statusFailed")}
        link={
          tiles.failed > 0 && (
            <button type="button" onClick={onFailures} className={`${TILE_LINK} text-stone-text`}>
              {t("runsBand.show")} ›
            </button>
          )
        }
      />
      <Tile
        tone={tiles.decisions > 0 ? "bg-statusWarnBg text-statusWarn" : quiet}
        value={tiles.decisions}
        label={t("runsBand.headDecisions")}
        link={
          tiles.decisions > 0 && (
            <button type="button" onClick={onDecisions} className={`${TILE_LINK} text-stone-text`}>
              {t("runsBand.headDecide")} ›
            </button>
          )
        }
      />
      <Tile
        tone={tiles.anomalies > 0 ? "bg-stone-surface2 text-statusWarn" : quiet}
        value={tiles.anomalies}
        label={t("nav.anomalies")}
        link={
          tiles.anomalies > 0 && (
            <Link to="/anomalies" className={`${TILE_LINK} text-stone-text`}>
              {t("runsBand.headLook")} ›
            </Link>
          )
        }
      />
    </div>
  );
}

/** ClearTiles are what the head shows once nothing needs the person: how many entries are in order and when the last backup ran. */
function ClearTiles({ ok, last, lang, t }: { ok: number; last: number; lang: string; t: T }) {
  return (
    <div data-testid="clear-tiles" className="grid grid-cols-2 gap-3 max-sm:grid-cols-1 max-md:w-full md:min-w-[18rem]">
      <Tile
        tone="bg-statusOkBg text-statusOk"
        value={ok}
        label={t("runsBand.entriesOk")}
        link={
          <Link to="/backups" className={`${TILE_LINK} text-stone-text`}>
            {t("runsBand.show")} ›
          </Link>
        }
      />
      {last > 0 && (
        <Tile
          tone="bg-stone-surface2 text-stone-text"
          value={formatClockTime(last, false)}
          label={t("runsBand.lastBackup")}
          link={
            <span className="text-sm text-stone-textSub">
              {t("runsBand.lastClean").replace("{day}", relativeDay(last, lang))}
            </span>
          }
        />
      )}
    </div>
  );
}

/** HeadMark is one glyph that says whether anything is asked of the person. */
function HeadMark({ tone, children }: { tone: string; children: ReactNode }) {
  return (
    <span
      data-new="overview-head"
      aria-hidden="true"
      className={`flex h-11 w-11 flex-none items-center justify-center rounded-full text-title font-bold [&_svg]:h-5 [&_svg]:w-5 ${tone}`}
    >
      {children}
    </span>
  );
}

/**
 * StationStrip names where the run stands. An entry that is read while it
 * runs skips the stop and the start, and those two stand back. Between two
 * entries of a pass nothing stands at a station.
 */
function StationStrip({ run, t }: { run: LiveRun | null; t: T }) {
  const at = run ? STATIONS.indexOf(run.station) : -1;
  return (
    <div
      role="img"
      aria-label={t(run ? STATION_LABEL[run.station] : "overview.head.preparing")}
      className="relative grid max-w-[26rem] min-w-0 flex-1 grid-cols-4 pt-[30px]"
    >
      <span className="absolute inset-x-[12.5%] top-[33px] h-0.5 rounded-full bg-stone-surface3" />
      {STATIONS.map((station, i) => {
        const skipped = run !== null && !run.stops && (station === "stop" || station === "start");
        return (
          <span
            key={station}
            data-station={station}
            data-here={i === at}
            className={`relative flex min-w-0 flex-col items-center gap-1.5 text-meta ${
              i === at ? "text-stone-text" : "text-stone-textSub"
            }${skipped ? " opacity-45" : ""}`}
          >
            <i className={`h-2 w-2 rounded-full ${i === at ? "bg-accent" : "bg-stone-surface3"}`} />
            <span className="max-w-full truncate">{t(STATION_LABEL[station])}</span>
          </span>
        );
      })}
      {run && (
        <span
          className="glim-station-mover absolute top-0 -ms-3 flex h-6 w-6 items-center justify-center rounded-[7px] bg-accent text-accentContrast [&_svg]:h-4 [&_svg]:w-4"
          style={{ insetInlineStart: `${12.5 + 25 * at}%` }}
        >
          {run.kind ? <KindGlyph kind={run.kind} /> : <IconCloud />}
        </span>
      )}
    </div>
  );
}

/**
 * DoneStack collects one mark per backup a pass has finished. The headline
 * carries the count, so the stack is a picture only.
 */
function DoneStack({ runs, t }: { runs: Run[]; t: T }) {
  return (
    <div aria-hidden="true" className="flex flex-none flex-col items-center gap-1.5 text-meta text-stone-textMuted">
      <span data-testid="pass-marks" className="flex min-h-[22px] w-[50px] flex-wrap-reverse content-start gap-0.5">
        {runs.map((run, i) => (
          <i
            key={run.id}
            data-tone={run.status === "success" ? "ok" : "fail"}
            title={runTargetText(t, run)}
            className={`h-1.5 w-2 rounded-sm ${run.status === "success" ? "bg-statusOkSolid" : "bg-statusFailSolid"}${
              i === runs.length - 1 ? " glim-mark-drop" : ""
            }`}
          />
        ))}
      </span>
      {t("overview.station.done")}
    </div>
  );
}

const REASON =
  "rounded-control text-start text-accentText hover:underline focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-(--focus-ring)";

/**
 * NotesReason names what keeps the head at "with notes" and leads there. The
 * notes follow from the checks and the findings and clear with them, so there
 * is nothing to dismiss.
 */
function NotesReason({
  sections,
  notes,
  onOpenSection,
  t,
}: {
  sections: Section[];
  notes: number;
  onOpenSection: (section: Section) => void;
  t: T;
}) {
  const gap = firstGapOf(sections);
  return (
    <p className="mt-1 flex flex-wrap gap-x-3 text-sm">
      {gap && (
        <button type="button" onClick={() => onOpenSection(gap.section)} className={REASON}>
          {`${t(KIND_LABEL[gap.section.kind])} · ${t(gap.check.say)}`}
        </button>
      )}
      {notes > 0 && (
        <Link to="/anomalies" className={REASON}>
          {t("overview.head.openNotes").replace("{n}", String(notes))}
        </Link>
      )}
    </p>
  );
}

/** liveRunName is how the head names the entry a run is on. */
export function liveRunName(run: LiveRun, t: T): string {
  if (run.kind) return run.name || t(run.kind === "flash" ? "backups.name.flash" : "backups.name.config");
  const kind = kindOfDomain(run.name);
  return kind ? t(KIND_LABEL[kind]) : run.name;
}

export interface StatusHeadProps {
  t: T;
  lang: string;
  /** False until the entries and the sections have both answered once. */
  ready: boolean;
  /** Neither of them has ever answered. */
  failed: boolean;
  headline: Headline;
  needs: number;
  /** What needs the person, split into the head's tiles. */
  tiles: Tiles;
  tally: Tally;
  sections: Section[];
  /** Open findings that are only notes. */
  notes: number;
  /** The next scheduled backup in Unix seconds, null without one. */
  nextRun: number | null;
  run: LiveRun | null;
  /** The pass over everything while it runs. */
  pass: Pass | null;
  /** The backups that pass has finished, oldest first. */
  passRuns: Run[];
  onOpenRun: () => void;
  onOpenSection: (section: Section) => void;
  /** Opens the window in which failures are read. */
  onOpenFailures: () => void;
  /** Leads to the list of what needs the person. */
  onOpenNeeds: () => void;
}

/**
 * StatusHead says in one sentence how the backups are doing, with a tile for
 * each kind of thing that needs the person, or the entries in order and the
 * last backup when nothing does. While a backup or an off-site copy runs it
 * follows that run instead, and during a pass over everything it counts the
 * entries the pass is through.
 */
export function StatusHead({
  t,
  lang,
  ready,
  failed,
  headline,
  needs,
  tiles,
  tally,
  sections,
  notes,
  nextRun,
  run,
  pass,
  passRuns,
  onOpenRun,
  onOpenSection,
  onOpenFailures,
  onOpenNeeds,
}: StatusHeadProps) {
  const last = lastBackupOf(tally);
  const copying = run !== null && run.kind === null;
  const busy = run !== null || pass !== null;

  let title: string;
  let line: ReactNode;
  if (busy) {
    title = pass
      ? t("overview.head.pass").replace("{done}", String(pass.done)).replace("{total}", String(pass.total))
      : t(copying ? "overview.head.copying" : "overview.head.backingUp");
    const named = run ? liveRunName(run, t) : "";
    const name = named && <b className="font-semibold text-stone-text">{named}</b>;
    const [before, after] = t("overview.head.passItem").split("{name}");
    line = !run ? (
      t("overview.head.preparing")
    ) : pass && !copying ? (
      <>
        {before}
        {name}
        {after}
      </>
    ) : (
      <>
        {name}
        {run.step && (
          <>
            {named && " · "}
            {t("overview.head.copyStep")
              .replace("{index}", String(run.step.index))
              .replace("{total}", String(run.step.total))}
          </>
        )}
      </>
    );
  } else if (!ready) {
    title = t(failed ? "dashboard.statusLoadFailed" : "dashboard.checking");
    line = null;
  } else {
    const onlyReplicas = headline === "waiting" && tally.pending > 0 && tally.replicaPending === tally.pending;
    title =
      headline === "needs"
        ? t("overview.head.needs", needs)
        : t(onlyReplicas ? "backups.status.waitingReplica" : HEADLINE[headline]);
    // The tiles already carry the count of entries and the last backup once all is well.
    const ratio = headline !== "needs" && headline !== "allGood";
    line = [
      ratio && t("coverage.ratio").replace("{protected}", String(tally.ok)).replace("{total}", String(tally.total)),
      headline !== "allGood" && last > 0 && t("overview.head.last").replace("{when}", formatRecent(last, lang)),
      nextRun !== null && t("overview.head.next").replace("{when}", formatRecent(nextRun, lang)),
    ]
      .filter(Boolean)
      .join(" · ");
  }

  const settled = !busy && ready;
  const mark =
    headline === "needs" ? (
      <HeadMark tone={tiles.failed > 0 ? "bg-statusFailBg text-statusFail" : "bg-statusWarnBg text-statusWarn"}>!</HeadMark>
    ) : headline === "allGood" ? (
      <HeadMark tone="bg-statusOkBg text-statusOk">
        <IconCheck />
      </HeadMark>
    ) : headline === "notes" ? (
      <HeadMark tone="bg-statusWarnBg text-statusWarn">!</HeadMark>
    ) : (
      <HeadMark tone="bg-stone-surface2 text-stone-textMuted">
        <IconSchedules />
      </HeadMark>
    );

  return (
    <div data-testid="status-head" className="flex flex-wrap items-center gap-x-5 gap-y-4 glim-card p-5">
      {busy ? (
        <ProgressRing percent={pass ? passShare(pass, run) : (run?.percent ?? 0)} onOpen={onOpenRun} t={t} />
      ) : (
        mark
      )}
      <div className="min-w-0 flex-1 basis-60">
        <p className="text-status font-semibold leading-tight text-stone-text">{title}</p>
        {line && <p className="mt-1 text-sm text-stone-textSub">{line}</p>}
        {settled && headline === "notes" && <NotesReason sections={sections} notes={notes} onOpenSection={onOpenSection} t={t} />}
        {busy && (
          <div className="mt-3 flex items-end gap-4 max-md:gap-2.5">
            <StationStrip run={run} t={t} />
            {pass && <DoneStack runs={passRuns} t={t} />}
          </div>
        )}
      </div>
      {settled && headline === "needs" && <NeedTiles tiles={tiles} onFailures={onOpenFailures} onDecisions={onOpenNeeds} t={t} />}
      {settled && headline === "allGood" && <ClearTiles ok={tally.ok} last={last} lang={lang} t={t} />}
    </div>
  );
}
