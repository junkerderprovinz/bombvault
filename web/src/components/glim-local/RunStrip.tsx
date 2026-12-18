import type { RunTone } from "../../lib/backupList";
import type { TranslationKey } from "../../lib/i18n";
import { useT } from "../../lib/i18n";
import { useTipBubble } from "../../lib/useTipBubble";

// Stands in for the GlimStone RunStrip until it ships.

const FILL: Record<RunTone, string> = {
  ok: "bg-statusOkSolid",
  warn: "bg-statusWarnSolid",
  fail: "bg-statusFailSolid",
  none: "bg-[color-mix(in_srgb,var(--stone-text-muted)_16%,transparent)]",
};

const COUNTED: [RunTone, TranslationKey][] = [
  ["ok", "backups.strip.ok"],
  ["warn", "backups.strip.anomaly"],
  ["fail", "backups.strip.failed"],
];

/** One pill per run, newest on the right in every language. */
export function RunStrip({ tones }: { tones: RunTone[] }) {
  const { t } = useT();
  const counted = COUNTED.map(([tone, key]) => [tones.filter((x) => x === tone).length, key] as const)
    .filter(([n]) => n > 0)
    .map(([n, key]) => t(key, n));
  const label = counted.length > 0 ? `${t("run.recentTitle")}: ${counted.join(", ")}` : t("dashboard.noRuns");
  const tip = useTipBubble(label);

  return (
    <>
      <span
        ref={tip.ref}
        role="img"
        aria-label={label}
        data-testid="run-strip"
        onMouseEnter={tip.handlers.onMouseEnter}
        onMouseLeave={tip.handlers.onMouseLeave}
        className="flex flex-none items-center gap-0.5 [direction:ltr]"
      >
        {tones.map((tone, i) => (
          <i key={i} className={`h-[1.125rem] w-1.5 rounded-[2px] ${FILL[tone]}`} />
        ))}
      </span>
      {tip.bubble}
    </>
  );
}

/** What the strip's colours mean. */
export function RunLegend() {
  const { t } = useT();
  const shown: [RunTone, string][] = [
    ["ok", t("run.statusSuccess")],
    ["warn", t("runsBand.legendWarn")],
    ["fail", t("run.statusFailed")],
  ];
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-1 px-1.5 pt-3 text-meta text-stone-textSub @max-[36rem]:hidden">
      {shown.map(([tone, label]) => (
        <span key={tone} className="flex items-center gap-1.5">
          <span aria-hidden="true" className={`h-3 w-1.5 rounded-[2px] ${FILL[tone]}`} />
          {label}
        </span>
      ))}
      <span className="ms-auto">{t("runsBand.legendOrder")}</span>
    </div>
  );
}
