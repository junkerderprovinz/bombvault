import { useState } from "react";
import { InfoBubble } from "../../../components/InfoBubble";
import { Notice } from "../../../components/Notice";
import { NumberField } from "../../../components/NumberField";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { useT } from "../../../lib/i18n";
import { tLtr, withLtrPlaceholder } from "../../../lib/ltrFragments";
import { useDesktopApp } from "../../../lib/usePlatform";
import { SettingsBackupCard } from "../SettingsBackupCard";
import { SettingsPortabilityCard } from "../SettingsPortabilityCard";
import { Card, ToggleRow, hueCounter, type SaveState } from "../shared";
import { useSettings } from "../settingsStore";

const NUMBER = "rounded-control bg-stone-surface2 px-3 py-1.5 text-sm text-stone-text glim-field-focus w-28";

// age 1.4 warns about classic X25519 keys and later versions will refuse them.
function onlyClassicRecipients(list: string): boolean {
  const keys = list
    .split("\n")
    .filter((line) => !line.trim().startsWith("#"))
    .flatMap((line) => line.split(/\s+/))
    .filter(Boolean)
    .map((key) => key.toLowerCase());
  return keys.length > 0 && keys.every((key) => key.startsWith("age1") && !key.startsWith("age1pq1"));
}

export function SystemPage() {
  const { t } = useT();
  const desktopApp = useDesktopApp();
  const {
    settings,
    setSettings,
    save,
    debouncedSave,
    applyImportedSettings,
    fieldPulse,
    autoSaveField,
    mergedFieldBusy,
    mergedFieldShake,
  } = useSettings();
  const [, setSaveState] = useState<SaveState>("idle");
  const [, setSaveError] = useState<string | null>(null);

  function saveNumber(key: "resticCacheMaxMB" | "backupCores" | "backupMemoryMB", raw: string) {
    const n = Math.max(0, parseInt(raw, 10) || 0);
    setSettings((prev) => (prev ? { ...prev, [key]: n } : prev));
    debouncedSave(key, () => void save({ [key]: n }, setSaveState, setSaveError));
  }

  const nextHue = hueCounter();
  const exportEncryption = (
    <div className="flex flex-col gap-3 border-t border-stone-border pt-4">
      <ToggleRow
        label={t("export.encrypt.enable")}
        hint={`${t("export.encrypt.hint")} ${t("export.encrypt.ageInfo")} ${t("export.encrypt.enableHint")} ${t("export.encrypt.kitSealed")}`}
        checked={settings.exportEncryptEnabled}
        onChange={(v) => void autoSaveField("exportEncryptEnabled", v, setSaveState, setSaveError)}
        disabled={mergedFieldBusy.exportEncryptEnabled}
        shakeNonce={mergedFieldShake.exportEncryptEnabled}
        pulseNonce={fieldPulse.exportEncryptEnabled}
      />
      {settings.exportEncryptEnabled && (
        <>
          <label className="flex flex-col gap-1">
            <span className="flex items-center gap-1.5 text-xs text-stone-textSub">
              {t("export.encrypt.recipients")}
              <InfoBubble tip={t("export.encrypt.recipientsHint")} />
            </span>
            <textarea
              value={settings.exportAgeRecipients}
              spellCheck={false}
              rows={3}
              onChange={(e) => {
                const v = e.target.value;
                setSettings((prev) => (prev ? { ...prev, exportAgeRecipients: v } : prev));
                debouncedSave("exportAgeRecipients", () =>
                  void save({ exportAgeRecipients: v }, setSaveState, setSaveError)
                );
              }}
              placeholder={t("export.encrypt.recipientsPlaceholder")}
              dir="ltr"
              className="rounded-control bg-stone-surface2 px-3 py-2 text-start font-mono text-sm text-stone-text glim-field-focus"
            />
            {!settings.exportAgeRecipients.trim() && (
              <span className="text-xs text-statusFail">{t("export.encrypt.recipientsRequired")}</span>
            )}
          </label>
          {onlyClassicRecipients(settings.exportAgeRecipients) && (
            <Notice dismissKey="export-classic-age-keys">
              {withLtrPlaceholder(t("export.encrypt.recipientsClassic"), "{command}", "age-keygen -pq -o key.txt")}
            </Notice>
          )}
        </>
      )}
    </div>
  );

  // A computer takes GlimStone's settings backup, every setting in one file
  // with an optional password. A server keeps its card with the preview of
  // what an import changes and the question for each new target.
  return (
    <>
      {desktopApp ? (
        <SettingsBackupCard hueIndex={nextHue()} applyImport={applyImportedSettings}>
          {exportEncryption}
        </SettingsBackupCard>
      ) : (
        <SettingsPortabilityCard t={t} hueIndex={nextHue()} applyImport={applyImportedSettings}>
          {exportEncryption}
        </SettingsPortabilityCard>
      )}

      <Card title={t("tile.system.performance")} hint={t("tile.system.performanceHint")} hueIndex={nextHue()}>
        <Rows>
          <SettingRow label={t("settings.cacheLimitLabel")} hint={tLtr(t, "settings.cacheHint")}>
            <NumberField
              min={0}
              value={settings.resticCacheMaxMB}
              aria-label={t("settings.cacheLimitLabel")}
              onChange={(e) => saveNumber("resticCacheMaxMB", e.target.value)}
              className={NUMBER}
            />
          </SettingRow>
          <SettingRow label={t("settings.coresLabel")} hint={t("settings.coresHint")}>
            <NumberField
              min={0}
              value={settings.backupCores}
              aria-label={t("settings.coresLabel")}
              onChange={(e) => saveNumber("backupCores", e.target.value)}
              className={NUMBER}
            />
          </SettingRow>
          <SettingRow label={t("settings.memoryLabel")} hint={t("settings.memoryHint")} newId="backup-memory-limit">
            <NumberField
              min={0}
              value={settings.backupMemoryMB}
              aria-label={t("settings.memoryLabel")}
              onChange={(e) => saveNumber("backupMemoryMB", e.target.value)}
              className={NUMBER}
            />
          </SettingRow>
        </Rows>
      </Card>
    </>
  );
}
