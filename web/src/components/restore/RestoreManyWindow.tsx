import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from "react";

import {
  createRestoreBatch,
  DEFINITION_ONLY,
  flashDownloadURL,
  setRestoreBatchItem,
  getTimeline,
  getTimelinePlace,
  type AnomalyView,
  type BackupItem,
  type TimelinePlace,
  type TimelineRow,
} from "../../lib/api";
import { hueVars } from "../../lib/appearance";
import { ENTRY_KIND } from "../../lib/backupEntry";
import { isGone, itemProgressKey } from "../../lib/backupList";
import { fireAndWaitRun } from "../../lib/backupWatch";
import { rowTime } from "../../lib/entry";
import { useT } from "../../lib/i18n";
import { useProgress } from "../../lib/progress";
import { formatRecent } from "../../lib/reltime";
import {
  clearNotStarted,
  commonTimes,
  DOUBLE_CLICK_MS,
  downloadsOnly,
  fromDefinition,
  holdRunLock,
  noteNotStarted,
  pickRow,
  runTarget,
  snapshotOf,
  whereFor,
  type ManyContent,
  type ManyWhere,
} from "../../lib/restoreMany";
import { findingsOf, recommendationWhy, snapshotIds } from "../../lib/restorePlan";
import { isRuntimeRefusal } from "../../lib/runReason";
import { ErrorExplanation } from "../ErrorExplanation";
import { linkRefusalText } from "../../lib/placementCodes";
import { flashZipRefusal, secretsSentence } from "../../lib/secretsRefusal";
import { mergePlaceRows } from "../../lib/timeline";
import { useToast } from "../../lib/toast";
import { useOpenAnomalies } from "../../lib/useAnomalies";
import { restoreBlockReason, useRestoreCheck } from "../../lib/useRestoreCheck";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { ToggleRow } from "../../pages/settings/shared";
import { entryName, KindGlyph, kindHue } from "../backups/kinds";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconPause } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import { Rows, SettingRow } from "../storage/rows";
import { IconClose, IconDownload, IconRestore } from "../navGlyphs";
import { ProgressBar } from "../ProgressBar";
import { RestoreCancelButton } from "../RestoreCancelButton";
import { Selector } from "../Selector";
import { SelectField } from "../SelectField";
import { Toggle } from "../Toggle";
import { checkRequest, startRestore, type RestoreChoice } from "./restoreJob";
import { OutcomeMark, outcomeWord, type Outcome } from "./restoreOutcome";
import { RetryFailed } from "./RetryFailed";
import { storedItem } from "./restoreRetry";
import { checkLineText } from "./RestoreCheckPanel";
import { WhereOption } from "./WhereOption";
import { dateLocale } from "../../lib/dateLocale";

interface Timeline {
  places: TimelinePlace[];
  rows: TimelineRow[];
  error?: string;
}

/** What the check of an entry says about starting it. */
type Verdict = "running" | "ready" | "blocked";

const RECOMMENDED = "recommended";
const AT = "at";

function refusedRuntime(outcome: Outcome | undefined): boolean {
  return outcome?.is === "failed" && isRuntimeRefusal(outcome.error);
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <h3 className="text-sm font-semibold text-stone-textSub">{title}</h3>
      {children}
    </section>
  );
}

/** readTimeline reads an entry's backups at its local places, and at the
 *  others only when those hold none, which is when the local copy is lost. */
async function readTimeline(item: BackupItem): Promise<Timeline> {
  const domain = ENTRY_KIND[item.kind].timelineDomain;
  const res = await getTimeline(domain, item.key);
  if (!res.ok) return { places: [], rows: [], error: res.error ?? "" };
  let places = res.places ?? [];
  let rows = res.rows ?? [];
  if (rows.length > 0) return { places, rows };
  for (const place of places.filter((p) => p.state === "unchecked" && p.enabled)) {
    const one = await getTimelinePlace(domain, item.key, place.place).catch(() => null);
    if (!one?.ok || !one.place) continue;
    const read = one.place;
    places = places.map((p) => (p.place === read.place ? read : p));
    rows = mergePlaceRows(rows, read.place, one.rows ?? []);
  }
  return { places, rows };
}

