import { useEffect, useState } from "react";
import { Link } from "react-router-dom";

import { formatCadence } from "../CadenceBuilder";
import { Badge } from "../Badge";
import { Note } from "../entry/Note";
import { IconDesktop, IconForward } from "../glyphs";
import { IconFlash } from "../navGlyphs";
import { RowGlyph } from "../storage/rows";
import { rescueMedia, type DiskSet, type RescueMedia } from "../../lib/disks";
import { humanBytes } from "../../lib/forecast";
import { useT, type TranslationKey } from "../../lib/i18n";
import { formatRecent } from "../../lib/reltime";
import { Card } from "../../pages/settings/shared";
import { setDisks, useDiskData } from "./diskData";
import { PartitionBar } from "./PartitionBar";

function SetRow({ set, line, bars }: { set: DiskSet; line: string; bars: React.ReactNode }) {
  const { t, lang } = useT();
  return (
    <li className="border-t border-stone-border first:border-t-0">
      <Link
        to={`/disks/sets/${encodeURIComponent(set.id)}`}
        data-disk-set={set.id}
        className="flex min-h-[50px] flex-wrap items-center gap-x-3 gap-y-2 rounded-control px-1.5 py-2.5 hover:bg-hover"
      >
        <RowGlyph>
          <IconDesktop />
        </RowGlyph>
        <span className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
          <span className="truncate text-sm font-semibold text-stone-text">{set.name}</span>
          <span className="text-xs text-stone-textMuted">{line}</span>
        </span>
        <span className="hidden w-56 flex-none flex-col gap-1 md:flex">{bars}</span>
        <Badge tone={set.lastImage === 0 ? "warn" : set.lastOk ? "neutral" : "fail"} size="large" className="whitespace-nowrap">
          {set.lastImage > 0 && set.lastOk && <span className="h-[7px] w-[7px] flex-none rounded-full bg-statusOkSolid" />}
          <span className="tabular-nums">
            {set.lastImage === 0 ? t("disks.noImageYet") : set.lastOk ? formatRecent(set.lastImage, lang) : t("run.statusFailed")}
          </span>
        </Badge>
      </Link>
    </li>
  );
}

/** stickState is how the rescue stick stands, for its line below the images.
 *  media is undefined while the computer looks for sticks, which takes Windows
 *  several seconds, and null where the app makes none. */
function stickState(
  media: RescueMedia | null | undefined,
): { tone: "ok" | "warn" | "neutral"; label: TranslationKey; line?: TranslationKey } | null {
  if (media === undefined) return { tone: "neutral", label: "dashboard.checking" };
  if (!media) return null;
  const stick = media.sticks.find((s) => s.version);
  if (!stick) return { tone: "warn", label: "disks.stick.none", line: "disks.stick.noneLine" };
  if (stick.version !== media.version) return { tone: "warn", label: "disks.stick.old", line: "disks.stick.oldLine" };
  return { tone: "ok", label: "disks.stick.ready", line: "disks.stick.readyLine" };
}

/**
 * DiskSets is the images of the computer's whole disks on the backups page of
 * the desktop app, below its folders, with the rescue stick that writes them
 * back. It stays away until the first disk is added.
 */
export function DiskSets({ firstHue }: { firstHue: number }) {
  const { t, lang } = useT();
  const { data, refused } = useDiskData();
  const [media, setMedia] = useState<RescueMedia | null>();

  useEffect(() => {
    rescueMedia()
      .then((res) => setMedia(res.ok ? res.media : null))
      .catch(() => setMedia(null));
  }, []);

  if (!data || data.sets.length === 0) return null;
  const stick = stickState(media);
  const oldStick = media?.sticks.find((s) => s.version);

  return (
    <>
      <Card title={t("disks.sets")} hint={t("disks.setsHint")} hueIndex={firstHue}>
        {refused === "admins-only" && (
          <Note tone="warn" hint={t("disks.refuse.adminsOnlyHint")}>
            {t("disks.refuse.adminsOnly")}
          </Note>
        )}
        <ul className="flex flex-col">
          {data.sets.map((set) => {
            const disks = setDisks(set, data.disks);
            const where = data.locations.find((l) => l.id === set.target)?.name;
            const line = [
              disks.map((d) => d.model).join(", "),
              formatCadence(set.schedule, t, lang) || t("cadence.off"),
              where,
              set.storedBytes > 0 ? t("disks.stored").replace("{size}", humanBytes(set.storedBytes)) : undefined,
            ]
              .filter(Boolean)
              .join(" · ");
            return (
              <SetRow
                key={set.id}
                set={set}
                line={line}
                bars={disks.map((d) => (
                  <PartitionBar key={d.id} disk={d} compact />
                ))}
              />
            );
          })}
        </ul>
      </Card>

      {stick && (
        <Card title={t("disks.rescue")} hint={t("disks.rescueHint")} hueIndex={firstHue + 1}>
          <Link
            to="/disks/rescue"
            data-rescue-state={stick.tone}
            className="-mx-1.5 flex flex-wrap items-center gap-3 rounded-control px-1.5 py-1.5 hover:bg-hover"
          >
            <RowGlyph>
              <IconFlash />
            </RowGlyph>
            <span className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
              <span className="flex flex-wrap items-center gap-2 text-sm font-semibold text-stone-text">
                {t("disks.stick.title")}
                <Badge tone={stick.tone} size="small">
                  {t(stick.label)}
                </Badge>
              </span>
              {stick.line && (
                <span className="text-xs text-stone-textMuted">
                  {t(stick.line)
                    .replace("{where}", oldStick?.where ?? "")
                    .replace("{old}", oldStick?.version ?? "")
                    .replace("{version}", media?.version ?? "")}
                </span>
              )}
            </span>
            <span className="flex text-stone-textMuted [&_svg]:h-4 [&_svg]:w-4">
              <IconForward />
            </span>
          </Link>
        </Card>
      )}
    </>
  );
}
