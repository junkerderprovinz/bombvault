import { useEffect, useState } from "react";

import { diskBootScreenUrl, drillDiskSet, getDiskBootDrill, type DiskBootState, type DiskDrill, type DiskSet, type DrillFound } from "../../lib/disks";
import { useT, type TranslationKey } from "../../lib/i18n";
import { formatRecent } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { Card } from "../../pages/settings/shared";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { IconPower, IconTabIntegrity } from "../navGlyphs";

const DRILLS: { kind: "image" | "boot"; title: TranslationKey; text: TranslationKey; steps: TranslationKey; run: TranslationKey; glyph: () => React.JSX.Element }[] = [
  { kind: "image", title: "disks.drill.image", text: "disks.drill.imageText", steps: "disks.drill.imageSteps", run: "disks.drill.imageRun", glyph: IconTabIntegrity },
  { kind: "boot", title: "disks.drill.boot", text: "disks.drill.bootText", steps: "disks.drill.bootSteps", run: "disks.drill.bootRun", glyph: IconPower },
];

/** Why a start test cannot run, by the code the service gives. */
const WHY: Record<string, TranslationKey> = {
  "no-server": "disks.drill.whyNoServer",
  "server-offline": "disks.drill.whyOffline",
  "server-old": "disks.drill.whyOld",
  location: "disks.drill.whyLocation",
  busy: "disks.drill.whyBusy",
  "no-image": "disks.drill.whyRetry",
  lost: "disks.drill.whyRetry",
  "server-no-kvm": "disks.drill.whyServerKvm",
  "server-no-libvirt": "disks.drill.whyServerVm",
  "server-no-qemu": "disks.drill.whyServerVm",
  "server-not-linux": "disks.drill.whyServerVm",
  "server-no-firmware": "disks.drill.whyServerFirmware",
  "no-kvm": "disks.drill.whyHereKvm",
  "no-libvirt": "disks.drill.whyHereVm",
  "no-qemu": "disks.drill.whyHereVm",
  "not-linux": "disks.drill.whyHereVm",
  "no-firmware": "disks.drill.whyHereFirmware",
  files: "disks.drill.whyFiles",
};

/** Why a start failed once the machine ran. Any other reason is the
 *  service's own words. */
const REASON: Record<string, TranslationKey> = {
  dark: "disks.drill.reasonDark",
  off: "disks.drill.reasonOff",
  unsettled: "disks.drill.reasonUnsettled",
};

const BOOT_POLL_MS = 3000;

function Last({ drill, kind }: { drill: DiskDrill; kind: "image" | "boot" }) {
  const { t, lang } = useT();
  if (drill.at === 0) {
    return (
      <Badge tone="warn" size="large">
        {t("disks.drill.never")}
      </Badge>
    );
  }
  const when = formatRecent(drill.at, lang);
  const on = (key: TranslationKey) => t(key).replace("{server}", drill.server ?? "").replace("{when}", when);
  let text = drill.ok ? t("disks.drill.ok").replace("{when}", when) : t("disks.drill.failed").replace("{when}", when);
  if (kind === "boot" && drill.server) {
    if (drill.ok) text = on("disks.drill.bootOk");
    else text = on(drill.outcome === "loops" ? "disks.drill.bootLoops" : "disks.drill.bootFailedOn");
  }
  return (
    <Badge tone={drill.ok ? "neutral" : "fail"} size="large" wrap>
      {drill.ok && <span className="h-[7px] w-[7px] flex-none rounded-full bg-statusOkSolid" />}
      {text}
    </Badge>
  );
}

const PROBLEMS: Record<string, TranslationKey> = {
  damaged: "disks.drill.problem.damaged",
  "file-table": "disks.drill.problem.file-table",
  registry: "disks.drill.problem.registry",
  "boot-files": "disks.drill.problem.boot-files",
  fstab: "disks.drill.problem.fstab",
  kernel: "disks.drill.problem.kernel",
  "file-set": "disks.drill.problem.file-set",
};

function foundLines(found: DrillFound, t: (key: TranslationKey, n?: number) => string): string[] {
  const lines = [t("disks.drill.found.sample", found.sample)];
  if (found.fileTables) lines.push(t("disks.drill.found.fileTables", found.fileTables));
  if (found.registry) lines.push(t("disks.drill.found.registry"));
  if (found.boot) lines.push(t("disks.drill.found.boot"));
  if (found.mounts) lines.push(t("disks.drill.found.mounts", found.mounts));
  if (found.kernel) lines.push(t("disks.drill.found.kernel").replace("{version}", found.kernel));
  if (found.fileSets) lines.push(t("disks.drill.found.fileSets", found.fileSets));
  return lines;
}

/** Findings is what the last check of an image read, or what it found wrong. */
function Findings({ drill }: { drill: DiskDrill }) {
  const { t } = useT();
  const problem = drill.problem ? PROBLEMS[drill.problem] : undefined;
  if (!drill.ok && problem) return <p className="text-sm text-stone-textSub">{t(problem).replace("{subject}", drill.subject ?? "")}</p>;
  if (!drill.ok || !drill.found) return null;
  return (
    <ul className="flex flex-col gap-1 text-sm text-stone-textSub">
      {foundLines(drill.found, t).map((line) => (
        <li key={line}>{line}</li>
      ))}
    </ul>
  );
}

/** useBootDrill follows the start test of a set: why it cannot run, whether
 *  it runs, and its result once it ends. */
