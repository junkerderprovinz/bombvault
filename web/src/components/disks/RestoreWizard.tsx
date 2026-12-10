import { useEffect, useMemo, useState } from "react";

import {
  fitsOn,
  nameToType,
  planRestore,
  restoreJob,
  startRestore,
  type Disk,
  type DiskImage,
  type DiskSet,
  type PlanStep,
  type RestoreAsk,
  type RestoreJob,
  type RestorePlan,
} from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { useT, type TranslationKey } from "../../lib/i18n";
import { formatDuration, formatRecent } from "../../lib/reltime";
import { Card, ToggleRow } from "../../pages/settings/shared";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { Choice, Choices } from "../entry/Choice";
import { Note } from "../entry/Note";
import { IconBack, IconForward } from "../glyphs";
import { IconCheck, IconRestore } from "../navGlyphs";
import { ProgressBar } from "../ProgressBar";
import { StepBar } from "../restore/StepBar";
import { Rows } from "../storage/rows";
import { DiskRow, FIELD } from "./DiskRow";
import { PartitionBar, partitionName } from "./PartitionBar";

/** Where the wizard runs: in the app on the running computer, or on the
 *  rescue stick, which may write the disk the computer starts from. */
export type WizardPlace = "app" | "stick";

const STEPS: TranslationKey[] = ["disks.step.image", "disks.step.target", "disks.step.layout", "disks.step.check", "disks.step.write"];

const ACTION_LABEL: Record<PlanStep["action"], TranslationKey> = {
  write: "disks.action.write",
  grow: "disks.action.grow",
  move: "disks.action.move",
};

const POLL_MS = 1000;

const UNFILLED: Record<NonNullable<RestoreJob["unfilled"]>[number]["why"], TranslationKey> = {
  "not-here": "disks.unfilled.notHere",
  unsafe: "disks.unfilled.unsafe",
  failed: "disks.unfilled.failed",
};

function refusalOf(disk: Disk, source: Disk | undefined, place: WizardPlace, t: (key: TranslationKey) => string): string | undefined {
  if (disk.system) return t(place === "stick" ? "disks.refuse.stick" : "disks.refuse.running");
  if (source && !fitsOn(source, disk)) return t("disks.refuse.small").replace("{size}", humanBytes(source.bytes));
  return undefined;
}

function Foot({ back, next, nextDisabled }: { back?: () => void; next?: () => void; nextDisabled?: boolean }) {
  const { t } = useT();
  return (
    <>
      {back && <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={back} />}
      {next && <Button label={t("disks.next")} labelKey="disks.next" glyph={<IconForward />} tone="accent" onClick={next} disabled={nextDisabled} />}
    </>
  );
}

function PlanRows({ plan }: { plan: RestorePlan }) {
  const { t } = useT();
  return (
    <ul className="flex flex-col" data-plan>
      {plan.steps.map((s) => (
        <li key={s.partition.id} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5 border-t border-stone-border py-2 first:border-t-0 sm:grid-cols-[minmax(0,1fr)_auto_11rem]">
          <span className="min-w-0 text-sm font-medium text-stone-text">{partitionName(s.partition, t)}</span>
          <Badge tone={s.action === "write" ? "neutral" : "active"} size="small">
            {t(ACTION_LABEL[s.action])}
          </Badge>
          <span className="text-xs tabular-nums text-stone-textSub sm:text-end">
            {s.bytes === s.partition.bytes ? humanBytes(s.bytes) : `${humanBytes(s.partition.bytes)} → ${humanBytes(s.bytes)}`}
          </span>
        </li>
      ))}
    </ul>
  );
}

const START_REFUSAL: Record<string, TranslationKey> = {
  name: "disks.startRefused.name",
  changed: "disks.startRefused.changed",
  "in-use": "disks.startRefused.inUse",
  busy: "disks.startRefused.busy",
};

const PHASES: { id: RestoreJob["phase"]; label: TranslationKey }[] = [
  { id: "write", label: "disks.phase.write" },
  { id: "boot", label: "disks.phase.boot" },
  { id: "done", label: "disks.phase.done" },
];

