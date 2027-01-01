// RepairWindow takes a section's damaged backups through the repair: what it
// does before it starts, its steps while it works, and the two questions it
// asks before it deletes anything.
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { AnomalyWindow } from "../../components/anomalies/AnomalyWindow";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { ErrorExplanation } from "../../components/ErrorExplanation";
import { ProgressBar } from "../../components/ProgressBar";
import { StepMark } from "../../components/StepMark";
import { countProgressText, type ResolveName } from "../../lib/activityLog";
import { explainedError, startRepair, stopRepair, type DamagedPlace, type OffsiteDomain, type Repair, type RepairAnswer, type RepairStage } from "../../lib/api";
import type { TranslationKey, useT } from "../../lib/i18n";
import { useProgress } from "../../lib/progress";
import { DOMAIN_LABEL } from "../../lib/sectionLabels";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import type { Repairs } from "../../lib/useRepairs";

type T = ReturnType<typeof useT>["t"];

type Step = "read" | "save" | "backup" | "trim" | "copy" | "verify";

const STEP_LABEL: Record<Step, TranslationKey> = {
  read: "repair.step.read",
  save: "repair.step.save",
  backup: "repair.step.backup",
  trim: "repair.step.trim",
  copy: "repair.step.copy",
  verify: "repair.step.verify",
};

const LOCAL_STEPS: Step[] = ["read", "save", "backup", "trim", "verify"];
const OFFSITE_STEPS: Step[] = ["read", "save", "trim", "copy", "verify"];

const STEP_OF: Partial<Record<RepairStage, Step>> = {
  index: "read",
  read: "read",
  "ask-remove": "save",
  remove: "save",
  backup: "backup",
  preview: "trim",
  "ask-trim": "trim",
  trim: "trim",
  copy: "copy",
  verify: "verify",
};

const ENDED: ReadonlySet<RepairStage> = new Set(["done", "stuck"]);

function Steps({ repair, t }: { repair: Repair; t: T }) {
  const progress = useProgress()[`repair:${repair.domain}`];
  const resolveName: ResolveName = (key, params, count) => {
    let s = t(key as TranslationKey, count);
    for (const [name, value] of Object.entries(params ?? {})) s = s.split(`{${name}}`).join(value);
    return s;
  };
  const steps = repair.source === "local" ? LOCAL_STEPS : OFFSITE_STEPS;
  const at = steps.indexOf(STEP_OF[repair.stage === "failed" ? (repair.failedAt ?? "read") : repair.stage] ?? "read");
  return (
    <ol className="flex flex-col gap-3">
      {steps.map((step, i) => (
        <li key={step} aria-current={i === at ? "step" : undefined} className="flex items-center gap-3">
          <StepMark n={i + 1} state={i < at ? "done" : i === at ? "next" : "open"} />
          <span className="flex min-w-0 flex-1 flex-col gap-1">
            <span className={`text-sm ${i === at ? "font-semibold text-stone-text" : "text-stone-textSub"}`}>{t(STEP_LABEL[step])}</span>
            {i === at && repair.running && (
              <ProgressBar
                inline
                active
                percent={progress?.active ? progress.percent : 0}
                label={progress?.active ? countProgressText(resolveName, progress) : undefined}
                accessibleName={t(STEP_LABEL[step])}
              />
            )}
          </span>
        </li>
      ))}
    </ol>
  );
}

