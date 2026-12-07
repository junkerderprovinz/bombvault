import { useState } from "react";
import { getSettings, type Settings } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { useOffsiteKeptOff } from "../../lib/offsiteChoice";
import { putSettingsPatch } from "../../lib/settingsPatch";
import { useToast } from "../../lib/toast";
import { ToggleRow } from "../../pages/settings/shared";
import { EXACT_CADENCE_MODES } from "../CadenceBuilder";
import { PlanButton } from "../PlanButton";
import { SettingRow } from "../storage/rows";

// What a copy plan of its own starts from, as on the Schedule page.
const NEW_COPY_PLAN = "daily 05:00";

/**
 * DesktopPlanRows are the plans every folder shares, which the desktop app
 * keeps at each folder since it has no Schedule page: the plan of the folders
 * without one of their own, the plan of the copies to the other storage
 * locations, and whether a missed backup runs after the computer starts.
 */
export function DesktopPlanRows({ stored, ownPlan, hueIndex, onChanged }: { stored: Settings; ownPlan: boolean; hueIndex: number; onChanged: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const keptOff = useOffsiteKeptOff();
  const [settings, setSettings] = useState(stored);
  const [busy, setBusy] = useState(false);

  // The settings are read again first, so a change made elsewhere since the
  // page opened is not written back over.
  async function save(patch: Partial<Settings>) {
    const before = settings;
    setSettings({ ...settings, ...patch });
    setBusy(true);
    try {
      const read = await getSettings();
      const { res } = await putSettingsPatch(read.ok ? read.settings : settings, read.ok ? read.revision : undefined, patch);
      if (res.ok) onChanged();
      else {
        setSettings(before);
        push(res.error ?? t("schedule.updateFailed"), "fail");
      }
    } catch (err) {
      setSettings(before);
      push(err instanceof Error ? err.message : t("schedule.updateFailed"), "fail");
    } finally {
      setBusy(false);
    }
  }

  const ownCopies = settings.filesOffsiteSchedule.trim() !== "";

  return (
    <div data-desktop-plans className="flex flex-col gap-4 border-t border-stone-border/60 pt-3">
      {!ownPlan && (
        <SettingRow label={t("desktop.folderPlan")} hint={t("desktop.folderPlanHint")}>
          <PlanButton
            label={t("desktop.folderPlan")}
            value={settings.filesSchedule}
            onChange={(filesSchedule) => void save({ filesSchedule })}
            disabled={busy}
            hueIndex={hueIndex}
          />
        </SettingRow>
      )}
      {keptOff === false && (
        <>
          <ToggleRow
            label={t("desktop.copyPlan")}
            hint={t("desktop.copyPlanHint")}
            checked={ownCopies}
            disabled={busy}
            onChange={(on) => void save({ filesOffsiteSchedule: on ? NEW_COPY_PLAN : "" })}
          />
          {ownCopies && (
            <SettingRow label={t("entry.settings.plan")}>
              <PlanButton
                label={t("desktop.copyPlan")}
                value={settings.filesOffsiteSchedule}
                onChange={(filesOffsiteSchedule) => void save({ filesOffsiteSchedule })}
                modes={EXACT_CADENCE_MODES}
                disabled={busy}
                hueIndex={hueIndex}
              />
            </SettingRow>
          )}
        </>
      )}
      <ToggleRow
        label={t("settings.catchUpMissed")}
        hint={t("desktop.catchUpHint")}
        checked={settings.catchUpMissed}
        disabled={busy}
        onChange={(catchUpMissed) => void save({ catchUpMissed })}
      />
    </div>
  );
}
