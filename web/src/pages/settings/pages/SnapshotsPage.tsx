import { IconFileImage } from "../../../components/navGlyphs";
import { useT } from "../../../lib/i18n";
import { PageLinkCard } from "../SidebarTile";
import { SnapshotPlansCard } from "../SnapshotPlansCard";
import { hueCounter } from "../shared";

export function SnapshotsPage() {
  const { t } = useT();
  const nextHue = hueCounter();
  return (
    <>
      <SnapshotPlansCard hueIndex={nextHue()} />
      <PageLinkCard
        to="/snapshots"
        label={t("hostSnap.title")}
        sub={t("hostSnap.link.sub")}
        glyph={<IconFileImage />}
        pin="snapshots"
        hueIndex={nextHue()}
      />
    </>
  );
}
