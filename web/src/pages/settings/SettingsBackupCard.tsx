import { useMemo, type ReactNode } from "react";
import { componentText } from "@glimstone/core";
import { BackupCard } from "@glimstone/react/BackupCard";
import { exportSettingsFile, type ImportSettingsResponse } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { importFailure, settingsLocked } from "../../lib/settingsBackup";

/**
 * SettingsBackupCard is the desktop app's export and import of every setting:
 * GlimStone's card, with the file locked by a password if one is typed. The
 * import goes through the page's own write, which adopts the result.
 */
export function SettingsBackupCard({
  hueIndex,
  applyImport,
  children,
}: {
  hueIndex?: number;
  applyImport: (fileText: string, password: string) => Promise<ImportSettingsResponse>;
  children?: ReactNode;
}) {
  const { t, lang } = useT();
  // The title the settings search lists the card under.
  const title = t("settingsIO.title");
  const exportHint = t("settingsIO.passwordHint");
  const text = useMemo(
    () => ({ ...componentText(lang).backupCard, title, exportHint }),
    [lang, title, exportHint],
  );

  return (
    <div data-search-card={title}>
      <BackupCard
        text={text}
        app="BombVault"
        hueIndex={hueIndex}
        // The card offers no seal here, so the password is all the export takes.
        onExport={(password) => exportSettingsFile(password)}
        onImport={async (file, password) => {
          const res = await applyImport(file.text, password);
          if (!res.ok) throw importFailure(t, lang, res);
        }}
        locked={(file) => settingsLocked(file.text)}
      >
        {children}
      </BackupCard>
    </div>
  );
}
