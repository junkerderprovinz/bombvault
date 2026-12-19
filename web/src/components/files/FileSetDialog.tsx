import { useEffect, useId, useState } from "react";
import { getFileSetPreset, patchFileSet } from "../../lib/api";
import { sizeLimitBytes, sizeLimitParts } from "../../lib/sizeLimit";
import type { ExcludePreset, FileSetView, OkEnvelope } from "../../lib/api";
import { PlacementDraft, type PlacementDraftValue } from "../placement/PlacementDraft";
import { placementErrorText } from "../../lib/placementCodes";
import { createPlacedFileSet } from "./createPlacedFileSet";
import { SizeLimitRow } from "./SizeLimitRow";
import { FolderBrowser } from "../FolderBrowser";
import { folderSetError } from "../../lib/folderSetError";
import { folderExample } from "../../lib/hostPath";
import { useT } from "../../lib/i18n";
import { inNode } from "../../lib/nodeScope";
import { Button } from "../Button";
import { InfoBubble } from "../InfoBubble";
import { ExcludesEverythingNote } from "../ExcludesEverythingNote";
import { ExcludePresetPanel } from "../ExcludePresetPanel";
import { SettingRow } from "../storage/rows";
import { ToggleRow } from "../../pages/settings/shared";
import { useToast } from "../../lib/toast";
import { useAndroid, useDesktopApp, useHostOs } from "../../lib/usePlatform";
import { InstanceWindow } from "../../pages/instances/InstanceWindow";

type T = ReturnType<typeof useT>["t"];

