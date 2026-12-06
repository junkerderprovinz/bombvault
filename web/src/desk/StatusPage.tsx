import { useRef, useState, type CSSProperties, type ReactNode } from "react";

import { ActionMenu, type MenuPlace } from "../components/backups/ActionMenu";
import { Button } from "../components/Button";
import { IconPause, IconPlay, IconReject, IconUnlink } from "../components/glyphs";
import { IconBackupNow, IconCalendar, IconCheck, IconDashboard, IconFolder, IconHourglass, IconPower } from "../components/navGlyphs";
import { InfoBubble } from "../components/InfoBubble";
import { ProgressBar } from "../components/ProgressBar";
import { Rows, SettingRow } from "../components/storage/rows";
import { useT, type TranslationKey } from "../lib/i18n";
import { formatRecent, relativeTime } from "../lib/reltime";
import { openMain, pauseDesk, plansHere, type DeskState, type PauseFor } from "./api";

type Tone = "ok" | "busy" | "calm" | "warn" | "fail";

interface Situation {
  tone: Tone;
  glyph: ReactNode;
  title: TranslationKey;
  text: string;
}

const TILE: Record<Tone, string> = {
  ok: "bg-statusOkWash text-statusOk",
  busy: "bg-accent text-accentContrast",
  calm: "bg-stone-surface3 text-stone-text",
  warn: "bg-statusWarnWash text-statusWarn",
  fail: "bg-statusFailWash text-statusFail",
};

/** situationOf picks the one thing the window leads with: what holds a backup
 *  back comes before how the last one went, since it is what the person can
 *  change. */
function situationOf(state: DeskState, t: ReturnType<typeof useT>["t"], lang: string): Situation {
  if (state.running) return { tone: "busy", glyph: <IconBackupNow />, title: "desk.state.running", text: t("desk.state.runningText") };
  switch (state.waiting) {
    case "paused":
      return {
        tone: "calm",
        glyph: <IconPause />,
        title: "desk.state.paused",
        text: state.pausedUntil
          ? t("desk.state.pausedUntil").replace("{time}", () => formatRecent(state.pausedUntil!, lang))
          : t("desk.state.pausedOpen"),
      };
    case "battery":
      return { tone: "calm", glyph: <IconPower />, title: "desk.state.battery", text: t("desk.state.batteryText") };
    case "metered":
      return { tone: "calm", glyph: <IconHourglass />, title: "desk.state.metered", text: t("desk.state.meteredText") };
    case "unreachable": {
      const target = plansHere(state) ? state.target?.name : undefined;
      const text = target ? t("desk.state.unreachableTextHere").replace("{target}", () => target) : t("desk.state.unreachableText");
      return { tone: "warn", glyph: <IconUnlink />, title: "desk.state.unreachable", text };
    }
  }
  if (!state.lastBackup) return { tone: "calm", glyph: <IconHourglass />, title: "desk.state.never", text: t("desk.state.neverText") };
  if (!state.lastBackup.ok) {
    return { tone: "fail", glyph: <IconReject />, title: "desk.state.failed", text: t(plansHere(state) ? "desk.state.failedTextHere" : "desk.state.failedText") };
  }
  return { tone: "ok", glyph: <IconCheck />, title: "desk.state.ok", text: t("desk.state.okText") };
}

/** StatusPage is how this computer's backups stand, what holds the next one
 *  back, who plans them, the folders it backs up, and the pause. */
