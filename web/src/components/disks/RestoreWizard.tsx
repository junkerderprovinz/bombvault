import { useEffect, useMemo, useState } from "react";

import {
  fitsOn,
  nameToType,
  partitionTargets,
  planPartitionRestore,
  planRestore,
  restoreJob,
  startPartitionRestore,
  startRestore,
  type Disk,
  type DiskImage,
  type DiskSet,
  type PartitionAsk,
  type PartitionPlan,
  type PartitionTarget,
  type PlanStep,
  type RestoreAsk,
  type RestoreJob,
  type RestorePlan,
  type RestoreSecret,
} from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { useT, type TranslationKey } from "../../lib/i18n";
import { formatDuration, formatRecent } from "../../lib/reltime";
import { useReveal } from "../../lib/useReveal";
import { Card, ToggleRow } from "../../pages/settings/shared";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { Choice, Choices } from "../entry/Choice";
import { Note } from "../entry/Note";
import { IconBack, IconForward } from "../glyphs";
import { IconCheck, IconRestore } from "../navGlyphs";
import { ProgressBar } from "../ProgressBar";
import { RevealInput } from "../RevealInput";
import { StepBar } from "../restore/StepBar";
import { Rows, SettingRow } from "../storage/rows";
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

const NOTES: Record<string, TranslationKey> = {
  "firmware-fallback": "disks.note.firmwareFallback",
  "other-hardware": "disks.note.otherHardware",
  "initramfs-kept": "disks.note.initramfsKept",
  "subvolumes-left-out": "disks.note.subvolumesLeftOut",
  "group-renamed": "disks.note.groupRenamed",
  "pool-renamed": "disks.note.poolRenamed",
};

/** noteText words a note of the restore in the screen's language, with what
 *  the note names filled in, or keeps its English text for a code it lacks. */
function noteText(n: { code: string; text: string; args?: Record<string, string> }, t: (key: TranslationKey) => string): string {
  if (!(n.code in NOTES)) return n.text;
  return Object.entries(n.args ?? {}).reduce((text, [k, v]) => text.replaceAll(`{${k}}`, v), t(NOTES[n.code]));
}

function refusalOf(disk: Disk, source: Disk | undefined, place: WizardPlace, t: (key: TranslationKey) => string): string | undefined {
  if (disk.system) return t(place === "stick" ? "disks.refuse.stick" : "disks.refuse.running");
  if (source && !fitsOn(source, disk)) return t("disks.refuse.small").replace("{size}", humanBytes(source.bytes));
  return undefined;
}

/** partitionRefusalText says why a partition cannot take the one of the
 *  image, from the service's code. On the stick a partition in use is one of
 *  the stick's own. */
