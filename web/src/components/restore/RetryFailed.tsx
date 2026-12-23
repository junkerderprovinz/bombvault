import { useEffect, useMemo, useRef, useState } from "react";

import { ErrorExplanation } from "../ErrorExplanation";
import { getRestoreBatchForRun, retryRestoreBatch, setRestoreBatchItem, type RestoreBatch, type RetryMissing } from "../../lib/api";
import { fireAndWaitRun } from "../../lib/backupWatch";
import { useT } from "../../lib/i18n";
import { linkRefusalText } from "../../lib/placementCodes";
import { useProgress } from "../../lib/progress";
import { holdRunLock, DOUBLE_CLICK_MS } from "../../lib/restoreMany";
import { secretsSentence } from "../../lib/secretsRefusal";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";
import { Rows } from "../storage/rows";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconPause } from "../glyphs";
import { IconClose, IconRestore } from "../navGlyphs";
import { ProgressBar } from "../ProgressBar";
import { RestoreCancelButton } from "../RestoreCancelButton";
import { OutcomeMark, outcomeWord, type Outcome } from "./restoreOutcome";
import { startRestore } from "./restoreJob";
import { readStored } from "./restoreRetry";

/**
 * useRetryFailed holds what retrying the failed or cancelled entries of a
 * restore of several needs: the button, the server's refusal and the window of
 * the retry. They are returned apart so a host can put the button among its
 * own actions.
 */
export function useRetryFailed(batchId: string, labels: string[]) {
  const { t } = useT();
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<{ error: string; missing: RetryMissing[] } | null>(null);
  const [next, setNext] = useState<RestoreBatch | null>(null);

  async function retry() {
    setBusy(true);
    setRefusal(null);
    try {
      const res = await retryRestoreBatch(batchId);
      if (res.ok && res.batch) setNext(res.batch);
      else setRefusal({ error: res.error ?? t("restoreRetry.failed"), missing: res.missing ?? [] });
    } catch (err) {
      setRefusal({ error: err instanceof Error ? err.message : t("restoreRetry.failed"), missing: [] });
    } finally {
      setBusy(false);
    }
  }

  const button =
    labels.length === 0 ? null : (
      <Button
        label={t("restoreRetry.button").replace("{n}", String(labels.length))}
        labelKey={null}
        glyph={<IconRestore />}
        tone="accent"
        disabled={busy}
        hint={labels.join(", ")}
        onClick={() => void retry()}
      />
    );
  const refused = refusal && (
    <div role="alert" className="flex flex-col gap-1 wrap-break-word">
      <span>{refusal.error}</span>
      {refusal.missing.map((m) => (
        <span key={m.idx}>{`${m.label}: ${m.error}`}</span>
      ))}
    </div>
  );
  const retryWindow = next && <RetryRestoreWindow batch={next} onClose={() => setNext(null)} />;
  return { button, refused, retryWindow, will: labels.length === 0 ? "" : t("restoreRetry.will").replace("{names}", labels.join(", ")) };
}

/**
 * RetryFailed offers to restore the entries of a restore of several that
 * failed or were cancelled, with the choices they were started with. It names
 * them first, and says why when the server refuses.
 */
export function RetryFailed({ batchId, labels }: { batchId: string; labels: string[] }) {
  const { button, refused, retryWindow, will } = useRetryFailed(batchId, labels);
  if (!button) return null;
  return (
    <div data-testid="restore-retry" className="flex flex-col gap-2 rounded-card bg-stone-surface2 px-4 py-3">
      <p className="text-xs text-stone-textMuted wrap-break-word">{will}</p>
      <div>{button}</div>
      {refused && <div className="text-xs text-statusFail">{refused}</div>}
      {retryWindow}
    </div>
  );
}

/**
 * useRetryForRun reads the restore of several a run belonged to and returns
 * the retry of its failed entries, or nothing for a run of any other kind of
 * restore. Pass null to skip the lookup.
 */