/** The backup an entry takes, the snapshot and place it is read from, and why. */
interface Plan {
  row: TimelineRow;
  snapshotId: string;
  source: string;
  finding?: AnomalyView;
  passedOver: boolean;
}

function planOf(timeline: Timeline | undefined, at: number | null, findings: AnomalyView[]): Plan | null | undefined {
  if (!timeline) return undefined;
  const { row, finding, passedOver } = pickRow(timeline.rows, at, findings);
  const from = row && snapshotOf(row, timeline.places);
  return row && from ? { row, ...from, finding, passedOver } : null;
}

/** The restore an entry starts, or null for one that has none: a flash
 *  backup downloads, and a container still installed has nothing to recreate. */
function choiceOf(
  item: BackupItem,
  plan: Plan | null | undefined,
  definition: boolean,
  where: ManyWhere,
  backupFirst: boolean,
  withoutRuntime: boolean
): RestoreChoice | null {
  if (downloadsOnly(item)) return null;
  const whole = { kind: item.kind, id: item.key, what: "all" as const, paths: [], folder: "", leaveStopped: false, withoutRuntime };
  if (definition) {
    return isGone(item) ? { ...whole, snapshotId: DEFINITION_ONLY, source: "local", where: "replace", backupFirst: false } : null;
  }
  if (!plan) return null;
  const target = whereFor(item, where);
  return {
    ...whole,
    snapshotId: plan.snapshotId,
    source: plan.source,
    where: target,
    // The first attempt already kept today's state.
    backupFirst: !withoutRuntime && target === "replace" && !isGone(item) && backupFirst,
  };
}

