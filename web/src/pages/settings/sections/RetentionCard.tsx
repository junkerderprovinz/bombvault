import { Link } from "react-router-dom";

import { InfoBubble } from "../../../components/InfoBubble";
import { RetentionPreview } from "../../../components/RetentionPreview";
import { useT } from "../../../lib/i18n";
import { Card, SubCard } from "../shared";

/** RetentionCard points to the storage locations, which hold every keep rule,
 *  and previews what the next run deletes. */
export function RetentionCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();

  return (
    <div id="retention" className="scroll-mt-6">
      <Card title={t("storage.keep.title")} hueIndex={hueIndex} newId="settings-retention">
        <p className="text-sm text-stone-textSub">{t("settings.retentionWhere")}</p>
        <Link
          to="/storage"
          className="w-fit text-sm text-accentText hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-(--btn-h) pointer-coarse:items-center"
        >
          {t("storage.rules.open")}
        </Link>
        {/* It runs on a button, because it costs one restic call per item per
            repository. */}
        <SubCard title={t("restore.preview")}>
          <div className="flex flex-col gap-4">
            <div data-search-row={t("retentionPreview.title")} className="flex items-center gap-1 text-sm text-stone-text">
              {t("retentionPreview.title")}
              <InfoBubble tip={t("retentionPreview.hint")} />
            </div>
            <RetentionPreview t={t} />
          </div>
        </SubCard>
      </Card>
    </div>
  );
}
