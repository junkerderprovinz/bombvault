import type { TimelineDomain, TimelinePlace, ZFSDatasetView } from "../../lib/api";
import { repoDisplayName } from "../../lib/directRepo";
import { useT } from "../../lib/i18n";
import { isolateLtr, withLtrPlaceholder } from "../../lib/ltrFragments";
import { useLocalName } from "../../lib/useLocalName";
import type { useTimeline } from "../../lib/useTimeline";
import { Card } from "../../pages/settings/shared";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { IconRetry } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import { IconCheck, IconCloud, IconLocal } from "../navGlyphs";
import { RowGlyph, Rows, SettingRow } from "../storage/rows";
import { ReplicaPlaceRow } from "../zfs/replica/ReplicaPlaceRow";
import { ZFSSitesLine } from "../zfs/ZFSSitesLine";

/** An entry's timeline as the page reads it once for all its cards. */
export type TimelineState = ReturnType<typeof useTimeline> & { domain: TimelineDomain };

/** usePlaceLabel names a place of the timeline the way the storage pages do. */
export function usePlaceLabel(places: TimelinePlace[], domain: TimelineDomain): (place: string) => string {
  const { t } = useT();
  const local = useLocalName(domain);
  return (place) => {
    const p = places.find((x) => x.place === place);
    return (p && repoDisplayName(t, p.label, p.directOf)) || local;
  };
}

/** damagedSnapshotOf is the snapshot that keeps a place from being listed, if one does. */
export function damagedSnapshotOf(p: TimelinePlace): string | undefined {
  return p.code === "snapshot-damaged" ? p.snapshotId : undefined;
}

/** DamagedSnapshot names the snapshot that keeps a place from being listed and
 *  the restic command that removes it. */
export function DamagedSnapshot({ id, className }: { id: string; className?: string }) {
  const { t } = useT();
  const text = t("timeline.snapshotDamaged").replace("{id}", () => isolateLtr(id));
  return <p className={className}>{withLtrPlaceholder(text, "{command}", `restic repair snapshots --forget ${id}`)}</p>;
}

/**
 * BackupPlaces lists the storage locations that hold the entry's backups and
 * how many each holds. A location off the premises is read only when asked,
 * because listing it takes time, and says so until then. A ZFS entry lists
 * its replica below them, and how many sites the server counts with it. An
 * entry that only replicates writes to none of them, so it lists only those
 * still holding backups of it.
 */
export function BackupPlaces({
  timeline,
  replicaOf,
  replicaOnly = false,
  hueIndex,
}: {
  timeline: TimelineState;
  replicaOf?: ZFSDatasetView;
  replicaOnly?: boolean;
  hueIndex: number;
}) {
  const { t } = useT();
  const { places, rows, reading, loadPlace, domain } = timeline;
  const labelOf = usePlaceLabel(places, domain);
  const countAt = (place: string) => rows.filter((row) => row.places.some((m) => m.place === place)).length;
  const shown = replicaOnly ? places.filter((p) => p.state === "read" && countAt(p.place) > 0) : places;
  if (shown.length === 0 && !replicaOf) return null;

  return (
    <Card title={t("storage.title")} hint={t("entry.places.hint")} hueIndex={hueIndex}>
      <Rows>
        {shown.map((p) => {
          const count = countAt(p.place);
          const busy = reading.has(p.place);
          const damaged = p.state === "unreadable" ? damagedSnapshotOf(p) : undefined;
          return (
            <SettingRow
              key={p.place}
              label={labelOf(p.place)}
              glyph={<RowGlyph>{p.remote ? <IconCloud /> : <IconLocal />}</RowGlyph>}
              note={
                p.kind === "earlier" || damaged ? (
                  <>
                    {p.kind === "earlier" && t("entry.places.earlier")}
                    {damaged && <DamagedSnapshot id={damaged} />}
                  </>
                ) : undefined
              }
            >
              {busy ? (
                <Badge tone="active">{t("entry.places.reading")}</Badge>
              ) : p.state === "read" ? (
                <Badge tone="muted">
                  <i aria-hidden="true" className="h-[7px] w-[7px] flex-none rounded-full bg-statusOkSolid" />
                  {t("entry.places.count", count)}
                </Badge>
              ) : p.state === "unreadable" ? (
                <>
                  <Badge tone="warn">
                    {t("entry.places.unreadable")}
                    <InfoBubble tip={p.error || t("entry.places.unreadableHint")} onAccent />
                  </Badge>
                  <Button
                    label={t("restoreCheck.recheck")}
                    labelKey="restoreCheck.recheck"
                    glyph={<IconRetry />}
                    onClick={() => void loadPlace(p.place)}
                  />
                </>
              ) : (
                <>
                  <Badge tone="neutral">{t("zfs.notChecked")}</Badge>
                  <Button
                    label={t("timeline.check")}
                    labelKey="timeline.check"
                    glyph={<IconCheck />}
                    onClick={() => void loadPlace(p.place)}
                  />
                </>
              )}
            </SettingRow>
          );
        })}
        {replicaOf && <ReplicaPlaceRow itemId={replicaOf.id} name={replicaOf.dataset} />}
      </Rows>
      {replicaOf && <ZFSSitesLine item={replicaOf} />}
    </Card>
  );
}