function EntryLine({
  item,
  timeline,
  plan,
  flagged,
  where,
  choice,
  definition,
  outcome,
  recreate,
  onRecreate,
  onVerdict,
  cancelledRef,
  onWithoutRuntime,
}: {
  item: BackupItem;
  timeline: Timeline | undefined;
  plan: Plan | null | undefined;
  flagged: boolean;
  where: ManyWhere;
  choice: RestoreChoice | null;
  /** The entry comes back from its saved definition, without its data. */
  definition: boolean;
  outcome: Outcome | undefined;
  recreate: boolean;
  onRecreate: (yes: boolean) => void;
  onVerdict: (key: string, verdict: Verdict | null) => void;
  cancelledRef: { current: boolean };
  /** Restores this entry again without its GPU and runtime, offered once
   *  Docker refused it for them and nothing else runs. */
  onWithoutRuntime?: () => void;
}) {
  const { t, lang } = useT();
  const key = itemProgressKey(item);
  const live = useProgress()[key];
  const flash = downloadsOnly(item);
  const name = entryName(item, t);
  const target = whereFor(item, where);
  const gone = !flash && isGone(item);
  const backup = definition ? undefined : plan;

  const checked = outcome === undefined ? choice : null;
  const check = useRestoreCheck(checked ? checkRequest(checked) : null);
  const verdict: Verdict | null =
    checked === null ? null : check.state.phase === "done" ? (check.ready ? "ready" : "blocked") : check.state.phase === "error" ? "blocked" : "running";
  useEffect(() => onVerdict(key, verdict), [key, verdict, onVerdict]);

  let line: string;
  if (definition) line = t(gone ? "restoreMany.fromConfig" : "restoreMany.stillInstalled");
  else if (timeline === undefined) line = t("common.loadingBackups");
  else if (timeline.error !== undefined) line = timeline.error || t("common.loadBackupsFailed");
  else if (!plan) line = t("restoreMany.noneBefore");
  else line = formatRecent(rowTime(plan.row), lang);
  const missing = definition ? !gone : plan === null;

  const notes: { text: string; warn: boolean }[] = [];
  if (backup?.finding) notes.push({ text: recommendationWhy({ index: 0, finding: backup.finding }, t, lang), warn: true });
  if (backup?.passedOver) notes.push({ text: t("restoreMany.passedOver"), warn: false });
  if (outcome === undefined && verdict === "running") notes.push({ text: t("restoreCheck.waiting"), warn: false });
  const done = check.state.phase === "done" ? check.state.result : null;
  if (outcome === undefined && verdict === "blocked") {
    const failed = done?.checks?.find((c) => c.status === "fail");
    const why = check.state.phase === "error" ? t("restoreCheck.failed").replace("{error}", check.state.error) : restoreBlockReason(check, t);
    notes.push({ text: [why, failed && checkLineText(failed, t)].filter(Boolean).join(" "), warn: true });
  }
  if (outcome === undefined && done?.plan) {
    for (const shared of done.plan.shared ?? []) {
      notes.push({ text: t("restoreCheck.shared.line").replace("{path}", shared.path).replace("{names}", shared.containers.join(", ")), warn: true });
    }
  }
  const coverage = item.kind === "container" ? item.dbDataCoverage : undefined;
  if (outcome === undefined && backup && (coverage === "none" || coverage === "live")) {
    notes.push({ text: t(coverage === "none" ? "restoreWindow.dbNone" : "restoreWindow.dbLive"), warn: true });
  }
  const zipRefused = flashZipRefusal(t);

  return (
    <li
      data-testid="restore-many-entry"
      data-outcome={outcome?.is}
      data-verdict={verdict ?? undefined}
      style={hueVars(kindHue(item.kind)) as CSSProperties}
      className="glim-hue flex flex-wrap items-center gap-x-3 gap-y-2 py-2.5 first:pt-0 last:pb-0"
    >
      <span className="flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 text-accentGlyph [&_svg]:h-[18px] [&_svg]:w-[18px]">
        <KindGlyph kind={item.kind} />
      </span>
      <span className="flex min-w-40 flex-1 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-1.5 text-sm font-semibold text-stone-text">
          <span className="min-w-0 wrap-anywhere">{name}</span>
          {flash && <InfoBubble tip={t("restoreMany.flashTip")} />}
          {flagged && (
            <Badge tone="warn" size="small">
              {t("anomaly.snapshotFlagged")}
            </Badge>
          )}
        </span>
        <span className={`text-xs ${missing ? "text-statusWarn" : "text-stone-textMuted"}`}>
          {gone && !definition ? `${line} · ${t("restoreMany.recreated")}` : line}
        </span>
        {notes.map((note) => (
          <span key={note.text} className={`text-xs wrap-break-word ${note.warn ? "text-statusWarn" : "text-stone-textMuted"}`}>
            {note.text}
          </span>
        ))}
        {gone && backup && outcome === undefined && (
          <Toggle label={t("restoreMany.recreateYes")} checked={recreate} onChange={onRecreate} className="mt-1" />
        )}
        {outcome?.is === "running" && (
          <span className="flex w-full max-w-xs flex-col gap-2">
            <ProgressBar percent={live?.percent ?? 0} active inline accessibleName={`${name}: ${t("restoreMany.running")}`} />
            <RestoreCancelButton cancelKey={key} inPlace={target === "replace"} name={name} t={t} cancelledRef={cancelledRef} />
          </span>
        )}
        {outcome?.is === "failed" && (
          <span className="text-xs text-statusFail wrap-break-word">
            <ErrorExplanation reason={outcome.error} code={outcome.code} />
          </span>
        )}
        {flash && plan && zipRefused && <span className="text-xs text-stone-textMuted">{zipRefused}</span>}
      </span>
      {flash && plan && !zipRefused ? (
        <Button
          label={t("tile.info.download")}
          labelKey={null}
          glyph={<IconDownload />}
          tone="neutral"
          onClick={() => {
            const a = document.createElement("a");
            a.href = flashDownloadURL(plan.snapshotId, plan.source);
            a.download = `flash-${plan.snapshotId.slice(0, 8)}.zip`;
            a.click();
          }}
        />
      ) : onWithoutRuntime ? (
        <Button
          label={t("restore.withoutRuntime")}
          labelKey="restore.withoutRuntime"
          tone="neutral"
          hint={t("restore.withoutRuntimeHint")}
          onClick={onWithoutRuntime}
          className="glim-btn-wrap"
        />
      ) : (
        outcome && <OutcomeMark outcome={outcome} />
      )}
    </li>
  );
}

