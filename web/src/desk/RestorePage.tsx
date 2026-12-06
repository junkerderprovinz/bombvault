import { useEffect, useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import { Button } from "../components/Button";
import { IconArchive } from "../components/glyphs";
import { IconRestore } from "../components/navGlyphs";
import { WhereChoices, whereOptions, type FilesWhere } from "../components/restore/WhereChoices";
import { SelectField } from "../components/SelectField";
import { SnapshotFileTree } from "../components/SnapshotFileTree";
import { Rows, SettingRow } from "../components/storage/rows";
import { browse, fileSetSnapshots, listSnapshotFilesFileSet, restoreFileSet, restoreFileSetFiles, type FileEntry, type Snapshot } from "../lib/api";
import { dateLocale } from "../lib/dateLocale";
import { useT } from "../lib/i18n";
import { useConfirm } from "../lib/useConfirm";
import type { DeskFolder } from "./api";

const FIELD = "w-full rounded-control bg-stone-surface2 text-stone-text text-sm px-3 py-1.5 glim-field-focus";

function when(snapshot: Snapshot): string {
  return new Date(snapshot.time).toLocaleString(dateLocale(), { dateStyle: "medium", timeStyle: "short" });
}

/** RestorePage brings files of this computer back from one of its backups:
 *  a folder, a backup of it, the files or the whole folder, and where they go.
 *  Next to the original is the default, so nothing someone works on now is
 *  touched unless they ask for it. */
export function RestorePage({ folders }: { folders: DeskFolder[] }) {
  const { t } = useT();
  const { confirm, confirmDialog } = useConfirm();
  const [folderId, setFolderId] = useState(folders[0]?.id ?? "");
  const [snapshots, setSnapshots] = useState<Snapshot[] | null>(null);
  const [snapshotId, setSnapshotId] = useState("");
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [root, setRoot] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [where, setWhere] = useState<FilesWhere>("beside");
  const [folder, setFolder] = useState("");
  const [mountRoot, setMountRoot] = useState("");
  const [backupFirst, setBackupFirst] = useState(true);
  const [busy, setBusy] = useState(false);
  const [started, setStarted] = useState(false);
  const [refused, setRefused] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    browse("")
      .then((res) => alive && setMountRoot(res.root ?? ""))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    if (!folderId) return;
    let alive = true;
    setSnapshots(null);
    fileSetSnapshots(folderId)
      .then((res) => {
        if (!alive) return;
        const sorted = [...(res.snapshots ?? [])].sort((a, b) => b.time.localeCompare(a.time));
        setSnapshots(sorted);
        setSnapshotId(sorted[0]?.id ?? "");
      })
      .catch((err: unknown) => alive && setError(err instanceof Error ? err.message : t("backups.loadFailed")));
    return () => {
      alive = false;
    };
  }, [folderId, t]);

  useEffect(() => {
    if (!folderId || !snapshotId) return;
    let alive = true;
    setLoading(true);
    setPicked(new Set());
    setStarted(false);
    listSnapshotFilesFileSet(folderId, snapshotId)
      .then((res) => {
        if (!alive) return;
        setFiles(res.files ?? []);
        setRoot(res.root ?? "");
        setError(res.ok ? null : (res.error ?? t("backups.loadFailed")));
      })
      .catch((err: unknown) => alive && setError(err instanceof Error ? err.message : t("backups.loadFailed")))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [folderId, snapshotId, t]);

  function toggle(path: string) {
    const next = new Set(picked);
    if (next.has(path)) next.delete(path);
    else next.add(path);
    setPicked(next);
  }

  async function start() {
    if (where === "replace" && !(await confirm(t("desk.inPlaceAsk"), { confirmKey: "snapshots.restore" }))) return;
    const { targetPath, confirm: replaces, opts } = whereOptions(where, folder, backupFirst);
    setBusy(true);
    setRefused(null);
    try {
      const res =
        picked.size === 0
          ? await restoreFileSet(folderId, snapshotId, replaces, targetPath, undefined, opts)
          : await restoreFileSetFiles(folderId, snapshotId, [...picked], targetPath, replaces, undefined, opts);
      if (res.ok) setStarted(true);
      else setRefused(res.error ?? t("settings.error"));
    } catch (err) {
      setRefused(err instanceof Error ? err.message : t("settings.error"));
    } finally {
      setBusy(false);
    }
  }

  const noBackups = snapshots !== null && snapshots.length === 0;

  return (
    <div className="flex flex-col gap-4">
      <p className="px-1 text-sm text-stone-textSub">{t("desk.restoreIntro")}</p>
      <Rows>
        <SettingRow label={t("desk.folder")} htmlFor="desk-folder">
          <SelectField
            id="desk-folder"
            value={folderId}
            onChange={setFolderId}
            label={t("desk.folder")}
            options={folders.map((f) => ({ value: f.id, label: f.name }))}
            className={FIELD}
          />
        </SettingRow>
        {snapshots && snapshots.length > 0 && (
          <SettingRow label={t("desk.snapshot")} htmlFor="desk-snapshot">
            <SelectField
              id="desk-snapshot"
              value={snapshotId}
              onChange={setSnapshotId}
              label={t("desk.snapshot")}
              options={snapshots.map((s) => ({ value: s.id, label: when(s) }))}
              className={FIELD}
            />
          </SettingRow>
        )}
      </Rows>

      {noBackups && <EmptyState nested glyph={<IconArchive />} title={t("desk.noBackups")} />}

      {snapshotId && !noBackups && (
        <>
          <section aria-labelledby="desk-files" className="flex flex-col gap-2">
            <h3 id="desk-files" className="px-1 text-sm font-semibold text-stone-textSub">
              {t("desk.files")}
            </h3>
            <div className="flex max-h-72 flex-col gap-2 overflow-y-auto glim-card p-3">
              <SnapshotFileTree
                files={files}
                loading={loading}
                error={error}
                filter={filter}
                onFilterChange={setFilter}
                selected={picked}
                onToggle={toggle}
                root={root}
                t={t}
              />
            </div>
            {picked.size === 0 && <p className="px-1 text-xs text-stone-textMuted">{t("desk.wholeFolder")}</p>}
          </section>

          <WhereChoices
            where={where}
            onPick={setWhere}
            folder={folder}
            onFolder={setFolder}
            hostMountRoot={mountRoot}
            backupFirst={backupFirst}
            onBackupFirst={setBackupFirst}
          />

          {refused && (
            <p role="alert" className="text-sm text-statusFail wrap-break-word">
              {refused}
            </p>
          )}
          {started && (
            <p role="status" className="text-sm text-statusOk">
              {t("desk.restoreStarted")}
            </p>
          )}
          <div className="flex justify-end">
            <Button
              label={t(picked.size === 0 ? "desk.restoreAll" : "desk.restorePicked")}
              labelKey={picked.size === 0 ? "desk.restoreAll" : "desk.restorePicked"}
              glyph={<IconRestore />}
              tone="accent"
              busy={busy}
              disabled={busy || loading || (where === "folder" && folder.trim() === "")}
              onClick={() => void start()}
            />
          </div>
        </>
      )}
      {confirmDialog}
    </div>
  );
}
