import { useEffect, useState } from "react";

import type { FileEntry } from "../../lib/api";
import { checkImageDownload, extractImageFiles, getImageMounts, imageDownloadURL, listImageFiles, mountImage, unmountImage, type DiskImage, type ImageMount } from "../../lib/disks";
import { useT } from "../../lib/i18n";
import { placementErrorText } from "../../lib/placementCodes";
import { formatRecent } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { Button } from "../Button";
import { FolderBrowser } from "../FolderBrowser";
import { IconLink, IconUnlink } from "../glyphs";
import { IconDownload } from "../navGlyphs";
import { Selector } from "../Selector";
import { SnapshotFileTree, type LazyFolders } from "../SnapshotFileTree";

/**
 * ImageBrowser opens an image as a tree, one folder per partition, and copies
 * the files picked in it to a folder. The disk stays as it is. The folder
 * picker opens in startFolder, on the rescue stick the folder its sticks
 * show up in.
 */
export function ImageBrowser({ images, startImage, hostMountRoot, startFolder = "" }: { images: DiskImage[]; startImage?: string; hostMountRoot: string; startFolder?: string }) {
  const { t, lang } = useT();
  const { push } = useToast();
  const [imageId, setImageId] = useState(startImage && images.some((i) => i.id === startImage) ? startImage : (images[0]?.id ?? ""));
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [target, setTarget] = useState(startFolder);
  const [busy, setBusy] = useState(false);
  // next is where each big folder's following page starts; opened keeps a
  // folder from being asked for twice.
  const [next, setNext] = useState<Map<string, string>>(new Map());
  const [opened, setOpened] = useState<Set<string>>(new Set());
  const [inFlight, setInFlight] = useState<Set<string>>(new Set());
  const [supported, setSupported] = useState(false);
  const [mounts, setMounts] = useState<ImageMount[]>([]);
  const [canMount, setCanMount] = useState<{ ok: boolean; missing: string }>({ ok: true, missing: "" });
  const [mounting, setMounting] = useState(false);

  useEffect(() => {
    if (!imageId) return;
    let alive = true;
    setLoading(true);
    setPicked(new Set());
    setNext(new Map());
    setOpened(new Set());
    listImageFiles(imageId)
      .then((res) => {
        if (!alive) return;
        setFiles(res.files.map((f) => ({ path: f.path, type: f.type, size: f.size ?? 0 })));
        setFailed(res.ok ? null : t("disks.browseFailed"));
      })
      .catch(() => alive && setFailed(t("disks.browseFailed")))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [imageId, t]);

  useEffect(() => {
    getImageMounts()
      .then((res) => {
        setSupported(res.supported);
        setMounts(res.mounts ?? []);
        setCanMount({ ok: res.available, missing: res.reason });
      })
      .catch(() => undefined);
  }, []);

  async function load(folder: string, after: string) {
    setInFlight((s) => new Set(s).add(folder));
    const res = await listImageFiles(imageId, folder, after).catch(() => null);
    setInFlight((s) => {
      const out = new Set(s);
      out.delete(folder);
      return out;
    });
    if (!res?.ok) {
      push(t("disks.browseFailed"), "fail");
      return;
    }
    setFiles((fs) => [...fs, ...res.files.map((f) => ({ path: f.path, type: f.type, size: f.size ?? 0 }))]);
    setNext((m) => {
      const out = new Map(m);
      if (res.next) out.set(folder, res.next);
      else out.delete(folder);
      return out;
    });
  }

  const lazy: LazyFolders = {
    onOpen: (folder) => {
      if (opened.has(folder)) return;
      setOpened((s) => new Set(s).add(folder));
      void load(folder, "");
    },
    onMore: (folder) => void load(folder, next.get(folder) ?? ""),
    more: new Set(next.keys()),
    loading: inFlight,
    moreLabel: t("common.loadMore"),
  };

  async function extract() {
    setBusy(true);
    const res = await extractImageFiles(imageId, [...picked], target).catch(() => null);
    setBusy(false);
    if (res?.ok) {
      push(t("disks.extracted", res.count).replace("{target}", target), "success");
      setPicked(new Set());
    } else push(res?.code ? placementErrorText(t, lang, res, "disks.extractFailed") : t("disks.extractFailed"), "fail");
  }

  const [onlyPick] = picked.size === 1 ? picked : [];
  const pickedFile = onlyPick !== undefined && files.some((f) => f.path === onlyPick && f.type === "file");

  // The server is asked first, so a refusal reads as a message and no error
  // page gets saved as the file.
  async function download() {
    const res = await checkImageDownload(imageId, onlyPick).catch(() => null);
    if (!res?.ok) {
      push(res?.error || t("disks.downloadFailed"), "fail");
      return;
    }
    const a = document.createElement("a");
    a.href = imageDownloadURL(imageId, onlyPick);
    a.download = "";
    document.body.appendChild(a);
    a.click();
    a.remove();
  }

  const mounted = mounts.find((m) => m.image === imageId);

  async function toggleMount() {
    if (!mounted && !canMount.ok) {
      push(t("disks.mountNeeds").replace("{what}", canMount.missing), "fail");
      return;
    }
    setMounting(true);
    const res = mounted ? await unmountImage(imageId).catch(() => null) : await mountImage(imageId).catch(() => null);
    setMounting(false);
    if (!res?.ok) {
      push(t("disks.mountFailed"), "fail");
      return;
    }
    setMounts((all) => (mounted ? all.filter((m) => m.image !== imageId) : [...all, { image: imageId, point: (res as { point?: string }).point ?? "" }]));
  }

  return (
    <div className="flex flex-col gap-4" data-image-browser>
      <Selector
        items={images.slice(0, 6).map((i) => ({ id: i.id, label: formatRecent(i.at, lang) }))}
        label={t("disks.pickState")}
        select="one"
        activation="manual"
        inline
        active={imageId}
        onChange={setImageId}
      />
      <div className="flex flex-col gap-2 text-xs">
        <SnapshotFileTree
          files={files}
          loading={loading}
          error={failed}
          filter={filter}
          onFilterChange={setFilter}
          lazy={lazy}
          selected={picked}
          onToggle={(path) => {
            const next = new Set(picked);
            if (next.has(path)) next.delete(path);
            else next.add(path);
            setPicked(next);
          }}
          t={t}
        />
      </div>
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0 flex-1 basis-72">
          <FolderBrowser label={t("disks.extractTo")} value={target} hostMountRoot={hostMountRoot} onChange={setTarget} placeholder={t("disks.extractPlaceholder")} />
        </div>
        <Button label={t("disks.download")} labelKey="disks.download" glyph={<IconDownload />} onClick={() => void download()} disabled={!pickedFile} />
        <Button
          label={picked.size > 0 ? t("disks.extractCount", picked.size) : t("disks.extract")}
          labelKey="disks.extract"
          glyph={<IconDownload />}
          tone="accent"
          onClick={() => void extract()}
          disabled={picked.size === 0 || target === "" || busy}
          busy={busy}
        />
      </div>
      {supported && (
        <div className="flex flex-wrap items-center gap-3">
          <Button label={mounted ? t("disks.unmount") : t("disks.mount")} labelKey={null} glyph={mounted ? <IconUnlink /> : <IconLink />} onClick={() => void toggleMount()} busy={mounting} />
          {mounted && <span className="text-xs text-stone-textSub">{t("disks.mounted").replace("{point}", mounted.point)}</span>}
        </div>
      )}
    </div>
  );
}
