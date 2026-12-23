import { useEffect, useMemo, useState } from "react";

import { cancelClone, cloneJob, planClone, startClone, type CloneAsk, type ClonePlan, type Disk, type RestoreJob } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { useT, type TranslationKey } from "../../lib/i18n";
import { Card, ToggleRow } from "../../pages/settings/shared";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { Note } from "../entry/Note";
import { IconBack, IconForward } from "../glyphs";
import { IconCheck, IconRestore } from "../navGlyphs";
import { StepBar } from "../restore/StepBar";
import { DiskRow } from "./DiskRow";
import { PartitionBar } from "./PartitionBar";
import { PlanRows, Progress, UNFILLED, type Phase, type WizardPlace } from "./RestoreWizard";

const STEPS: TranslationKey[] = ["disks.clone.step.source", "disks.clone.step.target", "disks.clone.step.check", "disks.clone.step.copy"];

const PHASES: Phase[] = [
  { id: "write", label: "disks.clone.phase.copy" },
  { id: "boot", label: "disks.phase.boot" },
  { id: "done", label: "disks.phase.done" },
];

const POLL_MS = 1000;

const REFUSAL: Record<string, TranslationKey> = {
  "clone-same": "disks.clone.refused.same",
  "target-system": "disks.clone.refused.system",
  stick: "disks.refuse.stick",
  "target-too-small": "disks.clone.refused.small",
  small: "disks.clone.refused.small",
  changed: "disks.startRefused.changed",
  "in-use": "disks.startRefused.inUse",
  busy: "disks.startRefused.busy",
  "not-found": "disks.startRefused.notFound",
  disk: "disks.startRefused.notFound",
  "needs-rescue": "disks.startRefused.needsRescue",
  "admins-only": "disks.refuse.adminsOnly",
};

const FINISHED: RestoreJob["phase"][] = ["done", "failed", "cancelled"];

function Fact({ name, value }: { name: string; value: string }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{name}</dt>
      <dd className="text-sm font-semibold text-stone-text" dir="ltr">
        {value}
      </dd>
    </div>
  );
}

/**
 * CloneWizard copies one disk straight onto another in four steps: the disk to
 * copy, the disk that gets the copy, a check that shows the target's model,
 * size and serial number, and the copy with its progress and a cancel. The
 * target is erased, so the check ends in a button that asks for a second click.
 */
