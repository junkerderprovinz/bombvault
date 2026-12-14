import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";

import { listDisks } from "../../lib/disks";
import { useT } from "../../lib/i18n";
import { Card } from "../../pages/settings/shared";
import { Button } from "../Button";
import { IconForward } from "../glyphs";

/**
 * CloneCard offers to copy a disk straight onto another, on the backups page of
 * the desktop app. It stays away until the computer shows two disks.
 */
export function CloneCard({ hueIndex }: { hueIndex: number }) {
  const { t } = useT();
  const navigate = useNavigate();
  const [two, setTwo] = useState(false);

  useEffect(() => {
    listDisks()
      .then((res) => setTwo((res.disks?.length ?? 0) >= 2))
      .catch(() => undefined);
  }, []);

  if (!two) return null;
  return (
    <Card title={t("disks.clone.title")} hint={t("disks.clone.line")} hueIndex={hueIndex}>
      <p className="text-sm text-stone-textSub">{t("disks.clone.cardText")}</p>
      <div>
        <Button label={t("disks.clone.open")} labelKey="disks.clone.open" glyph={<IconForward />} tone="neutral" onClick={() => navigate("/disks/clone")} />
      </div>
    </Card>
  );
}