export function useRetryForRun(runId: string | null) {
  const [batch, setBatch] = useState<RestoreBatch | null>(null);
  useEffect(() => {
    let live = true;
    setBatch(null);
    if (runId === null) return;
    getRestoreBatchForRun(runId)
      .then((res) => {
        if (live && res.ok && res.batch) setBatch(res.batch);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [runId]);
  const labels = batch ? batch.items.filter((item) => item.outcome === "failed" || item.outcome === "cancelled").map((item) => item.label) : [];
  const retry = useRetryFailed(batch?.id ?? "", labels);
  return { ...retry, isRetry: batch !== null && batch.retryOf !== "" };
}

function Line({ label, outcome, progressKey, inPlace, cancelledRef }: {
  label: string;
  outcome: Outcome;
  progressKey: string;
  inPlace: boolean;
  cancelledRef: { current: boolean };
}) {
  const { t } = useT();
  const live = useProgress()[progressKey];
  return (
    <li data-testid="restore-retry-entry" data-outcome={outcome.is} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-2.5 first:pt-0 last:pb-0">
      <span className="flex min-w-40 flex-1 flex-col gap-1">
        <span className="min-w-0 text-sm font-semibold text-stone-text wrap-anywhere">{label}</span>
        {outcome.is === "running" && (
          <span className="flex w-full max-w-xs flex-col gap-2">
            <ProgressBar percent={live?.percent ?? 0} active inline accessibleName={`${label}: ${t("restoreMany.running")}`} />
            <RestoreCancelButton cancelKey={progressKey} inPlace={inPlace} name={label} t={t} cancelledRef={cancelledRef} />
          </span>
        )}
        {outcome.is === "failed" && (
          <span className="text-xs text-statusFail wrap-break-word">
            <ErrorExplanation reason={outcome.error} code={outcome.code} />
          </span>
        )}
      </span>
      <OutcomeMark outcome={outcome} />
    </li>
  );
}

function Run({ batch, onClose }: { batch: RestoreBatch; onClose: () => void }) {
  const { t } = useT();
  const entries = useMemo(() => batch.items.map((item) => ({ item, stored: readStored(item) })), [batch]);
  const [outcomes, setOutcomes] = useState<Record<number, Outcome>>({});
  const [running, setRunning] = useState(false);
  const [stopAsked, setStopAsked] = useState(false);
  const stopping = useRef(false);
  const startedAt = useRef(0);
  const cancelAsked = useRef(false);
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
    };
  }, []);

  useEffect(() => {
    if (!running) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [running]);

  const started = Object.keys(outcomes).length > 0;
  const finished = started && !running;

  function record(idx: number, outcome: Outcome, runId = "") {
    setOutcomes((was) => ({ ...was, [idx]: outcome }));
    void setRestoreBatchItem(batch.id, idx, outcome.is, outcome.is === "failed" ? outcome.error : "", runId).catch(() => undefined);
  }

  async function run() {
    stopping.current = false;
    setStopAsked(false);
    startedAt.current = Date.now();
    const release = holdRunLock();
    setOutcomes(Object.fromEntries(entries.map((e) => [e.item.idx, { is: "waiting" } as Outcome])));
    setRunning(true);
    try {
      for (const { item, stored } of entries) {
        if (stopping.current) break;
        if (!stored) {
          record(item.idx, { is: "failed", error: t("restoreRetry.unreadable") });
          continue;
        }
        cancelAsked.current = false;
        record(item.idx, { is: "running" });
        const { choice } = stored;
        const res = await fireAndWaitRun({
          kind: "restore",
          matchRun: (r) => r.domain === choice.kind && r.target === stored.runTarget,
          progressKey: stored.progressKey,
          start: async () => {
            const answer = await startRestore(choice);
            const refusal = secretsSentence(t, answer.code) ?? linkRefusalText(t, answer);
            return refusal && !answer.ok ? { ...answer, error: refusal } : answer;
          },
          t,
        });
        if (gone.current) return;
        if (res.cancelled || cancelAsked.current) {
          stopping.current = true;
          record(item.idx, { is: "cancelled" }, res.runId);
        } else record(item.idx, res.ok ? { is: "done" } : { is: "failed", error: res.error ?? "", code: res.errorCode }, res.runId);
      }
    } finally {
      release();
      setRunning(false);
    }
  }

  const failedLabels = entries.filter((e) => ["failed", "cancelled"].includes(outcomes[e.item.idx]?.is ?? "")).map((e) => e.item.label);

  const replaces = entries.filter((e) => e.stored?.choice.where === "replace").length;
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
      {replaces > 0 ? (
        <ConfirmButton
          label={`${t("snapshots.restore")} · ${entries.length}`}
          labelKey="snapshots.restore"
          tone="accent"
          glyph={<IconRestore />}
          question={t("restoreMany.replaceAsk", replaces)}
          warning={t("restoreMany.replaceWarn")}
          onConfirm={() => void run()}
        />
      ) : (
        <Button label={`${t("snapshots.restore")} · ${entries.length}`} labelKey="snapshots.restore" glyph={<IconRestore />} tone="accent" onClick={() => void run()} />
      )}
    </>
  );

  return (
    <InstanceWindow title={t("restoreRetry.title")} facts={t("restoreRetry.hint")} footer={footer} onClose={running ? () => undefined : onClose}>
      <Rows as="ul">
        {entries.map(({ item, stored }) => (
          <Line
            key={item.idx}
            label={item.label}
            outcome={outcomes[item.idx] ?? { is: "waiting" }}
            progressKey={stored?.progressKey ?? ""}
            inPlace={stored?.choice.where === "replace"}
            cancelledRef={cancelAsked}
          />
        ))}
      </Rows>
      {finished && failedLabels.length > 0 && <RetryFailed batchId={batch.id} labels={failedLabels} />}
      <p role="status" aria-live="polite" className="sr-only">
        {finished ? entries.map((e) => `${e.item.label}: ${outcomeWord(outcomes[e.item.idx] ?? { is: "waiting" }, t)}`).join(". ") : ""}
      </p>
    </InstanceWindow>
  );
}

/**
 * RetryRestoreWindow restores the entries of a retry one after the other, the
 * way the window of the first restore did and with the choices it kept. When
 * some fail again they can be retried from here, in a new window.
 */
export function RetryRestoreWindow({ batch, onClose }: { batch: RestoreBatch; onClose: () => void }) {
  return <Run key={batch.id} batch={batch} onClose={onClose} />;
}
