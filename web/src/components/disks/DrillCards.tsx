import { useState } from "react";

import { drillDiskSet, type DiskDrill, type DiskSet } from "../../lib/disks";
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
  const text = drill.ok
    ? kind === "boot" && drill.server
      ? t("disks.drill.bootOk").replace("{server}", drill.server).replace("{when}", when)
      : t("disks.drill.ok").replace("{when}", when)
    : t("disks.drill.failed").replace("{when}", when);
  return (
    <Badge tone={drill.ok ? "neutral" : "fail"} size="large" wrap>
      {drill.ok && <span className="h-[7px] w-[7px] flex-none rounded-full bg-statusOkSolid" />}
      {text}
    </Badge>
  );
}

/**
 * DrillCards are the two checks of an image set: whether the newest image is
 * whole and holds what a start needs, and whether the server can start it in
 * a virtual machine.
 */
export function DrillCards({ set, onChanged, nextHue }: { set: DiskSet; onChanged: (next: DiskSet) => void; nextHue: () => number }) {
  const { t } = useT();
  const { push } = useToast();
  const [running, setRunning] = useState<"image" | "boot" | null>(null);

  async function run(kind: "image" | "boot") {
    setRunning(kind);
    try {
      const res = await drillDiskSet(set.id, kind);
      if (res.ok) {
        onChanged({ ...set, drills: { ...set.drills, [kind]: res.drill } });
        push(t(kind === "boot" ? "disks.drill.bootDone" : "disks.drill.imageDone"), "success");
      } else push(res.reason ?? t("disks.drill.failedNow"), "fail");
    } catch {
      push(t("disks.drill.failedNow"), "fail");
    } finally {
      setRunning(null);
    }
  }

  return (
    <div className="grid gap-6 md:gap-10 lg:grid-cols-2">
      {DRILLS.map(({ kind, title, text, steps, run: runLabel, glyph: Glyph }) => (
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
                onClick={() => void run(kind)}
                disabled={running !== null || set.lastImage === 0}
                busy={running === kind}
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
              <Last drill={set.drills[kind]} kind={kind} />
            </div>
          </Card>
        </div>
      ))}
    </div>
  );
}