// Exported for the page's dom tests, which render it against a mocked client.
export function FileSetDialog({
  initial,
  presetSeed,
  hostMountRoot,
  node,
  t,
  onClose,
  onSaved,
}: {
  /** null = create a new set; a view = edit that set. */
  initial: FileSetView | null;
  /** Pre-fill for a new set opened through "Add preset: Host system config",
   *  the counterpart of the flash domain on generic hosts and TrueNAS.
   *  Ignored when editing; every field stays editable. */
  presetSeed: { name: string; path: string; excludes: string[] } | null;
  hostMountRoot: string;
  /** The node the set lives on, absent for this instance's own sets. */
  node?: { id: string; name: string };
  t: T;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { push } = useToast();
  const { lang } = useT();
  const desktopApp = useDesktopApp();
  const phone = useAndroid();
  const hostOs = useHostOs(desktopApp);
  const nameId = useId();
  const [name, setName] = useState(initial?.name ?? presetSeed?.name ?? "");
  const [path, setPath] = useState(initial?.path ?? presetSeed?.path ?? "");
  const [excludesText, setExcludesText] = useState(
    (initial?.excludes ?? presetSeed?.excludes ?? []).join("\n")
  );
  const [sizeLimit, setSizeLimit] = useState(() => sizeLimitParts(initial?.maxFileSize));
  const [enabled, setEnabled] = useState(initial?.enabled ?? true);
  const [placement, setPlacement] = useState<PlacementDraftValue>({});
  // A set with backups keeps its name, since nothing re-tags its snapshots.
  // Locked here as well as refused by the server, so the reason shows before
  // the attempt.
  const hasBackups = Boolean(initial) && (initial?.lastBackup ?? 0) > 0;
  const [saving, setSaving] = useState(false);
  const [shake, setShake] = useState(0);

  // A set that exists keeps what it backs up: the junk group is offered, and
  // only lines the user applies reach its excludes.
  const [junk, setJunk] = useState<ExcludePreset | null>(null);
  useEffect(() => {
    let alive = true;
    getFileSetPreset()
      .then((res) => {
        if (alive && res.ok && res.junk) setJunk(res.junk);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);
  const excludeLines = excludesText.split("\n").map((line) => line.trim());

  const canSave = name.trim() !== "" && path.trim() !== "" && !saving;

  function createSet(excludes: string[], size: { maxFileSize?: number }): Promise<OkEnvelope & { id?: string }> {
    return createPlacedFileSet(
      { name: name.trim(), path: path.trim(), excludes, ...size, enabled },
      placement,
      (repo) => setPlacement((prev) => ({ ...prev, home: { repo } })),
      (refused) => placementErrorText(t, lang, refused, "settings.error")
    );
  }

  // The dialog closes on success, so every outcome is reported as a toast.
  async function handleSave() {
    if (!canSave) return;
    setSaving(true);
    const excludes = excludesText
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line !== "");
    const maxFileSize = sizeLimitBytes(sizeLimit);
    // A node on an older version refuses a field it does not know, so a limit
    // left as it was, or none on a new set, stays out of the request.
    const size = maxFileSize !== (initial?.maxFileSize ?? 0) ? { maxFileSize } : {};
    try {
      // A node's sets take the node's placement, so no repository is made
      // first and the create starts inside the node's scope.
      const res = await inNode(node?.id ?? null, () =>
        initial
          ? patchFileSet(initial.id, { name: name.trim(), path: path.trim(), excludes, ...size, enabled })
          : createSet(excludes, size)
      );
      if (res.ok) {
        push(t("settings.saved"), "success");
        onSaved();
      } else {
        push(folderSetError(t, res, desktopApp, name.trim()), "fail");
        setShake((n) => n + 1);
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("settings.error"), "fail");
      setShake((n) => n + 1);
    } finally {
      setSaving(false);
    }
  }

  const title = node
    ? t(initial ? "nodes.editSet" : "nodes.addSet").replace("{name}", () => node.name)
    : t(initial ? "files.editSet" : "files.addSet");

  return (
    <InstanceWindow
      closeOnBackdrop={false}
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button
            label={t("files.cancel")}
            labelKey="files.cancel"
            tone="neutral"
            onClick={onClose}
            disabled={saving}
          />
          <Button
            key={shake}
            label={t("settings.save")}
            labelKey="settings.save"
            tone="accent"
            onClick={() => void handleSave()}
            disabled={!canSave}
            busy={saving}
            title={saving ? t("common.saving") : undefined}
            className={shake ? "glim-shake" : ""}
          />
        </>
      }
    >
      {/* The name becomes a restic tag, so the server validates it strictly. */}
      <SettingRow label={t("files.name")} hint={hasBackups ? t("files.nameLocked") : undefined} htmlFor={nameId}>
        <input
          id={nameId}
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          disabled={hasBackups}
          spellCheck={false}
          autoComplete="off"
          placeholder="documents"
          className="w-72 max-w-full rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus disabled:bg-off disabled:text-off"
        />
      </SettingRow>

      {/* Source folder (relative subpath under the host mount root) */}
      <div className="flex flex-col gap-1.5">
        <FolderBrowser
          inDialog
          label={t("files.path")}
          value={path}
          hostMountRoot={hostMountRoot}
          node={node?.id}
          onChange={setPath}
          placeholder={desktopApp ? folderExample(hostOs) : undefined}
          hint={`${t(desktopApp ? "files.pathHintDesktop" : phone ? "files.pathHintPhone" : "files.pathHint")} ${t("files.pathChangeHint")}`}
        />
      </div>

      {/* Exclude patterns, one per line */}
      <div className="flex flex-col gap-1.5">
        <label className="flex items-center gap-1.5 text-xs text-stone-textSub">
          {t("files.excludes")}
          <InfoBubble tip={t("files.excludesHint")} />
        </label>
        <textarea
          value={excludesText}
          onChange={(e) => setExcludesText(e.target.value)}
          spellCheck={false}
          rows={4}
          placeholder={"*.tmp\ncache/"}
          dir="ltr"
          className="rounded-control bg-stone-surface2 text-stone-text text-sm font-mono px-3 py-1.5 glim-field-focus text-start"
        />
        <ExcludesEverythingNote text={excludesText} />
        {junk && (
          <ExcludePresetPanel
            preset={junk}
            loadKey="excludes.junk.load"
            currentLines={excludeLines}
            saving={saving}
            onApply={(lines) => setExcludesText([...excludeLines.filter((line) => line !== ""), ...lines].join("\n"))}
            t={t}
          />
        )}
      </div>

      <SizeLimitRow value={sizeLimit} onChange={setSizeLimit} />

      {/* A new set has no card yet, so its placement is chosen here; an
          existing set changes it on its card. A node's sets go where the
          node's placement sends them. */}
      {!initial && !node && <PlacementDraft value={placement} onChange={setPlacement} />}

      {/* ToggleRow, not a bare Toggle: every setting row in this app puts
          the words at the start and the switch at the end. */}
      <ToggleRow checked={enabled} onChange={setEnabled} label={t("files.enabled")} />
    </InstanceWindow>
  );
}