export function StatusPage({ state, onState }: { state: DeskState; onState: (state: DeskState) => void }) {
  const { t, lang } = useT();
  const home = state.home?.name ?? "";
  const situation = situationOf(state, t, lang);
  const paused = state.waiting === "paused";
  const [menu, setMenu] = useState<MenuPlace | null>(null);
  const [busy, setBusy] = useState(false);
  const pauseRef = useRef<HTMLSpanElement>(null);

  async function pause(how: PauseFor) {
    setBusy(true);
    try {
      const res = await pauseDesk(how);
      if (res.state) onState(res.state);
    } finally {
      setBusy(false);
    }
  }

  function openMenu() {
    if (pauseRef.current) setMenu({ anchor: pauseRef.current });
  }

  return (
    <div className="flex flex-col gap-4">
      <section
        data-desk-situation={state.running ? "running" : (state.waiting ?? (state.lastBackup ? (state.lastBackup.ok ? "ok" : "failed") : "never"))}
        aria-labelledby="desk-situation"
        className="relative flex flex-col gap-4 overflow-hidden glim-card p-4"
      >
        <div className="flex items-start gap-3">
          <span className={`grid h-11 w-11 flex-none place-items-center rounded-control [&>svg]:h-5 [&>svg]:w-5 ${TILE[situation.tone]}`}>{situation.glyph}</span>
          <div className="flex min-w-0 flex-1 flex-col gap-1">
            <h2 id="desk-situation" className="text-base font-semibold text-stone-text wrap-anywhere">
              {t(situation.title)}
            </h2>
            <p className="text-sm text-stone-textSub">{situation.text}</p>
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          {paused ? (
            <Button label={t("desk.resume")} labelKey="desk.resume" glyph={<IconPlay />} tone="accent" busy={busy} disabled={busy} onClick={() => void pause("off")} />
          ) : (
            <span ref={pauseRef} className="flex">
              <Button
                label={t("desk.pause")}
                labelKey="desk.pause"
                glyph={<IconPause />}
                tone="neutral"
                busy={busy}
                disabled={busy}
                ariaExpanded={menu !== null}
                onClick={openMenu}
              />
            </span>
          )}
        </div>
        {state.running && (
          <ProgressBar percent={state.running.done * 100} active label={t("desk.state.running")} />
        )}
      </section>

      <Rows>
        <SettingRow label={t("desk.lastBackup")}>
          <span className="text-sm text-stone-text tabular-nums">{state.lastBackup ? relativeTime(t, state.lastBackup.at) : t("desk.notYet")}</span>
        </SettingRow>
        <SettingRow label={t("desk.nextBackup")}>
          <span className="text-sm text-stone-text tabular-nums">
            {!state.nextAt
              ? t("desk.notPlanned")
              : state.nextAt * 1000 <= Date.now()
                ? t("desk.dueSince").replace("{time}", () => formatRecent(state.nextAt, lang))
                : formatRecent(state.nextAt, lang)}
          </span>
        </SettingRow>
        <SettingRow label={t("desk.plannedBy")}>
          <span data-desk-planner={plansHere(state) ? "here" : "home"} className="text-sm text-stone-text wrap-anywhere">
            {plansHere(state) ? t("desk.plannedHere") : home}
          </span>
        </SettingRow>
      </Rows>

      <section aria-labelledby="desk-folders" className="flex flex-col gap-2">
        <h2 id="desk-folders" className="flex items-center gap-1.5 px-1 text-sm font-semibold text-stone-textSub">
          {t("desk.folders")}
          <InfoBubble tip={plansHere(state) ? t("desk.foldersTipHere") : t("desk.foldersTip").replace("{home}", () => home)} />
        </h2>
        {state.folders.length === 0 && <p className="px-1 text-sm text-stone-textMuted">{t(plansHere(state) ? "desk.noFoldersHere" : "desk.noFolders")}</p>}
        <ul className="flex flex-col gap-1.5 empty:hidden">
          {state.folders.map((folder, i) => (
            <li key={folder.id} style={{ "--row-i": String(i) } as CSSProperties} className="flex items-center gap-3 glim-card px-3 py-2.5 glim-stagger-row">
              <span className="flex flex-none text-stone-textMuted [&>svg]:h-4 [&>svg]:w-4" aria-hidden="true">
                <IconFolder />
              </span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="text-sm font-semibold text-stone-text wrap-anywhere">{folder.name}</span>
                <bdi dir="ltr" className="truncate text-start font-mono text-xs text-stone-textMuted" title={folder.path}>
                  {folder.path}
                </bdi>
              </span>
              <span className="flex-none text-xs text-stone-textMuted tabular-nums">
                {folder.lastBackup ? relativeTime(t, folder.lastBackup) : t("desk.state.never")}
              </span>
            </li>
          ))}
        </ul>
      </section>

      <Button label={t("desk.openApp")} labelKey="desk.openApp" glyph={<IconDashboard />} tone="neutral" onClick={() => void openMain()} />

      {menu && (
        <ActionMenu
          label={t("desk.pause")}
          actions={[
            { id: "hour", label: t("desk.pauseHour"), glyph: <IconHourglass />, onSelect: () => void pause("hour") },
            { id: "tomorrow", label: t("desk.pauseTomorrow"), glyph: <IconCalendar />, onSelect: () => void pause("tomorrow") },
            { id: "open", label: t("desk.pauseOpen"), glyph: <IconPause />, onSelect: () => void pause("open") },
          ]}
          place={menu}
          onClose={() => setMenu(null)}
        />
      )}
    </div>
  );
}