function Question({ repair, t }: { repair: Repair; t: T }) {
  const text = "text-sm text-stone-text";
  if (repair.stage === "ask-remove") {
    return (
      <div className="flex flex-col gap-2">
        {repair.packs > 0 && <p className={text}>{t("repair.askPacks", repair.packs)}</p>}
        {repair.snapshots > 0 && <p className={text}>{t("repair.askSnapshots", repair.snapshots)}</p>}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      {repair.notBackedUp.length > 0 && (
        <p className={text}>{t("repair.notBackedUp").replace("{names}", () => repair.notBackedUp.join(", "))}</p>
      )}
      {repair.shortened > 0 && <p className={text}>{t("repair.askShortened", repair.shortened)}</p>}
      {repair.lost.length > 0 && (
        <ul className="flex max-h-48 flex-col gap-1 overflow-y-auto text-xs text-stone-textSub" tabIndex={0} aria-label={t("repair.lostFiles")}>
          {repair.lost.map((path) => (
            <li key={path} className="wrap-break-word">
              <bdi dir="ltr">{path}</bdi>
            </li>
          ))}
          {repair.lostMore > 0 && <li>{t("repair.lostMore", repair.lostMore)}</li>}
        </ul>
      )}
      {repair.gone > 0 && <p className={text}>{t("repair.askGone", repair.gone)}</p>}
    </div>
  );
}

export function RepairWindow({ place, found, t, onClose }: { place: DamagedPlace; found: Repairs; t: T; onClose: () => void }) {
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const [busy, setBusy] = useState(false);
  const { reload } = found;
  const repair = found.repairs.find((r) => r.domain === place.domain && r.source === place.source);
  const ended = repair !== undefined && ENDED.has(repair.stage);

  // The overview reads the section's verdict again once the repair is over.
  useEffect(() => {
    if (ended) window.dispatchEvent(new Event("bv:settings-changed"));
  }, [ended]);

  async function send(call: () => ReturnType<typeof startRepair>) {
    setBusy(true);
    try {
      const r = await call();
      if (!r.ok && !ownLogin.handled(r)) push(r.error ?? t("repair.refused"), "fail");
    } catch (err) {
      push(explainedError(err) ?? t("repair.refused"), "fail");
    }
    await reload();
    setBusy(false);
  }
  const answer = (a?: RepairAnswer) => void send(() => startRepair(place.domain, place.source, a));

  function close() {
    onClose();
    if (ended) void stopRepair(place.domain, place.source).then(reload, () => undefined);
  }

  const section = t(DOMAIN_LABEL[place.domain as OffsiteDomain]);
  const title = place.name
    ? t("repair.titleAt").replace("{section}", () => section).replace("{place}", () => place.name)
    : t("repair.title").replace("{section}", () => section);

  const stop = repair && !ended && (
    <ConfirmButton label={t("repair.stop")} labelKey="repair.stop" question={t("repair.stopAsk")} warning={t("repair.stopHint")} disabled={busy} onConfirm={() => void send(() => stopRepair(place.domain, place.source))} />
  );
  const remove = (a: RepairAnswer) => (
    <ConfirmButton label={t("repair.remove")} labelKey="repair.remove" verb="remove" tone="accent" disabled={busy} onConfirm={() => answer(a)} />
  );

  function actions() {
    if (!repair) return <Button label={t("repair.button")} labelKey="repair.button" tone="accent" busy={busy} disabled={busy} onClick={() => answer()} />;
    if (ended) return undefined;
    if (repair.stage === "ask-remove") return <>{stop}{remove("remove")}</>;
    if (repair.stage === "ask-trim") {
      return <>{stop}{repair.notBackedUp.length > 0 && <Button label={t("repair.backup")} labelKey="repair.backup" tone="neutral" busy={busy} disabled={busy} onClick={() => answer("backup")} />}{remove("trim")}</>;
    }
    return repair.running ? stop : <>{stop}<Button label={t("repair.again")} labelKey="repair.again" tone="accent" busy={busy} disabled={busy} onClick={() => answer("again")} /></>;
  }

  function body() {
    const text = "text-sm text-stone-text";
    if (!repair) {
      const local = place.source === "local";
      return (
        <>
          <p className={text}>{t(local ? "repair.intro" : "repair.introOffsite")}</p>
          {local && <p className={text}>{t("repair.disk")}</p>}
          <p className={text}>{t("repair.time")}</p>
        </>
      );
    }
    if (repair.stage === "done") return <p className={text}>{t("repair.done")}</p>;
    if (repair.stage === "stuck") {
      return (
        <p className={text}>
          {t("repair.stuck")}{" "}
          <Link to="/storage" className="underline">
            {t("errorCode.goTo").replace("{place}", t("storage.title"))}
          </Link>
        </p>
      );
    }
    return (
      <>
        <Steps repair={repair} t={t} />
        {(repair.stage === "ask-remove" || repair.stage === "ask-trim") && <Question repair={repair} t={t} />}
        {repair.stage === "failed" && <ErrorExplanation reason={repair.error} code={repair.errorCode} as="p" className="text-sm text-statusFail" />}
        {!repair.running && STEP_OF[repair.stage] && !repair.stage.startsWith("ask-") && <p className={text}>{t("repair.brokenOff")}</p>}
      </>
    );
  }

  return (
    <AnomalyWindow title={title} onClose={close} actions={actions()}>
      {body()}
      {ownLogin.dialog}
    </AnomalyWindow>
  );
}
