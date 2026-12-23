import { RetentionPreview } from "../../../components/RetentionPreview";
import { useT } from "../../../lib/i18n";
import { Card } from "../shared";

/** RetentionCard shows what the keep rules, which each storage location holds
 *  on its own page, delete with the next run. */
export function RetentionCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();

  return (
    <div id="retention" className="scroll-mt-6">
      <Card title={t("storage.keep.title")} hueIndex={hueIndex} newId="settings-retention">
        <RetentionPreview t={t} />
      </Card>
    </div>
  );
}