export function CloneWizard({ place, disks, nextHue, onFinish }: { place: WizardPlace; disks: Disk[]; nextHue: () => number; onFinish: () => void }) {
  const { t } = useT();
  const [step, setStep] = useState(1);
  const [reach, setReach] = useState(1);
  const [sourceId, setSourceId] = useState("");
  const [targetId, setTargetId] = useState("");
  const [grow, setGrow] = useState(true);
  const [plan, setPlan] = useState<{ ask: CloneAsk; plan?: ClonePlan; reason?: string; error?: string } | null>(null);
  const [refused, setRefused] = useState<string | null>(null);
  const [job, setJob] = useState<RestoreJob | null>(null);

  const source = disks.find((d) => d.id === sourceId);
  const target = disks.find((d) => d.id === targetId);
  const bigger = !!source && !!target && target.bytes > source.bytes * 1.02;
  const ask: CloneAsk | null = useMemo(() => (source && target ? { source: source.id, target: target.id, grow: bigger && grow } : null), [source, target, bigger, grow]);
  const answer = plan && plan.ask === ask ? plan : null;

  useEffect(() => {
    if (!ask || step !== 3) return;
    let alive = true;
    planClone(ask)
      .then((res) => alive && setPlan({ ask, plan: res.plan, reason: res.reason, error: res.error }))
      .catch(() => alive && setPlan({ ask }));
    return () => {
      alive = false;
    };
  }, [ask, step]);

  useEffect(() => {
    if (!job || FINISHED.includes(job.phase)) return;
    const timer = setTimeout(() => {
      cloneJob(job.id)
        .then((res) => res.ok && setJob(res.job))
        .catch(() => undefined);
    }, POLL_MS);
    return () => clearTimeout(timer);
  }, [job]);

  function go(next: number) {
    setStep(next);
    setReach((r) => Math.max(r, next));
  }

  function sourceRefusal(d: Disk): string | undefined {
    return place === "stick" && d.system ? t("disks.refuse.stick") : undefined;
  }

  function targetRefusal(d: Disk): string | undefined {
    if (d.id === sourceId) return t("disks.clone.refuse.same");
    if (d.system) return t(place === "stick" ? "disks.refuse.stick" : "disks.refuse.running");
    if (source && d.bytes < source.bytes) return t("disks.clone.refuse.small").replace("{size}", humanBytes(source.bytes));
    return undefined;
  }

  async function start() {
    if (!ask) return;
    const res = await startClone(ask).catch(() => null);
    if (!res?.ok || !res.job) {
      const key = REFUSAL[res?.reason ?? ""];
      setRefused(key ? t(key) : t("disks.clone.refused.other").replace("{error}", res?.error ?? ""));
      return;
    }
    setRefused(null);
    setJob(res.job);
    go(4);
  }

  const writing = job !== null;
  const hue = nextHue();
  const running = !!job && !FINISHED.includes(job.phase);
  const names = { source: source?.model ?? "", target: target?.model ?? "" };

  if (disks.length < 2 && !writing) {
    return (
      <Card title={t("disks.clone.title")} hueIndex={hue}>
        <Note tone="warn">{t("disks.clone.needTwo")}</Note>
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-6 md:gap-10">
      <div className="max-w-3xl" data-clone-wizard>
        <StepBar steps={STEPS.map((s) => t(s))} current={step} reach={writing ? 4 : Math.min(reach, 3)} label={t("disks.clone.title")} onGo={(n) => !writing && go(n)} />
      </div>

      {step === 1 && (
        <Card
          title={t("disks.clone.step.source")}
          hint={t("disks.clone.sourceHint")}
          hueIndex={hue}
          foot={<Button label={t("disks.next")} labelKey="disks.next" glyph={<IconForward />} tone="accent" onClick={() => go(2)} disabled={!source || !!sourceRefusal(source)} />}
        >
          <div role="radiogroup" aria-label={t("disks.clone.step.source")} className="flex flex-col gap-1" data-spot="clone-source">
            {disks.map((d) => (
              <DiskRow
                key={d.id}
                disk={d}
                radio
                picked={sourceId === d.id}
                refusal={sourceRefusal(d)}
                onPick={() => {
                  setSourceId(d.id);
                  if (targetId === d.id) setTargetId("");
                }}
              />
            ))}
          </div>
        </Card>
      )}

      {step === 2 && (
        <Card
          title={t("disks.clone.step.target")}
          hint={t("disks.clone.targetHint")}
          hueIndex={hue}
          foot={
            <>
              <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={() => go(1)} />
              <Button label={t("disks.next")} labelKey="disks.next" glyph={<IconForward />} tone="accent" onClick={() => go(3)} disabled={!target || !!targetRefusal(target)} />
            </>
          }
        >
          <div role="radiogroup" aria-label={t("disks.clone.step.target")} className="flex flex-col gap-1" data-spot="clone-target">
            {disks.map((d) => (
              <DiskRow key={d.id} disk={d} radio picked={targetId === d.id} refusal={targetRefusal(d)} onPick={() => setTargetId(d.id)} />
            ))}
          </div>
        </Card>
      )}

      {step === 3 && source && target && (
        <Card
          title={t("disks.clone.step.check")}
          hint={t("disks.clone.checkHint")}
          hueIndex={hue}
          foot={
            <>
              <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={() => go(2)} />
              <ConfirmButton
                label={t("disks.clone.start")}
                labelKey="disks.clone.start"
                tone="accent"
                glyph={<IconRestore />}
                verb="wipe"
                disabled={!answer?.plan}
                className={refused !== null ? "glim-shake" : ""}
                onConfirm={() => void start()}
              />
            </>
          }
        >
          <section className="flex flex-col gap-3" data-spot="clone-target-facts">
            <h3 className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.clone.targetFacts")}</h3>
            <dl className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <Fact name={t("disks.clone.model")} value={target.model} />
              <Fact name={t("disks.clone.size")} value={humanBytes(target.bytes)} />
              <Fact name={t("disks.clone.serial")} value={target.serial || "-"} />
            </dl>
          </section>
          {answer?.plan && (
            <>
              <PartitionBar disk={{ bytes: target.bytes, partitions: answer.plan.steps.map((s) => ({ ...s.partition, bytes: s.bytes })) }} />
              <PlanRows steps={answer.plan.steps} />
              <ul data-spot="clone-dry-run" className="flex list-disc flex-col gap-1.5 ps-5 text-sm text-stone-text marker:text-stone-textMuted">
                <li>{t("disks.clone.plan.copy").replace("{source}", source.model).replace("{target}", target.model)}</li>
                <li>
                  {t("disks.plan.write").replace("{size}", humanBytes(answer.plan.writeBytes))} {t("disks.plan.minutes", answer.plan.minutes)}
                </li>
                {answer.plan.steps.some((s) => s.action === "grow") && <li>{t("disks.plan.grow")}</li>}
                {answer.plan.steps.some((s) => s.action === "move") && <li>{t("disks.plan.move")}</li>}
              </ul>
            </>
          )}
          {answer && !answer.plan && answer.error && <Note tone="warn">{REFUSAL[answer.reason ?? ""] ? t(REFUSAL[answer.reason ?? ""]) : t("disks.clone.refused.other").replace("{error}", answer.error)}</Note>}
          {bigger && <ToggleRow label={t("disks.grow")} hint={t("disks.growHint")} checked={grow} onChange={setGrow} hueIndex={0} />}
          <Note tone="fail">{t("disks.clone.erase").replace("{target}", target.model)}</Note>
          {refused && (
            <p role="alert" className="text-sm text-statusFail">
              {refused}
            </p>
          )}
        </Card>
      )}

      {step === 4 && job && (
        <Card
          title={t(job.phase === "done" ? "disks.phase.done" : "disks.clone.step.copy")}
          hueIndex={hue}
          foot={
            job.phase === "done" ? (
              <Button label={t(place === "stick" ? "rescue.restart" : "common.done")} labelKey={null} glyph={<IconCheck />} tone="accent" onClick={onFinish} />
            ) : job.phase === "failed" || job.phase === "cancelled" ? (
              <Button
                label={t("common.back")}
                labelKey="common.back"
                glyph={<IconBack />}
                tone="subtle"
                onClick={() => {
                  setJob(null);
                  go(3);
                }}
              />
            ) : (
              <Button label={t("disks.clone.cancel")} labelKey="disks.clone.cancel" tone="neutral" onClick={() => void cancelClone(job.id).catch(() => undefined)} />
            )
          }
        >
          {job.phase === "failed" && <Note tone="fail">{t("disks.clone.failed").replace("{error}", job.error ?? "")}</Note>}
          {job.phase === "cancelled" && <Note tone="warn">{t("disks.clone.cancelled").replace("{target}", names.target)}</Note>}
          {job.phase !== "failed" && job.phase !== "cancelled" && <Progress job={job} phases={PHASES} />}
          {job.phase === "done" && (
            <div className="flex flex-col gap-2" data-spot="clone-done">
              <p className="text-sm text-stone-text">{t(place === "stick" ? "disks.clone.doneStick" : "disks.clone.done").replace("{target}", names.target).replace("{source}", names.source)}</p>
              <Note tone="warn">{t("disks.clone.doneIds")}</Note>
              {job.unfilled?.map((u) => (
                <Note key={u.name} tone="warn">
                  {t(UNFILLED[u.why]).replace("{name}", u.name)}
                </Note>
              ))}
            </div>
          )}
          {running && <p className="text-xs text-stone-textMuted">{t(place === "stick" ? "disks.keepStick" : "disks.keepApp")}</p>}
        </Card>
      )}
    </div>
  );
}