/**
 * RestoreManyWindow restores the picked entries one after the other, since the
 * server restores one entry at a time. Every entry takes the backup the window
 * for one entry recommends, or its newest from one moment, and is checked the
 * way that window checks it before anything starts. Next to the original is
 * the default, and an entry gone from the server is created again in its old
 * place only once its row says so. Containers can instead come back from their
 * saved definitions without their data, the recreate the page of a gone
 * container offers. That leaves out a container still installed, which a
 * recreate would stop and swap for its saved settings. A paired phone reaches
 * the same routes as the window for one entry, so the server holds it to the
 * same rules.
 */
export function RestoreManyWindow({ items, onClose }: { items: BackupItem[]; onClose: () => void }) {
  const { t, lang } = useT();
  const { push } = useToast();
  const { list: openFindings, flagged: flaggedIds } = useOpenAnomalies();
  const [timelines, setTimelines] = useState<Record<string, Timeline>>({});
  const [content, setContent] = useState<ManyContent>("data");
  const [mode, setMode] = useState<typeof RECOMMENDED | typeof AT>(RECOMMENDED);
  const [momentPick, setMomentPick] = useState<number | null>(null);
  const [where, setWhere] = useState<ManyWhere>("beside");
  const [backupFirst, setBackupFirst] = useState(true);
  const [verdicts, setVerdicts] = useState<Record<string, Verdict>>({});
  const [recreate, setRecreate] = useState<Record<string, boolean>>({});
  const [outcomes, setOutcomes] = useState<Record<string, Outcome> | null>(null);
  const [running, setRunning] = useState(false);
  const [announcement, setAnnouncement] = useState("");
  const stopping = useRef(false);
  const [stopAsked, setStopAsked] = useState(false);
  const startedAt = useRef(0);
  const cancelAsked = useRef(false);
  const order = useRef<BackupItem[]>([]);
  const [batchId, setBatchId] = useState("");
  const batchOf = useRef<{ id: string; index: Map<BackupItem, number> }>({ id: "", index: new Map() });
  const releaseLock = useRef<() => void>(() => undefined);
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
      releaseLock.current();
    };
  }, []);

  useEffect(() => {
    for (const item of items) {
      readTimeline(item)
        .catch((err: unknown) => ({ places: [], rows: [], error: err instanceof Error ? err.message : "" }))
        .then((timeline) => {
          if (!gone.current) setTimelines((was) => ({ ...was, [itemProgressKey(item)]: timeline }));
        });
    }
  }, [items]);

  // Closing the tab would drop the entries that have not started yet.
  useEffect(() => {
    if (!running) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [running]);

  const onVerdict = useCallback((key: string, verdict: Verdict | null) => {
    setVerdicts((was) => {
      if ((was[key] ?? null) === verdict) return was;
      const next = { ...was };
      if (verdict === null) delete next[key];
      else next[key] = verdict;
      return next;
    });
  }, []);

  const times = useMemo(() => commonTimes(Object.values(timelines).map((tl) => tl.rows)), [timelines]);
  const at = mode === RECOMMENDED ? null : (momentPick ?? times[0] ?? 0);
  const findingsFor = (item: BackupItem) => findingsOf(openFindings, item.kind, item.key);
  const plans: Record<string, Plan | null | undefined> = {};
  for (const item of items) plans[itemProgressKey(item)] = planOf(timelines[itemProgressKey(item)], at, findingsFor(item));
  const definitionFor = (item: BackupItem) => fromDefinition(item, content);
  const choiceFor = (item: BackupItem, withoutRuntime: boolean) =>
    choiceOf(item, plans[itemProgressKey(item)], definitionFor(item), where, backupFirst, withoutRuntime);

  const queue = items.filter((item) => !downloadsOnly(item));
  // Choosing to recreate the containers without their data is the yes for
  // each one that is gone, since that is all such a restore does.
  const startable = (item: BackupItem) => {
    const key = itemProgressKey(item);
    if (!choiceFor(item, false) || verdicts[key] !== "ready") return false;
    return definitionFor(item) || !isGone(item) || recreate[key] === true;
  };
  const ready = queue.filter(startable);
  const reading = items.some((item) => !definitionFor(item) && timelines[itemProgressKey(item)] === undefined);
  const checking = queue.some(
    (item) => choiceFor(item, false) && verdicts[itemProgressKey(item)] !== "ready" && verdicts[itemProgressKey(item)] !== "blocked"
  );
  const hasContainers = items.some((item) => item.kind === "container");
  const takesBackups = items.some((item) => !definitionFor(item));

  function mark(item: BackupItem, outcome: Outcome) {
    setOutcomes((was) => ({ ...was, [itemProgressKey(item)]: outcome }));
    const n = order.current.indexOf(item);
    if (n === -1) return;
    setAnnouncement(
      t("restoreMany.announce")
        .replace("{n}", String(n + 1))
        .replace("{total}", String(order.current.length))
        .replace("{name}", entryName(item, t))
        .replace("{state}", outcomeWord(outcome, t))
    );
  }

  // One entry from its backup and to the place the window was set to. Returns
  // false once the window is gone.
  async function restoreOne(item: BackupItem, withoutRuntime: boolean): Promise<boolean> {
    const choice = choiceFor(item, withoutRuntime);
    if (!choice) return true;
    cancelAsked.current = false;
    mark(item, { is: "running" });
    const res = await fireAndWaitRun({
      kind: "restore",
      matchRun: (r) => r.domain === item.kind && r.target === runTarget(item),
      progressKey: itemProgressKey(item),
      start: async () => {
        const answer = await startRestore(choice);
        const refusal = secretsSentence(t, answer.code) ?? linkRefusalText(t, answer);
        return refusal && !answer.ok ? { ...answer, error: refusal } : answer;
      },
      t,
    });
    if (gone.current) return false;
    const outcome: Outcome =
      res.cancelled || cancelAsked.current
        ? { is: "cancelled" }
        : res.ok
          ? { is: "done" }
          : { is: "failed", error: res.error ?? "", code: res.errorCode };
    if (outcome.is === "cancelled") stopping.current = true;
    mark(item, outcome);
    const { id, index } = batchOf.current;
    const at = index.get(item);
    if (id && at !== undefined) {
      void setRestoreBatchItem(id, at, outcome.is, outcome.is === "failed" ? outcome.error : "", res.runId ?? "").catch(() => undefined);
    }
    return true;
  }

  // Keeping what was asked lets the failed entries be restored again. A
  // restore that cannot be recorded still runs.
  async function recordBatch() {
    batchOf.current = { id: "", index: new Map(ready.map((item, i) => [item, i])) };
    setBatchId("");
    try {
      const made = await createRestoreBatch(
        ready.map((item) =>
          storedItem({
            label: entryName(item, t),
            choice: choiceFor(item, false) as RestoreChoice,
            runTarget: runTarget(item),
            progressKey: itemProgressKey(item),
            outcome: "waiting",
          })
        )
      );
      if (made.ok && made.id) {
        batchOf.current.id = made.id;
        setBatchId(made.id);
      }
    } catch {
      // the restore goes on without a record
    }
  }

  function begin() {
    stopping.current = false;
    setStopAsked(false);
    startedAt.current = Date.now();
    releaseLock.current = holdRunLock();
    setRunning(true);
  }

  function end() {
    clearNotStarted();
    releaseLock.current();
    setRunning(false);
  }

  async function run() {
    const start: Record<string, Outcome> = {};
    for (const item of queue) start[itemProgressKey(item)] = ready.includes(item) ? { is: "waiting" } : { is: "skipped" };
    setOutcomes(start);
    order.current = ready;
    begin();
    await recordBatch();

    for (const [i, item] of ready.entries()) {
      if (stopping.current) break;
      noteNotStarted(ready.slice(i + 1).map((next) => entryName(next, t)));
      if (!(await restoreOne(item, false))) return;
    }
    end();
  }

  async function withoutRuntime(item: BackupItem) {
    order.current = [item];
    begin();
    if (await restoreOne(item, true)) end();
  }

  function held() {
    push(t("restoreMany.held").replace("{stop}", t("restoreMany.stop")), "warn");
    return false;
  }

  const finished = outcomes !== null && !running;
  const results = outcomes ? Object.values(outcomes) : [];
  const ok = results.filter((o) => o.is === "done").length;
  const failed = results.filter((o) => o.is === "failed").length;
  const cancelled = results.filter((o) => o.is === "cancelled").length;
  const left = results.filter((o) => o.is === "waiting").length;
  const summary = [
    t("restoreMany.result").replace("{ok}", String(ok)).replace("{fail}", String(failed)),
    cancelled > 0 ? t("restoreMany.cancelledCount", cancelled) : "",
    left > 0 ? t("restoreMany.notStarted", left) : "",
  ]
    .filter(Boolean)
    .join(" ");

  const originals = ready.filter((item) => whereFor(item, where) === "replace" && !isGone(item)).length;
  const footer = running ? (
    <Button
      label={t("restoreMany.stop")}
      labelKey={null}
      glyph={<IconPause />}
      tone="subtle"
      disabled={stopAsked}
      hint={t("restoreMany.stopHint")}
      onClick={() => {
        if (Date.now() - startedAt.current < DOUBLE_CLICK_MS) return;
        stopping.current = true;
        setStopAsked(true);
      }}
    />
  ) : finished ? (
    <Button label={t("common.close")} labelKey="common.close" glyph={<IconClose />} tone="accent" onClick={onClose} />
  ) : (
    <>
      <Button label={t("common.cancel")} labelKey="common.cancel" tone="subtle" onClick={onClose} />
      {originals > 0 ? (
        <ConfirmButton
          label={`${t("snapshots.restore")} · ${ready.length}`}
          labelKey="snapshots.restore"
          tone="accent"
          glyph={<IconRestore />}
          question={t("restoreMany.replaceAsk", originals)}
          warning={t("restoreMany.replaceWarn")}
          disabled={reading || checking}
          hint={checking ? t("restoreCheck.waiting") : undefined}
          onConfirm={() => void run()}
        />
      ) : (
        <Button
          label={`${t("snapshots.restore")} · ${ready.length}`}
          labelKey="snapshots.restore"
          glyph={<IconRestore />}
          tone="accent"
          disabled={reading || checking || ready.length === 0}
          hint={checking ? t("restoreCheck.waiting") : undefined}
          onClick={() => void run()}
        />
      )}
    </>
  );

  return (
    <InstanceWindow
      title={t("restoreMany.title", items.length)}
      facts={t("restoreMany.hint")}
      footer={footer}
      // The restores are started from here one by one, so the window stays
      // while they run.
      onClose={running ? held : onClose}
    >
      {outcomes === null && (
        <>
          {hasContainers && (
            <Section title={t("restoreMany.containers")}>
              <span data-new="restore-without-data" className="flex">
                <Selector
                  items={[
                    { id: "data", label: t("restoreMany.withData") },
                    { id: "definition", label: t("restoreMany.withoutData"), tip: t("restoreMany.withoutDataHint") },
                  ]}
                  label={t("restoreMany.containers")}
                  select="one"
                  activation="manual"
                  equalWidth
                  active={content}
                  onChange={(id) => setContent(id === "definition" ? "definition" : "data")}
                />
              </span>
            </Section>
          )}

          {takesBackups && (
            <Section title={t("restoreMany.which")}>
              <Selector
                items={[
                  { id: RECOMMENDED, label: t("restoreMany.recommended"), tip: t("restoreMany.recommendedHint") },
                  { id: AT, label: t("restoreMany.at") },
                ]}
                label={t("restoreMany.which")}
                select="one"
                activation="manual"
                equalWidth
                active={mode}
                onChange={(id) => setMode(id === AT ? AT : RECOMMENDED)}
              />
              {mode === AT && times.length > 0 && (
                <SettingRow label={t("restoreMany.atLabel")} hint={t("restoreMany.atHint")} htmlFor="restore-many-at">
                  <SelectField
                    id="restore-many-at"
                    value={String(at)}
                    onChange={(value) => setMomentPick(Number(value))}
                    label={t("restoreMany.atLabel")}
                    options={times.map((time) => ({
                      value: String(time),
                      label: new Date(time * 1000).toLocaleString(dateLocale(lang), { dateStyle: "medium", timeStyle: "short" }),
                    }))}
                    className="rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus"
                  />
                </SettingRow>
              )}
            </Section>
          )}

          {takesBackups && (
            <Section title={t("restoreWindow.where")}>
              <div role="radiogroup" aria-label={t("restoreWindow.where")} className="flex flex-col gap-2">
                <WhereOption
                  where="beside"
                  on={where === "beside"}
                  title={t("restoreWindow.beside")}
                  sub={t("restoreWindow.untouched")}
                  kept={false}
                  disabled={false}
                  onPick={() => setWhere("beside")}
                />
                <WhereOption
                  where="replace"
                  on={where === "replace"}
                  title={t("restoreWindow.replace")}
                  sub={t(backupFirst ? "restoreWindow.replaceSubBackup" : "restoreWindow.replaceSub")}
                  kept={backupFirst}
                  disabled={false}
                  onPick={() => setWhere("replace")}
                />
              </div>
              {where === "replace" && (
                <ToggleRow
                  label={t("restoreWindow.backupFirst")}
                  hint={t("restoreWindow.backupFirstHint")}
                  checked={backupFirst}
                  onChange={setBackupFirst}
                />
              )}
            </Section>
          )}
        </>
      )}

      <Section title={t("restoreMany.entries")}>
        <p role="status" aria-live="polite" className="sr-only">
          {finished ? summary : announcement}
        </p>
        {finished && (
          <p aria-hidden="true" className={`text-sm ${failed > 0 || cancelled > 0 ? "text-statusWarn" : "text-statusOk"}`}>
            {summary}
          </p>
        )}
        {finished && batchId && (
          <RetryFailed
            batchId={batchId}
            labels={items.filter((item) => ["failed", "cancelled"].includes(outcomes?.[itemProgressKey(item)]?.is ?? "")).map((item) => entryName(item, t))}
          />
        )}
        <Rows as="ul">
          {items.map((item) => {
            const key = itemProgressKey(item);
            const plan = plans[key];
            const definition = definitionFor(item);
            return (
              <EntryLine
                key={key}
                item={item}
                timeline={timelines[key]}
                plan={plan}
                flagged={plan && !definition ? snapshotIds(plan.row).some((id) => flaggedIds.has(id)) : false}
                where={where}
                choice={choiceFor(item, false)}
                definition={definition}
                outcome={outcomes?.[key]}
                recreate={recreate[key] === true}
                onRecreate={(yes) => setRecreate((was) => ({ ...was, [key]: yes }))}
                onVerdict={onVerdict}
                cancelledRef={cancelAsked}
                onWithoutRuntime={
                  !running && item.kind === "container" && refusedRuntime(outcomes?.[key]) ? () => void withoutRuntime(item) : undefined
                }
              />
            );
          })}
        </Rows>
      </Section>
    </InstanceWindow>
  );
}
