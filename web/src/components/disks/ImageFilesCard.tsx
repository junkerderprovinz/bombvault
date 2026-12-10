import { useEffect, useState, type CSSProperties } from "react";
import { useSearchParams } from "react-router-dom";

import { hueVars } from "../../lib/appearance";
import { listDiskImages, listDiskSets, type DiskImage, type DiskSet } from "../../lib/disks";
import { useT } from "../../lib/i18n";
import { formatRecent } from "../../lib/reltime";
import { Card } from "../../pages/settings/shared";
import { IconDesktop } from "../glyphs";
import { IconCheck } from "../navGlyphs";
import { ImageBrowser } from "./ImageBrowser";

/**
 * ImageFilesCard lets the Restore page reach into the disk images for single
 * files: a set is picked like an entry above it, and its image opens as a
 * tree. A link from a set's image opens it straight away.
 */
export function ImageFilesCard({ hueIndex }: { hueIndex: number }) {
  const { t, lang } = useT();
  const [params] = useSearchParams();
  const [sets, setSets] = useState<DiskSet[]>([]);
  const [setId, setSetId] = useState(params.get("set") ?? "");
  const [images, setImages] = useState<DiskImage[] | null>(null);

  useEffect(() => {
    listDiskSets()
      .then((res) => {
        const withImages = (res.sets ?? []).filter((s) => s.lastImage > 0);
        setSets(withImages);
        setSetId((id) => (withImages.some((s) => s.id === id) ? id : ""));
      })
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    if (!setId) return;
    setImages(null);
    listDiskImages(setId)
      .then((res) => setImages(res.images ?? []))
      .catch(() => setImages([]));
  }, [setId]);

  useEffect(() => {
    if (params.get("image")) document.querySelector("[data-image-files]")?.scrollIntoView({ block: "start" });
  }, [params, images]);

  if (sets.length === 0) return null;
  return (
    <Card title={t("disks.filesTitle")} hint={t("disks.filesHint")} hueIndex={hueIndex}>
      <div data-image-files className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {sets.map((s, i) => {
          const on = s.id === setId;
          return (
            <button
              key={s.id}
              type="button"
              aria-pressed={on}
              onClick={() => setSetId(on ? "" : s.id)}
              style={hueVars(i) as CSSProperties}
              className={`glim-hue flex items-center gap-3 rounded-control p-2 text-start transition-colors ${on ? "bg-accentSoft" : "hover:bg-hover"}`}
            >
              <span className="glim-row-glyph flex h-9 w-9 flex-none items-center justify-center rounded-control bg-stone-surface2 [&_svg]:h-[18px] [&_svg]:w-[18px]">
                {on ? <IconCheck /> : <IconDesktop />}
              </span>
              <span className="flex min-w-0 flex-col">
                <span className="truncate text-sm font-semibold text-stone-text">{s.name}</span>
                <span className="truncate text-xs text-stone-textMuted">{t("disks.newestAt").replace("{when}", formatRecent(s.lastImage, lang))}</span>
              </span>
            </button>
          );
        })}
      </div>
      {setId && images && images.length > 0 && <ImageBrowser key={setId} images={images} startImage={params.get("image") ?? undefined} hostMountRoot="" />}
    </Card>
  );
}
