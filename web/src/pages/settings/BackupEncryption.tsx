import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { FieldRow } from "@glimstone/react/FieldRow";
import { Toggle } from "@glimstone/react/Toggle";
import { Button } from "../../components/Button";
import { IconForward } from "../../components/glyphs";
import { BackupKeyReveal } from "../../components/recovery/BackupKeyReveal";
import { useT } from "../../lib/i18n";
import { CryptScene } from "./pictures";
import type { SaveState } from "./shared";
import { useSettings } from "./settingsStore";

/** BackupEncryptionPicture shows what a storage location holds: sealed packs,
 *  or files anyone there can read. */
export function BackupEncryptionPicture() {
  const { t } = useT();
  const { settings } = useSettings();
  return (
    <div data-new="crypt-picture" className="flex flex-col gap-4">
      <CryptScene sealed={settings.encryptionEnabled} />
      <p className="text-center text-sm text-stone-textSub">{t(settings.encryptionEnabled ? "tile.crypt.line" : "tile.crypt.lineOpen")}</p>
    </div>
  );
}

/** BackupEncryptionRows are the key that opens the backups, the switch that
 *  encrypts them and the way to the recovery kit. */
export function BackupEncryptionRows() {
  const { t } = useT();
  const navigate = useNavigate();
  const { settings, fieldPulse, autoSaveField, mergedFieldBusy, mergedFieldShake } = useSettings();
  const [, setSaveState] = useState<SaveState>("idle");
  const [, setSaveError] = useState<string | null>(null);
  const refused = mergedFieldShake.encryptionEnabled ?? 0;
  const saved = fieldPulse.encryptionEnabled ?? 0;

  return (
    <>
      <FieldRow data-search-row={t("backupKey.title")} label={t("backupKey.title")} hint={t("backupKey.hint")}>
        <BackupKeyReveal />
      </FieldRow>
      <FieldRow data-search-row={t("tile.crypt.toggle")} label={t("tile.crypt.toggle")} hint={`${t("settings.encryptionHint")} ${t("settings.encryptionPasswordWhere")}`}>
        <Toggle
          // A new key replays the animation of a save or a refusal.
          key={`${refused}:${saved}`}
          className={refused ? "glim-shake" : saved ? "glim-confirm" : undefined}
          checked={settings.encryptionEnabled}
          onChange={(v) => void autoSaveField("encryptionEnabled", v, setSaveState, setSaveError)}
          disabled={mergedFieldBusy.encryptionEnabled}
        />
      </FieldRow>
      <FieldRow data-search-row={t("recovery.title")} label={t("recovery.title")} hint={t("recovery.rowHint")}>
        <Button label={t("instances.open")} labelKey={null} glyph={<IconForward />} onClick={() => navigate("/settings/restore")} />
      </FieldRow>
    </>
  );
}
