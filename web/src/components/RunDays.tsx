import { useState, type ReactNode } from "react";

import type { Run } from "../lib/api";
import { dateLocale } from "../lib/dateLocale";
import { useT } from "../lib/i18n";
import { groupRunsByDay, type RunDay } from "../lib/runDays";

function DayHead({ day, count }: { day: RunDay; count: number }) {
  const { t, lang } = useT();
  const locale = dateLocale(lang);
  const near = day.ago === 0 || day.ago === 1;
  const sameYear = day.start.getFullYear() === new Date().getFullYear();
  const name =
    day.ago === 0
      ? t("runsBand.dayToday")
      : day.ago === 1
        ? t("runsBand.dayYesterday")
        : new Intl.DateTimeFormat(locale, { weekday: "long" }).format(day.start);
  const date = new Intl.DateTimeFormat(locale, {
    ...(near ? { weekday: "long" as const } : {}),
    day: "numeric",
    month: "long",
    ...(sameYear ? {} : { year: "numeric" as const }),
  }).format(day.start);
  return (
    <h3 className="flex items-baseline gap-2 px-1">
      <span className="text-sm font-semibold text-stone-text first-letter:uppercase">{name}</span>
      <span className="text-subline text-stone-textSub">{date}</span>
      <span className="ms-auto text-subline tabular-nums text-stone-textSub">
        {t("runsBand.dayRuns").replace("{n}", String(count))}
      </span>
    </h3>
  );
}

function FoldRow({ day, open, onToggle }: { day: RunDay; open: boolean; onToggle: () => void }) {
  const { t } = useT();
  const label = day.shown.length === 0 ? "runsBand.foldAll" : "runsBand.foldMore";
  return (
    <li>
      <button
        type="button"
        aria-expanded={open}
        onClick={onToggle}
        className="flex min-h-11 w-full items-center gap-3 rounded-control px-4 text-start text-subline text-stone-textSub hover:bg-hover"
      >
        <span aria-hidden="true" className="h-[7px] w-[7px] shrink-0 rounded-full border border-statusOkSolid" />
        <span className="min-w-0 flex-1">{t(label).replace("{n}", String(day.quiet.length))}</span>
        <span className="flex shrink-0 items-center gap-1.5 text-stone-text">
          {open ? t("runsBand.hide") : t("runsBand.show")}
          <svg aria-hidden="true" width="10" height="10" viewBox="0 0 12 12" className={open ? "rotate-90" : "rtl:rotate-180"}>
            <path fill="currentColor" d="M4 1.3 8.5 6 4 10.7Z" />
          </svg>
        </span>
      </button>
    </li>
  );
}

/**
 * The runs as one list per day under the day's name, newest first. A busy day
 * folds its quiet runs into one row that opens on a click.
 */
export function RunDays({ runs, renderRun }: { runs: Run[]; renderRun: (run: Run) => ReactNode }) {
  const [opened, setOpened] = useState<Set<string>>(new Set());
  const toggle = (key: string) =>
    setOpened((was) => {
      const next = new Set(was);
      if (!next.delete(key)) next.add(key);
      return next;
    });

  return (
    <div data-testid="run-days" className="flex flex-col gap-5">
      {groupRunsByDay(runs).map((day) => {
        const open = opened.has(day.key);
        return (
          <section key={day.key} className="flex flex-col gap-2">
            <DayHead day={day} count={day.runs.length} />
            <ul className="divide-y divide-stone-border overflow-hidden rounded-card bg-stone-surface2">
              {day.shown.map(renderRun)}
              {day.folds && <FoldRow day={day} open={open} onToggle={() => toggle(day.key)} />}
              {day.folds && open && day.quiet.map(renderRun)}
            </ul>
          </section>
        );
      })}
    </div>
  );
}
