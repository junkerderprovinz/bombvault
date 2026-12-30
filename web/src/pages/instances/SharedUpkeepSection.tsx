// How this server keeps the shared repository it holds: when it tidies up, how
// long it keeps every server's backups, and how its last passes went.
import { useCallback, useEffect, useState } from "react";
import {
  getSharedUpkeep,
  runSharedUpkeep,
  setSharedUpkeepRules,
  type SharedUpkeep,
  type SharedUpkeepRules,
} from "../../lib/api";
import type { useT } from "../../lib/i18n";
import type { KeepCounts } from "../../lib/keepPlan";
import { formatDuration, formatTs, relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { Button } from "../../components/Button";
import { IconPrune, IconRefresh } from "../../components/glyphs";
import { IconPencil } from "../../components/navGlyphs";
import { PlanButton } from "../../components/PlanButton";
import { NumberSetting } from "../../components/storage/fields";
import { KeepCountFields } from "../../components/storage/keepFields";
import { Rows, SettingRow } from "../../components/storage/rows";

type T = ReturnType<typeof useT>["t"];

/** While a tidy-up runs, the section asks again this often. */
const RUNNING_POLL_MS = 5000;

export interface UpkeepState {
  /** Undefined until the server answered, and when it keeps no such repository. */
  repo?: SharedUpkeep;
  save: (rules: SharedUpkeepRules) => void;
  run: () => void;
}

/** useSharedUpkeep reads the upkeep of the shared repository `id`, again and
 *  again while a tidy-up runs. */
export function useSharedUpkeep(t: T, id: string): UpkeepState {
  const { push } = useToast();
  const [repo, setRepo] = useState<SharedUpkeep>();

  const load = useCallback(async () => {
    try {
      const r = await getSharedUpkeep();
      if (r.ok) setRepo(r.repos?.find((x) => x.role === "owner" && x.id === id));
    } catch {
      // The window works without it, and the next open asks again.
    }
  }, [id]);

  useEffect(() => {
    void load();
  }, [load]);

  const running = repo?.running ?? false;
  useEffect(() => {
    if (!running) return;
    const timer = setInterval(() => void load(), RUNNING_POLL_MS);
    return () => clearInterval(timer);
  }, [running, load]);

  async function send(call: () => ReturnType<typeof runSharedUpkeep>, done?: string) {
    try {
      const r = await call();
      if (!r.ok) push(r.error ?? t("settings.error"), "fail");
      else if (done) push(done, "success");
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    }
    await load();
  }

  return {
    repo,
    save: (rules) => void send(() => setSharedUpkeepRules(id, rules)),
    run: () => void send(() => runSharedUpkeep(id), t("sharedUpkeep.started")),
  };
}

export function SharedUpkeepSection({ t, repo, save, run }: UpkeepState & { t: T }) {
  const rules = repo?.rules;
  if (!repo || !rules) return null;
  const keep = rules.keep;
  const counts: KeepCounts = [keep.keepLast, keep.keepDaily, keep.keepWeekly, keep.keepMonthly, keep.keepYearly];
  const change = (next: Partial<SharedUpkeepRules>) => save({ ...rules, ...next });
  const setCount = (i: number, n: number) => {
    const c = [...counts] as KeepCounts;
    c[i] = n;
    change({ keep: { keepLast: c[0], keepDaily: c[1], keepWeekly: c[2], keepMonthly: c[3], keepYearly: c[4] } });
  };

  return (
    <div data-new="shared-upkeep" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start gap-x-4 gap-y-3">
        <LastPasses t={t} repo={repo} />
        <span className="ms-auto flex max-w-full">
          <Button
            label={t(repo.running ? "sharedUpkeep.running" : "sharedUpkeep.run")}
            labelKey={repo.running ? "sharedUpkeep.running" : "sharedUpkeep.run"}
            hint={t("sharedUpkeep.runTip")}
            glyph={<IconPrune />}
            tone="neutral"
            busy={repo.running}
            disabled={repo.running}
            onClick={run}
          />
        </span>
      </div>

      <Rows>
        <SettingRow label={t("sharedUpkeep.window")} hint={t("sharedUpkeep.windowTip")}>
          <PlanButton
            label={t("sharedUpkeep.window")}
            value={rules.pruneCadence}
            onChange={(next) => change({ pruneCadence: next })}
            modes={["daily", "weekly"]}
          />
        </SettingRow>
        <SettingRow label={t("sharedUpkeep.hours")} compact>
          <NumberSetting label={t("sharedUpkeep.hours")} unit={t("unitFields.unitHours")} value={rules.pruneHours} onCommit={(n) => change({ pruneHours: n })} />
        </SettingRow>
        <SettingRow label={t("sharedUpkeep.maxUnused")} hint={t("sharedUpkeep.maxUnusedTip")} compact>
          <NumberSetting label={t("sharedUpkeep.maxUnused")} unit="%" value={rules.maxUnused} onCommit={(n) => change({ maxUnused: n })} />
        </SettingRow>
        <SettingRow label={t("sharedUpkeep.checkSubset")} hint={t("sharedUpkeep.checkSubsetTip")} compact>
          <NumberSetting label={t("sharedUpkeep.checkSubset")} unit="%" value={rules.checkSubset} onCommit={(n) => change({ checkSubset: n })} />
        </SettingRow>
        <SettingRow label={t("sharedUpkeep.keep")} hint={t("sharedUpkeep.keepTip")} note={rules.keepSet ? undefined : t("sharedUpkeep.keepOwn")}>
          {rules.keepSet ? (
            <Button
              label={t("sharedUpkeep.keepFollow")}
              labelKey="sharedUpkeep.keepFollow"
              glyph={<IconRefresh />}
              tone="neutral"
              onClick={() => change({ keepSet: false })}
            />
          ) : (
            <Button
              label={t("sharedUpkeep.keepSet")}
              labelKey="sharedUpkeep.keepSet"
              glyph={<IconPencil />}
              tone="neutral"
              onClick={() => change({ keepSet: true })}
            />
          )}
        </SettingRow>
      </Rows>
      {rules.keepSet && <KeepCountFields counts={counts} disabled={false} compact onCommit={setCount} />}
    </div>
  );
}

function LastPasses({ t, repo }: { t: T; repo: SharedUpkeep }) {
  const { forget, prune, nextWindow } = repo;
  const lines: { text: string; tone: string }[] = [];
  if (forget) {
    lines.push({ text: t("sharedUpkeep.forgot", forget.forgotten).replace("{when}", () => relativeTime(t, forget.at)), tone: "text-stone-textSub" });
    if (forget.skipped?.length) lines.push({ text: t("sharedUpkeep.skipped").replace("{names}", () => forget.skipped!.join(", ")), tone: "text-statusWarn" });
    if (forget.unknown?.length) lines.push({ text: t("sharedUpkeep.unknown").replace("{hosts}", () => forget.unknown!.join(", ")), tone: "text-stone-textMuted" });
    if (forget.error) lines.push({ text: forget.error, tone: "text-statusFail" });
  }
  if (!prune) lines.push({ text: t("sharedUpkeep.never"), tone: "text-stone-textMuted" });
  else if (prune.postponed?.length) {
    lines.push({
      text: t("sharedUpkeep.postponed").replace("{when}", () => relativeTime(t, prune.at)).replace("{names}", () => prune.postponed!.join(", ")),
      tone: "text-statusWarn",
    });
  } else if (prune.error) {
    lines.push({ text: t("sharedUpkeep.pruneFailed").replace("{when}", () => relativeTime(t, prune.at)).replace("{error}", () => prune.error!), tone: "text-statusFail" });
  } else {
    lines.push({
      text: t("sharedUpkeep.pruned").replace("{when}", () => relativeTime(t, prune.at)).replace("{duration}", () => formatDuration(prune.seconds)),
      tone: "text-stone-textSub",
    });
    if (prune.checkError) lines.push({ text: t("sharedUpkeep.checkFailed").replace("{error}", () => prune.checkError!), tone: "text-statusFail" });
    else if (prune.checked) lines.push({ text: t("sharedUpkeep.checked"), tone: "text-statusOk" });
  }
  if (nextWindow) lines.push({ text: t("sharedUpkeep.next").replace("{when}", () => formatTs(nextWindow)), tone: "text-stone-textMuted" });
  return (
    <ul className="flex min-w-0 flex-[1_1_16rem] flex-col gap-0.5 text-xs">
      {lines.map((l) => (
        <li key={l.text} className={`${l.tone} wrap-break-word`}>
          {l.text}
        </li>
      ))}
    </ul>
  );
}