function Progress({ job }: { job: RestoreJob }) {
  const { t } = useT();
  const at = PHASES.findIndex((p) => p.id === job.phase);
  return (
    <ol className="flex flex-col gap-3" data-restore-phase={job.phase}>
      {PHASES.map((p, i) => {
        const done = i < at || job.phase === "done";
        const now = i === at && job.phase !== "done";
        return (
          <li key={p.id} className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className={`mt-0.5 inline-flex h-6 w-6 flex-none items-center justify-center rounded-full text-xs font-semibold [&_svg]:h-3.5 [&_svg]:w-3.5 ${
                done ? "bg-statusOkBg text-statusOk" : now ? "bg-accent text-accentContrast" : "bg-stone-surface3 text-stone-textSub"
              }`}
            >
              {done ? <IconCheck /> : i + 1}
            </span>
            <span className="flex min-w-0 flex-1 flex-col gap-1.5">
              <span className={`text-sm font-semibold ${now || done ? "text-stone-text" : "text-stone-textMuted"}`}>{t(p.label)}</span>
              {now && p.id === "write" && (
                <>
                  <ProgressBar percent={job.done * 100} active inline accessibleName={t(p.label)} />
                  <span className="text-xs tabular-nums text-stone-textSub">
                    {t("disks.written").replace("{done}", humanBytes(job.writtenBytes)).replace("{total}", humanBytes(job.totalBytes))}
                    {job.leftSeconds > 0 && ` · ${t("disks.timeLeft").replace("{time}", formatDuration(job.leftSeconds))}`}
                  </span>
                </>
              )}
              {now && p.id === "boot" && (
                <>
                  <ProgressBar percent={job.done * 100} active inline accessibleName={t(p.label)} />
                  <span className="text-xs text-stone-textSub">{t("disks.phase.bootText")}</span>
                </>
              )}
            </span>
          </li>
        );
      })}
    </ol>
  );
}

/**
 * RestoreWizard writes an image back onto a disk in five steps: the image and
 * its state, the target disk, how the partitions land on it, a plan to check
 * with the disk's name typed in, and the writing with the boot repair. Nothing
 * touches a disk before the name matches.
 */