function partitionRefusalText(code: string, need: number, place: WizardPlace, t: (key: TranslationKey) => string): string {
  switch (code) {
    case "partition-too-small":
      return t("disks.partition.refuse.small").replace("{size}", humanBytes(need));
    case "partition-system":
      return t(place === "stick" ? "disks.partition.refuse.stick" : "disks.partition.refuse.system");
    case "partition-in-use":
      return t(place === "stick" ? "disks.partition.refuse.stick" : "disks.partition.refuse.inUse");
  }
  return t("disks.partition.refuse.other");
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

function SecretField({ secret, value, onChange }: { secret: RestoreSecret; value: string; onChange: (v: string) => void }) {
  const { t } = useT();
  const reveal = useReveal();
  const id = `disk-key-${secret.id}`;
  return (
    <SettingRow label={t(secret.kind === "zfs" ? "disks.secret.zfs" : "disks.secret.luks").replace("{name}", secret.name)} htmlFor={id}>
      <RevealInput
        {...reveal}
        id={id}
        value={value}
        spellCheck={false}
        autoComplete="off"
        onChange={(e) => onChange(e.target.value)}
        wrapperClassName="w-72 max-w-full"
        className={FIELD}
      />
    </SettingRow>
  );
}

function PlanRows({ steps }: { steps: PlanStep[] }) {
  const { t } = useT();
  return (
    <ul className="flex flex-col" data-plan>
      {steps.map((s) => (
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
  "typed-name": "disks.startRefused.name",
  "partition-too-small": "disks.startRefused.partitionSmall",
  "partition-system": "disks.partition.refuse.system",
  "partition-in-use": "disks.partition.refuse.inUse",
  "not-found": "disks.startRefused.notFound",
  "needs-rescue": "disks.startRefused.needsRescue",
  "admins-only": "disks.refuse.adminsOnly",
  passphrase: "disks.startRefused.passphrase",
  zfs: "disks.refuse.zfs",
  twice: "disks.startRefused.twice",
};

const PLAN_REFUSAL: Record<string, TranslationKey> = {
  zfs: "disks.refuse.zfs",
  twice: "disks.startRefused.twice",
};

type Phase = { id: RestoreJob["phase"]; label: TranslationKey };

const PHASES: Phase[] = [
  { id: "write", label: "disks.phase.write" },
  { id: "boot", label: "disks.phase.boot" },
  { id: "done", label: "disks.phase.done" },
];

// A partition restore leaves the start of the disk as it is, so nothing needs repairing.
const PARTITION_PHASES: Phase[] = [
  { id: "write", label: "disks.partition.phase.write" },
  { id: "done", label: "disks.phase.done" },
];

function Progress({ job, phases }: { job: RestoreJob; phases: Phase[] }) {
  const { t } = useT();
  const at = phases.findIndex((p) => p.id === job.phase);
  return (
    <ol className="flex flex-col gap-3" data-restore-phase={job.phase}>
      {phases.map((p, i) => {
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
 * with the disk's name typed in, and the writing with the boot repair. One
 * partition of the image can go back instead, onto a partition of the target
 * picked in the third step. Nothing touches a disk before the name matches.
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
  const [more, setMore] = useState<Record<string, string>>({});
  const set = sets.find((s) => s.id === setId);
  const [grow, setGrow] = useState(true);
  const [quick, setQuick] = useState(true);
  const [noTpm, setNoTpm] = useState(set?.noTpm ?? false);
  const [newIds, setNewIds] = useState(false);
  const [diskPlan, setDiskPlan] = useState<RestorePlan | null>(null);
  const [planRefusal, setPlanRefusal] = useState<{ reason?: string; error?: string } | null>(null);
  const [modePick, setMode] = useState<"disk" | "partition">("disk");
  const [part, setPart] = useState("");
  const [onto, setOnto] = useState("");
  const [fits, setFits] = useState<{ ask: object; targets: PartitionTarget[] } | null>(null);
  const [partAnswer, setPartAnswer] = useState<{ ask: PartitionAsk; plan?: PartitionPlan; reason?: string } | null>(null);
  const [typed, setTyped] = useState("");
  const [keys, setKeys] = useState<Record<string, string>>({});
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
  const together = !!image?.together && image.disks.length > 1;
  const mode = together ? "disk" : modePick;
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
            quick: same && quick && !together,
            noTpm: windows && noTpm,
            newIds,
            ...(together && { others: image.disks.slice(1).map((d) => ({ source: d.id, target: more[d.id] ?? "" })) }),
          }
        : null,
    [image, source, targetDisk, bigger, grow, same, quick, together, more, windows, noTpm, newIds],
  );

  const sourcePart = source?.partitions.find((p) => p.id === part);
  const ontoPart = targetDisk?.partitions.find((p) => p.id === onto);
  const pask: PartitionAsk | null = useMemo(
    () => (image && source && sourcePart && targetDisk && ontoPart ? { image: image.id, source: source.id, partition: sourcePart.id, target: targetDisk.id, onto: ontoPart.id } : null),
    [image, source, sourcePart, targetDisk, ontoPart],
  );
  const pastImage = step >= 2;
  const fitAsk = useMemo(
    () => (mode === "partition" && pastImage && image && source && sourcePart ? { image: image.id, source: source.id, partition: sourcePart.id } : null),
    [mode, pastImage, image, source, sourcePart],
  );
  const targets = fits && fits.ask === fitAsk ? fits.targets : null;

  useEffect(() => {
    if (mode !== "disk" || !ask || step < 3) return;
    let alive = true;
    planRestore(ask)
      .then((res) => {
        if (!alive) return;
        setDiskPlan(res.plan ?? null);
        setPlanRefusal(res.plan ? null : { reason: res.reason, error: res.error });
      })
      .catch(() => alive && setDiskPlan(null));
    return () => {
      alive = false;
    };
  }, [mode, ask, step]);

  useEffect(() => {
    if (!fitAsk) return;
    let alive = true;
    partitionTargets(fitAsk)
      .then((res) => alive && setFits({ ask: fitAsk, targets: res.targets ?? [] }))
      .catch(() => alive && setFits({ ask: fitAsk, targets: [] }));
    return () => {
      alive = false;
    };
  }, [fitAsk]);

  useEffect(() => {
    if (mode !== "partition" || !pask || step < 3) return;
    let alive = true;
    planPartitionRestore(pask)
      .then((res) => alive && setPartAnswer({ ask: pask, plan: res.plan, reason: res.reason }))
      .catch(() => alive && setPartAnswer({ ask: pask }));
    return () => {
      alive = false;
    };
  }, [mode, pask, step]);

  const partitionAnswer = mode === "partition" && partAnswer && partAnswer.ask === pask ? partAnswer : null;
  const ontoPlan = partitionAnswer?.plan;
  const plan: RestorePlan | null = mode === "disk" ? diskPlan : (ontoPlan ?? null);
  const secrets = mode === "disk" ? (diskPlan?.secrets ?? []) : [];
  const keysGiven = secrets.every((s) => (keys[s.id] ?? "") !== "");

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

  /** pickOf is the disk an image disk goes onto when the image's disks come back together. */
  function pickOf(from: Disk): string {
    return from.id === source?.id ? target : (more[from.id] ?? "");
  }

  function spanRefusal(d: Disk, from: Disk): string | undefined {
    const taken = image?.disks.find((o) => o.id !== from.id && pickOf(o) === d.id);
    return refusalOf(d, from, place, t) ?? (taken && t("disks.refuse.taken").replace("{model}", taken.model));
  }

  function diskRefusal(d: Disk): string | undefined {
    if (mode === "disk") return refusalOf(d, source, place, t);
    if (place === "stick" && d.system) return t("disks.refuse.stick");
    if (d.partitions.length === 0) return t("disks.partition.noPartitions");
    return undefined;
  }

  async function start() {
    const withKeys = ask && secrets.length > 0 ? { ...ask, keys: Object.fromEntries(secrets.map((s) => [s.id, keys[s.id] ?? ""])) } : ask;
    const call = mode === "partition" ? pask && startPartitionRestore(pask, typed) : withKeys && startRestore(withKeys, typed);
    if (!call) return;
    const res = await call.catch(() => null);
    if (!res?.ok || !res.job) {
      const key = START_REFUSAL[res?.reason ?? ""];
      setRefused(key ? t(key) : t("disks.startRefused.other").replace("{error}", res?.error ?? ""));
      return;
    }
    setJob(res.job);
    go(5);
  }

  const spanReady =
    !!image &&
    image.disks.every((from) => {
      const onto = disks.find((d) => d.id === pickOf(from));
      return !!onto && !spanRefusal(onto, from);
    });
  const otherPlans = plan?.others ?? [];
  const matches = !!targetDisk && typed.trim() === nameToType(targetDisk);
  const writing = job !== null;
  const hue = nextHue();

  return (
    <div className="flex flex-col gap-6 md:gap-10">
      <div className="max-w-3xl" data-restore-wizard>
        <StepBar steps={STEPS.map((s) => t(s))} current={step} reach={writing ? 5 : Math.min(reach, 4)} label={t("disks.restoreTitle")} onGo={(n) => !writing && go(n)} />
      </div>

      {step === 1 && (
        <Card
          title={t("disks.step.image")}
          hint={t("disks.step.imageHint")}
          hueIndex={hue}
          foot={<Foot next={() => go(2)} nextDisabled={!image || (mode === "partition" && !sourcePart)} />}
        >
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
          {together ? (
            <Note>{t("disks.together").replace("{n}", String(image.disks.length))}</Note>
          ) : (
            <div className="flex flex-col gap-2">
              <h3 className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.partition.what")}</h3>
              <Choices label={t("disks.partition.what")}>
                <Choice on={mode === "disk"} title={t("disks.partition.wholeDisk")} text={t("disks.partition.wholeDiskText")} onPick={() => setMode("disk")} />
                <Choice on={mode === "partition"} title={t("disks.partition.one")} text={t("disks.partition.oneText")} onPick={() => setMode("partition")} />
              </Choices>
            </div>
          )}
          {mode === "partition" && source && (
            <div className="flex flex-col gap-2">
              <h3 className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.partition.pick")}</h3>
              <Choices label={t("disks.partition.pick")}>
                {source.partitions.map((p) => (
                  <Choice
                    key={p.id}
                    on={p.id === part}
                    title={partitionName(p, t)}
                    text={[p.fs, humanBytes(p.bytes)].filter(Boolean).join(" · ")}
                    onPick={() => {
                      setPart(p.id);
                      setOnto("");
                    }}
                  />
                ))}
              </Choices>
            </div>
          )}
        </Card>
      )}

      {step === 2 && (
        <Card
          title={t("disks.step.target")}
          hint={t(mode === "partition" ? "disks.partition.targetHint" : "disks.step.targetHint")}
          hueIndex={hue}
          foot={<Foot back={() => go(1)} next={() => go(3)} nextDisabled={together ? !spanReady : !targetDisk || !!diskRefusal(targetDisk)} />}
        >
          {together &&
            image.disks.map((from) => {
              const label = t("disks.diskFor").replace("{model}", from.model).replace("{size}", humanBytes(from.bytes));
              return (
                <div key={from.id} className="flex flex-col gap-2">
                  <h3 className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{label}</h3>
                  <div role="radiogroup" aria-label={label} className="flex flex-col gap-1">
                    {disks.map((d) => (
                      <DiskRow
                        key={d.id}
                        disk={d}
                        radio
                        picked={pickOf(from) === d.id}
                        refusal={spanRefusal(d, from)}
                        onPick={() => (from.id === source?.id ? setTarget(d.id) : setMore((m) => ({ ...m, [from.id]: d.id })))}
                      />
                    ))}
                  </div>
                </div>
              );
            })}
          {!together && (
            <div role="radiogroup" aria-label={t("disks.step.target")} className="flex flex-col gap-1" data-spot="disks-target">
              {disks.map((d) => {
                const refusal = diskRefusal(d);
                return (
                  <DiskRow
                    key={d.id}
                    disk={d}
                    radio
                    picked={target === d.id}
                    refusal={refusal}
                    onPick={() => {
                      setTarget(d.id);
                      setOnto("");
                    }}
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
          )}
          {place === "app" && mode === "disk" && <Note hint={t("disks.systemFromStickHint")}>{t("disks.systemFromStick")}</Note>}
        </Card>
      )}

      {step === 3 && mode === "partition" && sourcePart && targetDisk && (
        <Card
          title={t("disks.step.layout")}
          hint={t("disks.partition.ontoHint").replace("{target}", targetDisk.model)}
          hueIndex={hue}
          foot={<Foot back={() => go(2)} next={() => go(4)} nextDisabled={!plan} />}
        >
          <div className="flex flex-col gap-2">
            <span className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.onTarget").replace("{model}", targetDisk.model)}</span>
            <PartitionBar disk={targetDisk} />
          </div>
          {targets && (
            <div data-spot="disks-onto">
              <Choices label={t("disks.onTarget").replace("{model}", targetDisk.model)}>
                {targetDisk.partitions.map((p) => {
                  const fit = targets.find((x) => x.disk === targetDisk.id)?.partitions.find((x) => x.id === p.id);
                  const why = !fit ? t("disks.partition.refuse.other") : fit.refusal && partitionRefusalText(fit.refusal, sourcePart.bytes, place, t);
                  return (
                    <Choice
                      key={p.id}
                      on={p.id === onto}
                      title={`${partitionName(p, t)} · ${humanBytes(p.bytes)}`}
                      text={why || t("disks.partition.fits")}
                      disabled={!!why}
                      onPick={() => setOnto(p.id)}
                    />
                  );
                })}
              </Choices>
            </div>
          )}
          {partitionAnswer?.reason && <Note tone="warn">{partitionRefusalText(partitionAnswer.reason, sourcePart.bytes, place, t)}</Note>}
        </Card>
      )}

      {step === 3 && mode === "disk" && source && targetDisk && (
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
          {plan && <PlanRows steps={plan.steps} />}
          {otherPlans.map((o) => (
            <div key={o.source.id} className="flex flex-col gap-2">
              <span className="text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.inImage").replace("{model}", o.source.model)}</span>
              <PartitionBar disk={o.source} />
              <span className="mt-2 text-xs font-semibold uppercase tracking-[.14em] text-stone-textSub">{t("disks.onTarget").replace("{model}", o.target.model)}</span>
              <PartitionBar disk={{ bytes: o.target.bytes, partitions: o.steps.map((s) => ({ ...s.partition, bytes: s.bytes })) }} />
              <PlanRows steps={o.steps} />
            </div>
          ))}
          {!plan && planRefusal?.error && (
            <Note tone="warn">
              {PLAN_REFUSAL[planRefusal.reason ?? ""] ? t(PLAN_REFUSAL[planRefusal.reason ?? ""]) : t("disks.planRefused.other").replace("{error}", planRefusal.error)}
            </Note>
          )}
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
              {plan?.sourceAttached && (
                <div className="py-3">
                  <ToggleRow label={t("disks.newIds")} hint={t("disks.newIdsHint")} checked={newIds} onChange={setNewIds} hueIndex={3} />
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
                label={t(ontoPlan ? "disks.partition.start" : "disks.startRestore")}
                labelKey={ontoPlan ? "disks.partition.start" : "disks.startRestore"}
                glyph={<IconRestore />}
                tone="danger"
                onClick={() => void start()}
                disabled={!matches || !keysGiven}
                className={refused !== null ? "glim-shake" : ""}
              />
            </>
          }
        >
          <ul data-spot="disks-dry-run" className="flex list-disc flex-col gap-1.5 ps-5 text-sm text-stone-text marker:text-stone-textMuted">
            {ontoPlan ? (
              <li>
                {t("disks.partition.plan.image")
                  .replace("{partition}", partitionName(ontoPlan.steps[0].partition, t))
                  .replace("{when}", formatRecent(plan.image.at, lang))
                  .replace("{onto}", partitionName(ontoPlan.onto, t))
                  .replace("{target}", targetDisk.model)}
              </li>
            ) : (
              <li>{t("disks.plan.image").replace("{when}", formatRecent(plan.image.at, lang)).replace("{target}", targetDisk.model)}</li>
            )}
            {otherPlans.map((o) => (
              <li key={o.source.id}>{t("disks.plan.other").replace("{source}", o.source.model).replace("{target}", o.target.model)}</li>
            ))}
            <li>
              {ask?.quick && plan.quickBytes
                ? t("disks.plan.quick").replace("{size}", humanBytes(plan.quickBytes))
                : t("disks.plan.write").replace("{size}", humanBytes(plan.writeBytes))}{" "}
              {t("disks.plan.minutes", plan.minutes)}
            </li>
            {plan.steps.some((s) => s.action === "grow") && (
              <li>{ontoPlan ? t("disks.partition.plan.grow").replace("{onto}", partitionName(ontoPlan.onto, t)) : t("disks.plan.grow")}</li>
            )}
            {plan.steps.some((s) => s.action === "move") && <li>{t("disks.plan.move")}</li>}
            {!ontoPlan && <li>{t("disks.plan.boot")}</li>}
            {!ontoPlan && ask?.noTpm && <li>{t("disks.plan.noTpm")}</li>}
            {!ontoPlan && windows && place === "app" && <li>{t("disks.plan.drivers")}</li>}
            {plan.sourceAttached && <li>{t(ask?.newIds ? "disks.plan.newIds" : "disks.plan.offline")}</li>}
          </ul>
          {!ontoPlan && windows && place === "app" && <Note hint={t("disks.plan.leftOutHint")}>{t("disks.plan.leftOut")}</Note>}
          <PlanRows steps={plan.steps} />
          {otherPlans.map((o) => (
            <PlanRows key={o.source.id} steps={o.steps} />
          ))}
          <Note tone="fail">
            {ontoPlan
              ? t("disks.partition.plan.overwrite").replace("{onto}", partitionName(ontoPlan.onto, t)).replace("{target}", targetDisk.model)
              : t(ask?.quick ? "disks.plan.overwriteQuick" : "disks.plan.overwrite").replace("{target}", targetDisk.model)}
          </Note>
          {otherPlans.map((o) => (
            <Note key={o.source.id} tone="fail">
              {t("disks.plan.overwrite").replace("{target}", o.target.model)}
            </Note>
          ))}
          {secrets.length > 0 && (
            <div className="flex flex-col gap-2" data-spot="disks-secrets">
              <Note>{t("disks.secrets.note")}</Note>
              <Rows plain>
                {secrets.map((s) => (
                  <SecretField
                    key={s.id}
                    secret={s}
                    value={keys[s.id] ?? ""}
                    onChange={(v) => {
                      setKeys((k) => ({ ...k, [s.id]: v }));
                      setRefused(null);
                    }}
                  />
                ))}
              </Rows>
            </div>
          )}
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
          {job.phase === "failed" ? (
            <Note tone="fail">{t("disks.failed").replace("{error}", job.error ?? "")}</Note>
          ) : (
            <Progress job={job} phases={mode === "partition" ? PARTITION_PHASES : PHASES} />
          )}
          {job.phase === "done" && (
            <div className="flex flex-col gap-2" data-spot="disks-done">
              <p className="text-sm text-stone-text">
                {mode === "partition" && ontoPart
                  ? t("disks.partition.done").replace("{onto}", partitionName(ontoPart, t)).replace("{target}", targetDisk?.model ?? "")
                  : t(place === "stick" ? "disks.doneStick" : "disks.doneApp").replace("{target}", targetDisk?.model ?? "")}
              </p>
              {job.bitlocker && <Note tone="warn">{t("disks.doneBitlocker")}</Note>}
              {job.noTpm && job.boot !== "original-attached" && job.boot !== "failed" && <Note>{t("disks.doneNoTpm")}</Note>}
              {job.boot === "original-attached" && <Note tone="warn">{t("disks.doneOffline")}</Note>}
              {job.boot === "failed" && <Note tone="warn">{t("disks.doneBootFailed")}</Note>}
              {job.unfilled?.map((u) => (
                <Note key={u.name} tone="warn">
                  {t(UNFILLED[u.why]).replace("{name}", u.name)}
                </Note>
              ))}
              {job.notes?.map((n) => (
                <Note key={n.code}>{noteText(n, t)}</Note>
              ))}
            </div>
          )}
          {job.phase !== "done" && job.phase !== "failed" && <p className="text-xs text-stone-textMuted">{t(place === "stick" ? "disks.keepStick" : "disks.keepApp")}</p>}
        </Card>
      )}
    </div>
  );
}
