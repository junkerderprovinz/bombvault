// One finding in the list: how bad it is, which item it is about, what
// happened, and what can be done about it. The figures behind it open in a
// window.

import { useState } from "react";
import { watchButtonRowFit } from "@glimstone/core";
import { Link, useNavigate } from "react-router-dom";

import { Badge } from "../Badge";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { glyphFor } from "../glyphFor";
import { IconCompare, IconEye, IconInfo, IconUnlock } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import {
  ANOMALY_SEVERITY_LABEL,
  ANOMALY_STATE_LABEL,
  anomalyEntryName,
  anomalyHoldWarning,
  anomalyItemPath,
  anomalyRestorePath,
  anomalySeverityTone,
  anomalyShortLine,
  anomalyWhere,
  type TranslateAnomaly,
} from "../../lib/anomalies";
import { openedAsPairedPhone, type AnomalyView } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { isolateLtr } from "../../lib/ltrFragments";
import { formatTs } from "../../lib/reltime";
import { useTipBubble } from "../../lib/useTipBubble";
import { FactGlyph } from "../../pages/settings/pairing/pairingArt";
import { findingHasChanges } from "./FindingChanges";
import type { FindingPlace } from "./findingPlace";
import { formatNumber } from "../../lib/numberFormat";

/** Closes findings one way or the other and says whether it went through. */
export type SettleFindings = (list: AnomalyView[], how: "acknowledge" | "expected") => Promise<boolean>;

/** SettleButton closes findings one way or the other. While any of them keeps
 *  old backups it asks on a second press and says what becomes of them. */
export function SettleButton({
  list,
  how,
  t,
  label,
  labelKey,
  hint,
  disabled,
  onSettle,
}: {
  list: AnomalyView[];
  how: "acknowledge" | "expected";
  t: TranslateAnomaly;
  label: string;
  labelKey: string;
  hint?: string;
  disabled?: boolean;
  onSettle: () => void;
}) {
  const warning = anomalyHoldWarning(list, t, openedAsPairedPhone());
  // The glyph guard cannot follow a key held in a prop, so the glyph is picked here.
  const glyph = glyphFor(labelKey);
  if (!warning) {
    return <Button label={label} labelKey={null} glyph={glyph} onClick={onSettle} disabled={disabled} hint={hint} className="glim-btn-wrap" />;
  }
  return (
    <ConfirmButton
      label={label}
      labelKey={null}
      glyph={glyph}
      tone="neutral"
      question={t(how === "expected" ? "anomaly.expectedAsk" : "anomaly.acknowledgeAsk")}
      warning={warning}
      onConfirm={onSettle}
      disabled={disabled}
      hint={hint}
      className="glim-btn-wrap"
    />
  );
}

export function findingWhen(unix: number): string {
  return isolateLtr(formatTs(unix));
}

/** The dump or the dataset a finding is about, beside the item's name. */
export function SeriesTag({ a, t }: { a: AnomalyView; t: TranslateAnomaly }) {
  if (a.scopeKind === "dump") {
    return (
      <Badge tone="neutral" size="small" className="shrink-0">
        {t("anomaly.items.dumpSeries")}
      </Badge>
    );
  }
  if (a.scopeKind !== "zfsds" || !a.part) return null;
  return (
    <span dir="ltr" className="min-w-0 font-mono text-xs text-stone-textSub text-start wrap-anywhere">
      {a.part}
    </span>
  );
}