export function RestoreWizard({
  place,
  sets,
  loadImages,
  disks,
  startSet,
  startImage,
  nextHue,
  onFinish,
}: {
  place: WizardPlace;
  sets: DiskSet[];
  loadImages: (set: DiskSet) => Promise<DiskImage[]>;
  /** The disks the image can go onto. */
  disks: Disk[];
  startSet?: string;
  startImage?: string;
  nextHue: () => number;
  onFinish: () => void;
}) {
  const { t, lang } = useT();
  const [step, setStep] = useState(1);
  const [reach, setReach] = useState(1);
  const [setId, setSetId] = useState(startSet && sets.some((s) => s.id === startSet) ? startSet : (sets[0]?.id ?? ""));
  const [images, setImages] = useState<DiskImage[]>([]);
  const [imageId, setImageId] = useState(startImage ?? "");
  const [target, setTarget] = useState("");
  const set = sets.find((s) => s.id === setId);
  const [grow, setGrow] = useState(true);
  const [quick, setQuick] = useState(true);
  const [noTpm, setNoTpm] = useState(set?.noTpm ?? false);
  const [plan, setPlan] = useState<RestorePlan | null>(null);
  const [typed, setTyped] = useState("");
  const [refused, setRefused] = useState<string | null>(null);
  const [job, setJob] = useState<RestoreJob | null>(null);

  useEffect(() => {
    if (!set) return;
    let alive = true;
    void loadImages(set).then((list) => {
      if (!alive) return;
      setImages(list);
      setImageId((id) => (list.some((i) => i.id === id) ? id : (list[0]?.id ?? "")));
    });
    setNoTpm(set.noTpm);
    return () => {
      alive = false;
    };
  }, [set, loadImages]);

  const image = images.find((i) => i.id === imageId);
  const source = image?.disks[0];
  const targetDisk = disks.find((d) => d.id === target);
  const same = !!targetDisk && !!source && targetDisk.serial === source.serial;
  const bigger = !!targetDisk && !!source && targetDisk.bytes > source.bytes * 1.02;
  const windows = !!source?.partitions.some((p) => p.role === "windows");
  const ask: RestoreAsk | null = useMemo(
    () =>
      image && source && targetDisk
        ? {
            image: image.id,
            source: source.id,
            target: targetDisk.id,
            grow: bigger && grow,
            quick: same && quick,
            noTpm: windows && noTpm,
          }
        : null,
    [image, source, targetDisk, bigger, grow, same, quick, windows, noTpm],
  );

  useEffect(() => {
    if (!ask || step < 3) return;
    let alive = true;
    planRestore(ask)
      .then((res) => alive && setPlan(res.plan ?? null))
      .catch(() => alive && setPlan(null));
    return () => {
      alive = false;
    };
  }, [ask, step]);

  useEffect(() => {
    if (!job || job.phase === "done" || job.phase === "failed") return;
    const timer = setTimeout(() => {
      restoreJob(job.id)
        .then((res) => res.ok && setJob(res.job))
        .catch(() => undefined);
    }, POLL_MS);
    return () => clearTimeout(timer);
  }, [job]);

  function go(next: number) {
    setStep(next);
    setReach((r) => Math.max(r, next));
  }

  async function start() {
    if (!ask) return;
    const res = await startRestore(ask, typed).catch(() => null);
    if (!res?.ok || !res.job) {
      const key = START_REFUSAL[res?.reason ?? ""];
      setRefused(key ? t(key) : t("disks.startRefused.other").replace("{error}", res?.error ?? ""));
      return;
    }
    setJob(res.job);
    go(5);
  }

  const matches = !!targetDisk && typed.trim() === nameToType(targetDisk);
  const writing = job !== null;
  const hue = nextHue();

  return (
    <div className="flex flex-col gap-6 md:gap-10">
      <div className="max-w-3xl" data-restore-wizard>
        <StepBar steps={STEPS.map((s) => t(s))} current={step} reach={writing ? 5 : Math.min(reach, 4)} label={t("disks.restoreTitle")} onGo={(n) => !writing && go(n)} />
      </div>

      {step === 1 && (
        <Card title={t("disks.step.image")} hint={t("disks.step.imageHint")} hueIndex={hue} foot={<Foot next={() => go(2)} nextDisabled={!image} />}>
          {sets.length > 1 && (
            <Choices label={t("disks.sets")}>
              {sets.map((s) => (
                <Choice key={s.id} on={s.id === setId} title={s.name} text={t("disks.imageCount", s.imageCount)} onPick={() => setSetId(s.id)} />
              ))}
            </Choices>
          )}
          <div className="flex flex-col gap-2">
            <h3 className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.pickState")}</h3>
            <Choices label={t("disks.pickState")}>
              {images.map((i, n) => (
                <Choice
                  key={i.id}
                  on={i.id === imageId}
                  title={`${formatRecent(i.at, lang)}${n === 0 ? ` · ${t("disks.newest")}` : ""}`}
                  text={[i.system, i.disks.map((d) => d.model).join(", ")].filter(Boolean).join(" · ")}
                  onPick={() => setImageId(i.id)}
                />
              ))}
            </Choices>
          </div>
        </Card>
      )}

      {step === 2 && (
        <Card title={t("disks.step.target")} hint={t("disks.step.targetHint")} hueIndex={hue} foot={<Foot back={() => go(1)} next={() => go(3)} nextDisabled={!targetDisk} />}>
          <div role="radiogroup" aria-label={t("disks.step.target")} className="flex flex-col gap-1" data-spot="disks-target">
            {disks.map((d) => {
              const refusal = refusalOf(d, source, place, t);
              return (
                <DiskRow
                  key={d.id}
                  disk={d}
                  radio
                  picked={target === d.id}
                  refusal={refusal}
                  onPick={() => setTarget(d.id)}
                  badges={
                    source && d.serial === source.serial ? (
                      <Badge tone="active" size="small">
                        {t("disks.sourceDisk")}
                      </Badge>
                    ) : undefined
                  }
                />
              );
            })}
          </div>
          {place === "app" && <Note hint={t("disks.systemFromStickHint")}>{t("disks.systemFromStick")}</Note>}
        </Card>
      )}

      {step === 3 && source && targetDisk && (
        <Card title={t("disks.step.layout")} hint={t("disks.step.layoutHint")} hueIndex={hue} foot={<Foot back={() => go(2)} next={() => go(4)} nextDisabled={!plan} />}>
          <div className="flex flex-col gap-2">
            <span className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.inImage").replace("{model}", source.model)}</span>
            <PartitionBar disk={source} />
            <span className="mt-2 text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.onTarget").replace("{model}", targetDisk.model)}</span>
            {plan && (
              <PartitionBar
                disk={{
                  bytes: targetDisk.bytes,
                  partitions: plan.steps.map((s) => ({
                    ...s.partition,
                    bytes: s.bytes,
                  })),
                }}
              />
            )}
          </div>
          {plan && <PlanRows plan={plan} />}
          <div data-spot="disks-switches">
            <Rows>
              {bigger && (
                <div className="py-3">
                  <ToggleRow label={t("disks.grow")} hint={t("disks.growHint")} checked={grow} onChange={setGrow} hueIndex={0} />
                </div>
              )}
              {same && (
                <div className="py-3">
                  <ToggleRow label={t("disks.quick")} hint={t("disks.quickHint")} checked={quick} onChange={setQuick} hueIndex={1} />
                </div>
              )}
              {windows && (
                <div className="py-3">
                  <ToggleRow label={t("disks.noTpmRestore")} hint={t("disks.noTpmRestoreHint")} checked={noTpm} onChange={setNoTpm} hueIndex={2} />
                </div>
              )}
            </Rows>
          </div>
        </Card>
      )}

      {step === 4 && plan && targetDisk && (
        <Card
          title={t("disks.step.check")}
          hint={t("disks.step.checkHint")}
          hueIndex={hue}
          foot={
            <>
              <Button label={t("common.back")} labelKey="common.back" glyph={<IconBack />} tone="subtle" onClick={() => go(3)} />
              <Button
                label={t("disks.startRestore")}
                labelKey="disks.startRestore"
                glyph={<IconRestore />}
                tone="danger"
                onClick={() => void start()}
                disabled={!matches}
                className={refused !== null ? "glim-shake" : ""}
              />
            </>
          }
        >
          <ul data-spot="disks-dry-run" className="flex list-disc flex-col gap-1.5 ps-5 text-sm text-stone-text marker:text-stone-textMuted">
            <li>{t("disks.plan.image").replace("{when}", formatRecent(plan.image.at, lang)).replace("{target}", targetDisk.model)}</li>
            <li>
              {ask?.quick && plan.quickBytes
                ? t("disks.plan.quick").replace("{size}", humanBytes(plan.quickBytes))
                : t("disks.plan.write").replace("{size}", humanBytes(plan.writeBytes))}{" "}
              {t("disks.plan.minutes", plan.minutes)}
            </li>
            {plan.steps.some((s) => s.action === "grow") && <li>{t("disks.plan.grow")}</li>}
            {plan.steps.some((s) => s.action === "move") && <li>{t("disks.plan.move")}</li>}
            <li>{t("disks.plan.boot")}</li>
            {ask?.noTpm && <li>{t("disks.plan.noTpm")}</li>}
          </ul>
          <PlanRows plan={plan} />
          <Note tone="fail">{t(ask?.quick ? "disks.plan.overwriteQuick" : "disks.plan.overwrite").replace("{target}", targetDisk.model)}</Note>
          {/* bv-convention-exception: setting-row-beside-label: the name to type is part of the label sentence and has to stay readable above the field */}
          <label className="flex flex-col gap-1.5" htmlFor="disk-confirm">
            <span className="text-sm text-stone-text">
              {t("disks.typeName")} <span className="font-mono font-semibold select-all">{nameToType(targetDisk)}</span>
            </span>
            <input
              id="disk-confirm"
              value={typed}
              onChange={(e) => {
                setTyped(e.target.value);
                setRefused(null);
              }}
              autoComplete="off"
              spellCheck={false}
              aria-invalid={typed !== "" && !matches ? true : undefined}
              className={`w-full max-w-md ${FIELD} font-mono`}
            />
          </label>
          {refused && (
            <p role="alert" className="text-sm text-statusFail">
              {refused}
            </p>
          )}
        </Card>
      )}

      {step === 5 && job && (
        <Card
          title={t(job.phase === "done" ? "disks.doneTitle" : "disks.step.write")}
          hueIndex={hue}
          foot={
            job.phase === "done" ? (
              <Button label={t(place === "stick" ? "rescue.restart" : "common.done")} labelKey={null} glyph={<IconCheck />} tone="accent" onClick={onFinish} />
            ) : job.phase === "failed" ? (
              <Button
                label={t("common.back")}
                labelKey="common.back"
                glyph={<IconBack />}
                tone="subtle"
                onClick={() => {
                  setJob(null);
                  go(4);
                }}
              />
            ) : undefined
          }
        >
          {job.phase === "failed" ? <Note tone="fail">{t("disks.failed").replace("{error}", job.error ?? "")}</Note> : <Progress job={job} />}
          {job.phase === "done" && (
            <div className="flex flex-col gap-2" data-spot="disks-done">
              <p className="text-sm text-stone-text">{t(place === "stick" ? "disks.doneStick" : "disks.doneApp").replace("{target}", targetDisk?.model ?? "")}</p>
              {job.bitlocker && <Note tone="warn">{t("disks.doneBitlocker")}</Note>}
              {job.noTpm && <Note>{t("disks.doneNoTpm")}</Note>}
              {job.unfilled?.map((u) => (
                <Note key={u.name} tone="warn">
                  {t(UNFILLED[u.why]).replace("{name}", u.name)}
                </Note>
              ))}
            </div>
          )}
          {job.phase !== "done" && job.phase !== "failed" && <p className="text-xs text-stone-textMuted">{t(place === "stick" ? "disks.keepStick" : "disks.keepApp")}</p>}
        </Card>
      )}
    </div>
  );
}
