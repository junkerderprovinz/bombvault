import { BackupKeyReveal } from "../../components/recovery/BackupKeyReveal";
import { useT } from "../../lib/i18n";
import { Card } from "./shared";

/** BackupKeyCard shows the key that opens this server's backups, for the day
 *  someone wants to write it down or type it into another server. */
export function BackupKeyCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  return (
    <Card title={t("backupKey.title")} hint={t("backupKey.hint")} hueIndex={hueIndex}>
      <BackupKeyReveal />
    </Card>
  );
}
