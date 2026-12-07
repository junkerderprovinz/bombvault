// The whole disks of this computer as images, beside its folders. The page
// lists the image sets, says how the rescue stick stands and leads to the
// restore, which writes an image back onto a disk.
import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";

import { Badge } from "../components/Badge";
import { Button } from "../components/Button";
import { formatCadence } from "../components/CadenceBuilder";
import { setDisks, useDiskData } from "../components/disks/diskData";
import { PartitionBar } from "../components/disks/PartitionBar";
import { IconDesktop, IconForward } from "../components/glyphs";
import { IconAdd, IconFlash, IconRestore } from "../components/navGlyphs";
import { PageAction, PageActions } from "../components/PageActions";
import { PageTitle } from "../components/PageTitle";
import { RowGlyph } from "../components/storage/rows";
import { rescueMedia, type DiskSet, type RescueMedia } from "../lib/disks";
import { humanBytes } from "../lib/forecast";
import { useT, type TranslationKey } from "../lib/i18n";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { formatRecent } from "../lib/reltime";
import { Card, hueCounter } from "./settings/shared";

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

/** stickState is how the rescue stick stands, for the line on this page. */
function stickState(media: RescueMedia | null): { tone: "ok" | "warn"; label: TranslationKey; line: TranslationKey } | null {
  if (!media) return null;
  const stick = media.sticks.find((s) => s.version);
  if (!stick) return { tone: "warn", label: "disks.stick.none", line: "disks.stick.noneLine" };
  if (stick.version !== media.version) return { tone: "warn", label: "disks.stick.old", line: "disks.stick.oldLine" };
  return { tone: "ok", label: "disks.stick.ready", line: "disks.stick.readyLine" };
}

export function Disks() {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const { data, failed, reload } = useDiskData();
  const [media, setMedia] = useState<RescueMedia | null>(null);
  const hue = hueCounter();

  useEffect(() => {
    rescueMedia()
      .then((res) => res.ok && setMedia(res.media))
      .catch(() => undefined);
  }, []);

  const stick = stickState(media);
  const oldStick = media?.sticks.find((s) => s.version);

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle>{t("disks.title")}</PageTitle>
      {failed && !data ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-sm text-statusWarn">{t("disks.loadFailed")}</p>
          <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={reload} />
        </div>
      ) : !data ? (
        <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>
      ) : (
        <>
          <Card title={t("disks.sets")} hint={t("disks.setsHint")} hueIndex={hue()}>
            {data.sets.length === 0 ? (
              <EmptyState
                nested
                glyph={<IconDesktop />}
                title={t("disks.empty")}
                hint={t("disks.emptyHint")}
                action={<Button label={t("disks.add")} labelKey="disks.add" glyph={<IconAdd />} tone="accent" onClick={() => navigate("/disks/sets/new")} />}
              />
            ) : (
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
            )}
          </Card>

          {stick && (
            <Card title={t("disks.rescue")} hint={t("disks.rescueHint")} hueIndex={hue()}>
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
                  <span className="text-xs text-stone-textMuted">
                    {t(stick.line)
                      .replace("{where}", oldStick?.where ?? "")
                      .replace("{old}", oldStick?.version ?? "")
                      .replace("{version}", media?.version ?? "")}
                  </span>
                </span>
                <span className="flex text-stone-textMuted [&_svg]:h-4 [&_svg]:w-4">
                  <IconForward />
                </span>
              </Link>
            </Card>
          )}
        </>
      )}

      {data && (
        <PageActions>
          {data.sets.length > 0 && (
            <PageAction label={t("disks.restore")} glyph={<IconRestore />} onClick={() => navigate("/disks/restore")} />
          )}
          <span data-spot="disks-add" className="flex">
            <PageAction primary label={t("disks.add")} glyph={<IconAdd />} onClick={() => navigate("/disks/sets/new")} />
          </span>
        </PageActions>
      )}
    </div>
  );
}