function useBootDrill(set: DiskSet, onChanged: (next: DiskSet) => void) {
  const { t } = useT();
  const { push } = useToast();
  const [boot, setBoot] = useState<DiskBootState | null>(null);

  useEffect(() => {
    let live = true;
    getDiskBootDrill(set.id)
      .then((res) => live && res.boot && setBoot(res.boot))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [set.id]);

  const running = boot?.running ?? false;
  useEffect(() => {
    if (!running) return;
    const timer = setTimeout(() => {
      getDiskBootDrill(set.id)
        .then((res) => {
          const next = res.boot;
          if (!next) return;
          if (next.running) {
            setBoot({ ...next });
            return;
          }
          setBoot(next);
          onChanged({ ...set, drills: { ...set.drills, boot: next.drill } });
          if (next.drill.outcome === "started") push(t("disks.drill.bootDone"), "success");
          else push(t(next.drill.outcome === "loops" ? "disks.drill.bootLoopsNow" : "disks.drill.bootFailedNow"), "fail");
        })
        .catch(() => setBoot((b) => (b ? { ...b } : b)));
    }, BOOT_POLL_MS);
    return () => clearTimeout(timer);
  }, [running, boot, set, onChanged, push, t]);

  async function start() {
    try {
      const res = await drillDiskSet(set.id, "boot");
      if (res.ok) {
        setBoot((b) => ({ drill: b?.drill ?? set.drills.boot, running: true }));
        return;
      }
      push(res.reason && WHY[res.reason] ? t(WHY[res.reason]) : (res.reason ?? t("disks.drill.failedNow")), "fail");
    } catch {
      push(t("disks.drill.failedNow"), "fail");
    }
  }

  return { boot, start };
}

/** BootResult is what the start test card shows besides the badge: that a
 *  test runs, why it cannot, why the last one failed, and its last screen. */
function BootResult({ set, boot }: { set: DiskSet; boot: DiskBootState | null }) {
  const { t } = useT();
  const [broken, setBroken] = useState(0);
  if (!boot) return null;
  if (boot.running) return <p className="text-sm text-stone-text">{t("disks.drill.bootRunning")}</p>;
  const { drill } = boot;
  const why = boot.why ? (WHY[boot.why] ? t(WHY[boot.why]) : t("disks.drill.failedNow")) : "";
  const reason = drill.outcome === "failed" && drill.reason ? (REASON[drill.reason] ? t(REASON[drill.reason]) : drill.reason) : "";
  return (
    <>
      {reason && <p className="text-sm text-stone-textSub">{reason}</p>}
      {drill.shot && drill.at !== 0 && broken !== drill.at && (
        <img
          src={diskBootScreenUrl(set.id, drill.at)}
          alt={t("disks.drill.bootScreenAlt")}
          onError={() => setBroken(drill.at)}
          className="w-full min-w-0 rounded-md border border-stone-border bg-black"
        />
      )}
      {why && <p className="text-sm text-stone-text">{why}</p>}
    </>
  );
}

/**
 * DrillCards are the two checks of an image set: whether the newest image is
 * whole and holds what a start needs, and whether it starts in a virtual
 * machine.
 */
export function DrillCards({ set, onChanged, nextHue }: { set: DiskSet; onChanged: (next: DiskSet) => void; nextHue: () => number }) {
  const { t } = useT();
  const { push } = useToast();
  const [checking, setChecking] = useState(false);
  const { boot, start } = useBootDrill(set, onChanged);

  async function check() {
    setChecking(true);
    try {
      const res = await drillDiskSet(set.id, "image");
      if (res.drill) onChanged({ ...set, drills: { ...set.drills, image: res.drill } });
      if (res.ok && res.drill) push(t("disks.drill.imageDone"), "success");
      else push(res.reason ?? t("disks.drill.failedNow"), "fail");
    } catch {
      push(t("disks.drill.failedNow"), "fail");
    } finally {
      setChecking(false);
    }
  }

  const booting = boot?.running ?? false;
  return (
    <div className="grid gap-6 md:gap-10 lg:grid-cols-2">
      {DRILLS.map(({ kind, title, text, steps, run: runLabel, glyph: Glyph }) => {
        const isBoot = kind === "boot";
        const drill = isBoot && boot ? boot.drill : set.drills[kind];
        return (
          <div key={kind} data-drill={kind} className="grid">
            <Card
              title={t(title)}
              hueIndex={nextHue()}
              foot={
                <Button
                  label={t(runLabel)}
                  labelKey={runLabel}
                  glyph={<Glyph />}
                  tone="neutral"
                  onClick={() => void (isBoot ? start() : check())}
                  disabled={set.lastImage === 0 || (isBoot ? booting || !boot || !!boot.why : checking)}
                  busy={isBoot ? booting : checking}
                />
              }
            >
              <p className="text-sm text-stone-textSub">{t(text)}</p>
              <ul className="flex list-disc flex-col gap-1 ps-5 text-sm text-stone-textSub marker:text-stone-textMuted">
                {t(steps)
                  .split("\n")
                  .map((line) => (
                    <li key={line}>{line}</li>
                  ))}
              </ul>
              <div>
                <Last drill={drill} kind={kind} />
              </div>
              {isBoot ? <BootResult set={set} boot={boot} /> : <Findings drill={drill} />}
            </Card>
          </div>
        );
      })}
    </div>
  );
}