export function FindingLine({
  a,
  t,
  closed = false,
  lead = false,
  siblings,
  place,
  onSettle,
  onRelease,
  onDetails,
}: {
  a: AnomalyView;
  t: TranslateAnomaly;
  /** Where a finding about a disk leads. */
  place?: FindingPlace;
  /** A settled or resolved finding, which offers its details and nothing else. */
  closed?: boolean;
  /** The first finding of the list, whose way out is the page's one filled button. */
  lead?: boolean;
  /** Every finding of the same item in the list, on the first of several. */
  siblings?: AnomalyView[];
  onSettle?: SettleFindings;
  /** Ends the hold a finding settled on a paired phone keeps. */
  onRelease?: (a: AnomalyView) => void;
  onDetails: (compare: boolean) => void;
}) {
  const { lang } = useT();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);

  const name = place?.name ?? anomalyEntryName(a, t);
  const namePath = a.targetId ? anomalyItemPath(a) : place?.name ? place.path : undefined;
  const restorePath = a.severity === "critical" ? anomalyRestorePath(a) : null;
  const recovered = a.severity === "critical" && a.recoveredAt > 0;
  const closedAt = a.ackedAt || a.resolvedAt;

  async function settle(list: AnomalyView[], how: "acknowledge" | "expected") {
    if (!onSettle) return;
    setBusy(true);
    try {
      await onSettle(list, how);
    } finally {
      setBusy(false);
    }
  }

  const facts = closed
    ? [
        closedAt > 0 && t("anomaly.closedAt").replace("{date}", findingWhen(closedAt)),
        a.ackNote && `${t("anomaly.noteLabel")}: ${a.ackNote}`,
      ]
    : [
        anomalyWhere(a, t),
        a.occurrences > 1 && t("anomaly.occurrences", a.occurrences),
        a.lastGood &&
          t("anomaly.figure")
            .replace("{label}", t("anomaly.detail.lastGood"))
            .replace("{value}", findingWhen(a.lastGood.at)),
      ];

  return (
    <li
      id={`finding-${a.id}`}
      className="flex min-w-0 scroll-mt-10 flex-col gap-1.5 py-3 first:pt-0 last:pb-0"
    >
      <div className="flex flex-wrap items-center gap-2">
        {closed && (
          <Badge tone={a.state === "resolved" ? "ok" : "neutral"} size="small" className="shrink-0">
            {t(ANOMALY_STATE_LABEL[a.state])}
          </Badge>
        )}
        <Badge tone={anomalySeverityTone(a.severity)} size="small" className="shrink-0">
          {t(ANOMALY_SEVERITY_LABEL[a.severity])}
        </Badge>
        {namePath ? (
          <Link
            to={namePath}
            className="min-w-0 text-title font-semibold text-stone-text hover:text-accentText hover:underline wrap-anywhere"
          >
            {name}
          </Link>
        ) : (
          <span className="min-w-0 text-title font-semibold text-stone-text wrap-anywhere">{name}</span>
        )}
        <SeriesTag a={a} t={t} />
        {recovered && !closed && (
          <span className="inline-flex shrink-0 items-center gap-1">
            <Badge tone="ok" size="small">
              {t("anomaly.recovered")}
            </Badge>
            <InfoBubble tip={t("anomaly.recoveredHint").replace("{date}", findingWhen(a.recoveredAt))} />
          </span>
        )}
        {a.retentionHeld && <HeldMark tip={t(closed ? "anomaly.holdKept" : "anomaly.retentionPaused")} />}
        <span className="ms-auto shrink-0 text-subline text-stone-textMuted">{findingWhen(a.lastSeenAt)}</span>
      </div>

      <p className="text-sm text-stone-text wrap-anywhere">{anomalyShortLine(a, t, lang).text}</p>
      <p className="text-subline text-stone-textMuted wrap-anywhere">{facts.filter(Boolean).join(" · ")}</p>
      {closed && a.stillPresent && <p className="text-subline text-stone-textMuted">{t("anomaly.stillPresent")}</p>}

      <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2">
        <span className="flex flex-wrap items-center gap-2 max-sm:w-full">
          {!closed && onSettle && (
            <>
              <SettleButton
                list={[a]}
                how="acknowledge"
                t={t}
                label={t("anomaly.action.acknowledge")}
                labelKey="anomaly.action.acknowledge"
                onSettle={() => void settle([a], "acknowledge")}
                disabled={busy}
                hint={t("anomaly.acknowledgeHint")}
              />
              {a.expectable && (
                <SettleButton
                  list={[a]}
                  how="expected"
                  t={t}
                  label={t("anomaly.action.expected")}
                  labelKey="anomaly.action.expected"
                  onSettle={() => void settle([a], "expected")}
                  disabled={busy}
                  hint={t("anomaly.expectedHint")}
                />
              )}
              {siblings && (
                <SettleButton
                  list={siblings}
                  how="acknowledge"
                  t={t}
                  label={t("anomaly.action.acknowledgeAll").replace("{n}", formatNumber(siblings.length))}
                  labelKey="anomaly.action.acknowledgeAll"
                  onSettle={() => void settle(siblings, "acknowledge")}
                  disabled={busy}
                />
              )}
            </>
          )}
          {closed && a.retentionHeld && onRelease && (
            <ConfirmButton
              label={t("anomaly.action.release")}
              labelKey="anomaly.action.release"
              glyph={<IconUnlock />}
              tone="neutral"
              question={t("anomaly.releaseAsk")}
              warning={t("anomaly.releaseWarn").replace("{name}", () => anomalyEntryName(a, t))}
              onConfirm={() => onRelease(a)}
              className="glim-btn-wrap"
            />
          )}
        </span>
        <span ref={watchButtonRowFit} className="glim-button-row gap-2 max-sm:w-full">
          <Button
            label={t("fleet.details")}
            labelKey="fleet.details"
            glyph={<IconInfo />}
            onClick={() => onDetails(false)}
            className="glim-btn-wrap"
          />
          {!closed && restorePath && a.lastGood ? (
            <Button
              label={t("anomaly.action.restoreLastGood").replace("{date}", findingWhen(a.lastGood.at))}
              labelKey="anomaly.action.restoreLastGood"
              tone={lead ? "accent" : "neutral"}
              onClick={() => navigate(restorePath)}
              className="glim-btn-wrap"
            />
          ) : !closed && findingHasChanges(a) ? (
            <Button
              label={t("anomaly.changes.title")}
              labelKey="anomaly.changes.title"
              glyph={<IconCompare />}
              tone={lead ? "accent" : "neutral"}
              onClick={() => onDetails(true)}
              className="glim-btn-wrap"
            />
          ) : (
            !closed &&
            place && (
              <Button
                label={t("anomaly.openLocation")}
                labelKey="anomaly.openLocation"
                glyph={<IconEye />}
                tone={lead ? "accent" : "neutral"}
                onClick={() => navigate(place.path)}
                className="glim-btn-wrap"
              />
            )
          )}
        </span>
      </div>
    </li>
  );
}

/** The lock on a finding that keeps old backups of its series from being
 *  deleted, with what that means in its bubble. */
export function HeldMark({ tip }: { tip: string }) {
  const bubble = useTipBubble(tip);
  return (
    <>
      <span
        ref={bubble.ref}
        tabIndex={0}
        aria-label={tip}
        aria-describedby={bubble.describedBy}
        {...bubble.handlers}
        className="inline-flex flex-none cursor-help rounded-pill text-stone-textMuted focus-visible:outline-solid focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-(--focus-ring) [&>svg]:mt-0"
      >
        <FactGlyph kind="lock" />
      </span>
      {bubble.bubble}
    </>
  );
}
