import type { AutoBackupSettings } from "@glimstone/core";
import { useState } from "react";
import { ConfirmButton } from "../../../components/ConfirmButton";
import { UnitField } from "../../../components/glim-local/UnitField";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { useT } from "../../../lib/i18n";
import { tLtr } from "../../../lib/ltrFragments";
import { sizeUnit } from "../../../lib/numberFormat";
import { useDesktopApp } from "../../../lib/usePlatform";
import { SettingsPortabilityCard } from "../SettingsPortabilityCard";
import { Card, hueCounter, type SaveState } from "../shared";
import { useSettings } from "../settingsStore";

export function SystemPage() {
  const { t } = useT();
  const desktopApp = useDesktopApp();
  const {
    settings,
    setSettings,
    save,
    debouncedSave,
    applyImportedSettings,
    autoSaveField,
    autoSaveToggle,
    scheduleField,
    hostMountRoot,
  } = useSettings();
  const [, setSaveState] = useState<SaveState>("idle");
  const [, setSaveError] = useState<string | null>(null);
  const [removingKeys, setRemovingKeys] = useState(false);
  // The folder as typed until the server takes it, with the reason when it does not.
  const [folder, setFolder] = useState<{ typed: string; error?: string } | null>(null);

  function saveNumber(key: "resticCacheMaxMB" | "backupCores" | "backupMemoryMB", value: number) {
    const n = Math.max(0, value);
    setSettings((prev) => (prev ? { ...prev, [key]: n } : prev));
    debouncedSave(key, () => void save({ [key]: n }, setSaveState, setSaveError));
  }

  const plan: AutoBackupSettings = {
    on: settings.copiesOn,
    everyDays: settings.copiesEveryDays,
    at: settings.copiesAt,
    keep: settings.copiesKeep,
    folder: folder?.typed ?? settings.copiesFolder,
  };

  function savePlan(next: AutoBackupSettings) {
    if (next.on !== plan.on) void autoSaveToggle("copiesOn", next.on, setSaveState, setSaveError);
    if (next.everyDays !== plan.everyDays) scheduleField("copiesEveryDays", next.everyDays);
    if (next.at && next.at !== plan.at) scheduleField("copiesAt", next.at);
    if (next.keep !== plan.keep) scheduleField("copiesKeep", next.keep);
    if (next.folder !== plan.folder) {
      setFolder({ typed: next.folder });
      debouncedSave("copiesFolder", () => void saveFolder(next.folder));
    }
  }

  async function saveFolder(typed: string) {
    const settle = (now: { typed: string; error?: string } | null) =>
      setFolder((prev) => (prev?.typed === typed ? now : prev));
    const saved = await save({ copiesFolder: typed.trim() }, setSaveState, setSaveError, undefined, (error) =>
      settle({ typed, error })
    );
    if (saved) settle(null);
  }

  async function removeKeys() {
    const off = { exportEncryptEnabled: false, exportAgeRecipients: "" };
    setRemovingKeys(true);
    if (await save(off, setSaveState, setSaveError)) setSettings((prev) => (prev ? { ...prev, ...off } : prev));
    setRemovingKeys(false);
  }

  const nextHue = hueCounter();

  // The desktop app applies a picked file after one question, a server shows
  // first what the file changes.
  return (
    <>
      <SettingsPortabilityCard
        t={t}
        hueIndex={nextHue()}
        applyImport={(text, password) => {
          setFolder(null);
          return applyImportedSettings(text, password);
        }}
        credentials={settings.exportCredentials}
        onCredentials={(on) => void autoSaveField("exportCredentials", on, setSaveState, setSaveError)}
        plan={plan}
        onPlan={savePlan}
        folderError={folder?.error}
        hostMountRoot={hostMountRoot}
        simple={desktopApp}
      >
        {settings.exportEncryptEnabled && (
          <SettingRow label={t("settingsIO.ageKeys")} note={t("settingsIO.ageKeysLine")}>
            <ConfirmButton
              label={t("signin.remove")}
              labelKey="signin.remove"
              verb="remove"
              warning={t("settingsIO.ageKeysRemove")}
              disabled={removingKeys}
              busy={removingKeys}
              onConfirm={() => void removeKeys()}
            />
          </SettingRow>
        )}
      </SettingsPortabilityCard>

      <Card title={t("tile.system.performance")} hint={t("tile.system.performanceHint")} hueIndex={nextHue()}>
        <Rows>
          <SettingRow label={t("unitFields.cacheLimit")} note={t("unitFields.cacheNote")} hint={tLtr(t, "settings.cacheHint")}>
            <UnitField
              min={0}
              value={settings.resticCacheMaxMB}
              label={t("unitFields.cacheLimit")}
              unit={sizeUnit("megabyte")}
              onChange={(n) => saveNumber("resticCacheMaxMB", n)}
            />
          </SettingRow>
          <SettingRow label={t("unitFields.cores")} note={t("unitFields.coresNote")} hint={t("settings.coresHint")}>
            <UnitField
              min={0}
              value={settings.backupCores}
              label={t("unitFields.cores")}
              onChange={(n) => saveNumber("backupCores", n)}
            />
          </SettingRow>
          <SettingRow
            label={t("unitFields.memory")}
            note={t("unitFields.memoryNote")}
            hint={t("settings.memoryHint")}
            newId="backup-memory-limit"
          >
            <UnitField
              min={0}
              value={settings.backupMemoryMB}
              label={t("unitFields.memory")}
              unit={sizeUnit("megabyte")}
              onChange={(n) => saveNumber("backupMemoryMB", n)}
            />
          </SettingRow>
        </Rows>
      </Card>
    </>
  );
}
