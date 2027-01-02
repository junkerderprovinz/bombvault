// The database dumps of one container, under its snapshot list. A dump is a
// full export taken from the running server, so it is the copy to reach for
// when the container's files cannot be used; the row says which server and
// which version it came from, and offers the four things that can be done with
// it.

import { useEffect, useRef, useState } from "react";
import { watchButtonRowFit } from "@glimstone/core";
import { EmptyState } from "@glimstone/react/EmptyState";
import {
  checkDbDumpDownload,
  dbDumpDownloadURL,
  deleteSnapshot,
  importDbDump,
  listDbDumps,
  openedAsPairedPhone,
  openedThroughRelay,
  removeKeptDataDir,
  saveDbDumpTo,
  type DBDumpView,
} from "../../lib/api";
import { useBackupWatch } from "../../lib/backupWatch";
import { dumpExt, ENGINE_NAMES, importRefusedKey, keptStampOf } from "../../lib/dbdump";
import { humanBytes } from "../../lib/forecast";
import { useT } from "../../lib/i18n";
import { useProgress } from "../../lib/progress";
import { phoneRestoreFolder } from "../../lib/restorePlan";
import { isWarningNote, RunReasonText } from "../../lib/runReason";
import { splitLead } from "../../lib/splitLead";
import { useConfirm } from "../../lib/useConfirm";
import { checkRestoreOnce, restoreBlockReason } from "../../lib/useRestoreCheck";
import { useToast } from "../../lib/toast";
import { useOpenAnomalies } from "../../lib/useAnomalies";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { AskArt } from "../askArt";
import { Badge } from "../Badge";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { FolderBrowser } from "../FolderBrowser";
import { InfoBubble } from "../InfoBubble";
import { SelectField } from "../SelectField";
import { IconDatabase, IconDownload, IconRestore, IconTrash } from "../navGlyphs";
import { MissingRestorePoint, restorePointOf } from "./MissingRestorePoint";
import { RestoreCheckPanel } from "./RestoreCheckPanel";
import { RestoreProgress } from "./RestoreProgress";
import { dateLocale } from "../../lib/dateLocale";
import { EmptyArt } from "../emptyArt";

type T = ReturnType<typeof useT>["t"];

/** Plain or gzipped, kept per viewer so the choice survives the panel. */
type DumpFormat = "plain" | "gz";
const FORMAT_STORAGE_KEY = "bombvault.dbdump.format";

// The browser owns the download once the anchor is clicked, so the button only
// shows that something started. Long enough for a large dump to begin streaming.
const DOWNLOAD_PREPARING_MS = 20_000;

function storedFormat(): DumpFormat {
  try {
    return localStorage.getItem(FORMAT_STORAGE_KEY) === "gz" ? "gz" : "plain";
  } catch {
    return "plain";
  }
}

/** The database names as this language joins a list, each one isolated so a
 *  right-to-left sentence does not reorder it. */
function DatabaseNames({ names, lang }: { names: string[]; lang: string }) {
  const parts = new Intl.ListFormat(lang, { style: "long", type: "conjunction" }).formatToParts(names);
  return (
    <>
      {parts.map((part, i) =>
        part.type === "element" ? <bdi key={i}>{part.value}</bdi> : <span key={i}>{part.value}</span>
      )}
    </>
  );
}

function FormatPicker({
  ext,
  format,
  onChange,
  t,
}: {
  ext: string;
  format: DumpFormat;
  onChange: (next: DumpFormat) => void;
  t: T;
}) {
  return (
    <SelectField
      value={format}
      onChange={onChange}
      label={t("dbdump.format")}
      options={[
        { value: "plain", label: ext },
        { value: "gz", label: t("dbdump.formatGz").replace("{ext}", ext) },
      ]}
      className="rounded-control bg-stone-surface3 text-stone-text text-xs px-2 py-1 glim-field-focus-well"
    />
  );
}

function DumpRow({
  dump,
  containerName,
  source,
  canImport,
  importStops,
  hostMountRoot,
  defaultFolder,
  format,
  onFormat,
  onChanged,
  flagged,
  preselected,
  t,
}: {
  dump: DBDumpView;
  containerName: string;
  source: string;
  canImport: boolean;
  importStops: string[];
  hostMountRoot: string;
  defaultFolder: string;
  format: DumpFormat;
  onFormat: (next: DumpFormat) => void;
  onChanged: () => void;
  /** An open finding says this dump lost most of the database. */
  flagged: boolean;
  /** A finding's restore link asked for this dump, so the row stands out from
   *  its neighbours. */
  preselected: boolean;
  t: T;
}) {
  const { lang } = useT();
  const { push } = useToast();
  const { confirm, confirmDialog } = useConfirm();
  const ownLogin = useOwnLogin();
  const [preparing, setPreparing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [shake, setShake] = useState(0);
  const [saveOpen, setSaveOpen] = useState(false);
  const [checking, setChecking] = useState(false);
  const [folderPick, setFolder] = useState(defaultFolder);
  const [savedPath, setSavedPath] = useState("");
  // A paired phone saves only into a new folder inside the restore folder and
  // downloads nothing over the relay, which carries no files.
  const onPhone = openedAsPairedPhone();
  const [openedAt] = useState(() => new Date());
  const folder = onPhone ? phoneRestoreFolder(defaultFolder, containerName, openedAt) : folderPick;
  const downloadable = !onPhone || !openedThroughRelay();

  const progressMap = useProgress();
  const prog = progressMap[`container:${containerName}`];

  const saveCancelled = useRef(false);
  const { state: saveState, fire: fireSave, isPending: saving } = useBackupWatch({
    progressKey: `container:${containerName}`,
    kind: "dbdumpsave",
    start: async () => {
      const path = folder.trim();
      const res = await saveDbDumpTo(containerName, dump.id, path, format === "gz", source);
      if (res.ok) setSavedPath(res.target ?? path);
      return res;
    },
    matchRun: (r) => r.domain === "container" && r.target === containerName,
    cancelledRef: saveCancelled,
  });

  const importCancelled = useRef(false);
  const { state: importState, fire: fireImport, isPending: importing } = useBackupWatch({
    progressKey: `container:${containerName}`,
    kind: "dbimport",
    start: async () => {
      const res = await importDbDump(containerName, dump.id, source);
      if (res.ok) return res;
      const key = importRefusedKey(res.code, dump.engine);
      if (!key) return res;
      setShake((n) => n + 1);
      return {
        ...res,
        error: t(key).replace("{server}", res.server ?? "").replace("{dump}", res.dump ?? ""),
      };
    },
    matchRun: (r) => r.domain === "container" && r.target === containerName,
    cancelledRef: importCancelled,
  });

  const importNote = importState.phase === "success" ? importState.note : undefined;
  const keptStamp = keptStampOf(importNote);
  const engineName = dump.engine ? ENGINE_NAMES[dump.engine] : "";
  // Without the engine the import has no tool to pick and the server refuses
  // it, so the row offers everything else and says only that this is a database.
  const importable = canImport && dump.engine !== "" && !dump.damaged;

  async function handleDownload() {
    try {
      const res = await checkDbDumpDownload(containerName, dump.id, source);
      if (!res.ok) {
        push(
          res.code === "phone-plain-dump"
            ? t("dbdump.downloadPlainOnPhone").replace("{where}", `${t("nav.settings")} › ${t("settings.tab.security")}`)
            : `${t("dbdump.downloadRefused")}: ${res.error ?? ""}`.trim(),
          "fail",
        );
        setShake((n) => n + 1);
        return;
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("dbdump.downloadRefused"), "fail");
      setShake((n) => n + 1);
      return;
    }
    setPreparing(true);
    setTimeout(() => setPreparing(false), DOWNLOAD_PREPARING_MS);
    const a = document.createElement("a");
    a.href = dbDumpDownloadURL(containerName, dump.id, source, format === "gz");
    a.download = `${containerName}-${dump.id.slice(0, 8)}${dumpExt(dump.engine)}`;
    document.body.appendChild(a);
    a.click();
    a.remove();
  }

  async function handleImport() {
    const asked = splitLead(
      (dump.version ? t("dbdump.importConfirm").replace("{version}", dump.version) : t("dbdump.importConfirmNoVersion"))
        .replace("{engine}", engineName)
        .replace("{container}", containerName),
    );
    const steps = splitLead(asked.detail);
    const lines: string[] = [];
    if (!dump.version) lines.push(t("dbdump.importNoVersion"));
    if (importStops.length > 0) {
      lines.push(t("dbdump.importStops", importStops.length).replace("{apps}", importStops.join(", ")));
    }
    if (onPhone) lines.push(t("dbdump.importBackupFirst"));
    setChecking(true);
    const check = await checkRestoreOnce({ kind: "dbImport", name: containerName, snapshotId: dump.id, source });
    setChecking(false);
    const extra = (
      <div className="flex flex-col gap-2 text-sm text-stone-textSub">
        {lines.map((line) => (
          <p key={line}>{line}</p>
        ))}
        <RestoreCheckPanel check={check} t={t} />
      </div>
    );
    const yes = await confirm(asked.question, {
      picture: <AskArt name="restore" />,
      sub: steps.question,
      hint: steps.detail,
      confirmKey: "dbdump.import",
      extra,
      confirmBlocked: restoreBlockReason(check, t),
    });
    if (!yes) return;
    void fireImport();
  }

  async function handleDelete() {
    setDeleting(true);
    try {
      const res = await deleteSnapshot("containers", dump.id, source);
      if (res.ok) onChanged();
      else {
        if (!ownLogin.handled(res)) push(res.error ?? t("common.deleteFailed"), "fail");
        setShake((n) => n + 1);
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("common.deleteFailed"), "fail");
      setShake((n) => n + 1);
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div
      className={`flex flex-col gap-1 py-1.5 border-b border-stone-border last:border-0 ${
        preselected ? "bg-stone-surface2 px-2 rounded-control" : ""
      }`}
    >
      <div className="flex items-center gap-3 text-sm flex-wrap">
        <span dir="ltr" className="font-mono text-start text-stone-text text-xs w-20 shrink-0">
          {dump.id.slice(0, 8)}
        </span>
        <span className="text-stone-textMuted text-xs">{new Date(dump.time).toLocaleString(dateLocale())}</span>
        <Badge tone={dump.engine ? "neutral" : "muted"} size="small">
          {engineName || t("dbdump.engineUnknown")}
        </Badge>
        {engineName && dump.version && (
          <span className="text-xs text-stone-textSub">
            {t("dbdump.versionLabel").replace("{engine}", engineName).replace("{version}", dump.version)}
          </span>
        )}
        {flagged && (
          <Badge tone="fail" size="small">
            {t("anomaly.snapshotFlagged")}
          </Badge>
        )}
        <span className="text-xs text-stone-textMuted flex-1">{humanBytes(dump.bytes)}</span>

        {dump.damaged && (
          <span className="flex items-center gap-1.5">
            <Badge tone="warn" size="small">
              {t("dbdump.damagedBadge")}
            </Badge>
            <InfoBubble tip={t("dbdump.damagedHint")} />
          </span>
        )}
        <span ref={watchButtonRowFit} className="glim-button-row ms-auto min-w-0 gap-2">
          {!dump.damaged && (
            <>
              <FormatPicker ext={dumpExt(dump.engine)} format={format} onChange={onFormat} t={t} />
              {downloadable && (
                <Button
                  label={t("dbdump.download")}
                  labelKey="dbdump.download"
                  glyph={<IconDownload />}
                  tone="accent"
                  onClick={() => void handleDownload()}
                  disabled={preparing}
                  busy={preparing}
                  className="shrink-0 glim-btn-wrap"
                />
              )}
              <Button
                label={t("dbdump.saveToFolder")}
                labelKey="dbdump.saveToFolder"
                glyph={<IconRestore />}
                tone="accent"
                onClick={() => setSaveOpen((p) => !p)}
                disabled={saving}
                busy={saving}
                title={saving ? t("dbdump.busySaving") : undefined}
                className="shrink-0 glim-btn-wrap"
              />
              {importable && (
                <Button
                  key={shake}
                  label={t("dbdump.import")}
                  labelKey="dbdump.import"
                  glyph={<IconDatabase />}
                  tone="accent"
                  onClick={() => void handleImport()}
                  disabled={importing || checking}
                  busy={importing || checking}
                  title={importing ? t("dbdump.busyImporting") : undefined}
                  className={`shrink-0 glim-btn-wrap${shake ? " glim-shake" : ""}`}
                />
              )}
            </>
          )}

          <ConfirmButton
            label={t("snapshots.delete")}
            labelKey="snapshots.delete"
            glyph={<IconTrash />}
            warning={t("dbdump.deleteWarn")}
            onConfirm={() => void handleDelete()}
            disabled={deleting}
            className="shrink-0 glim-btn-wrap"
          />
        </span>
      </div>

      {dump.databases.length > 0 && (
        <p className="text-caption text-stone-textMuted">
          {t("dbdump.databasesLine").split("{names}")[0]}
          <DatabaseNames names={dump.databases} lang={lang} />
          {t("dbdump.databasesLine").split("{names}")[1]}
        </p>
      )}
      {dump.image && (
        <p dir="ltr" className="hidden sm:block text-caption text-stone-textMuted text-start font-mono">
          {dump.image}
        </p>
      )}

      {saveOpen && !dump.damaged && (
        <div className="mt-1 rounded-card bg-stone-ground p-2 flex flex-col gap-1.5">
          <FormatPicker ext={dumpExt(dump.engine)} format={format} onChange={onFormat} t={t} />
          {onPhone ? (
            <p className="text-xs text-stone-textSub wrap-anywhere">
              {t("restore.phoneNewFolder").split("{path}")[0]}
              <bdi dir="ltr" className="font-mono">
                {folder}
              </bdi>
              {t("restore.phoneNewFolder").split("{path}")[1]}
            </p>
          ) : (
            <FolderBrowser
              label={t("restore.targetPath")}
              value={folder}
              hostMountRoot={hostMountRoot}
              onChange={setFolder}
            />
          )}
          <div className="glim-empty-foot">
            <Button
              label={t("common.confirm")}
              labelKey="common.confirm"
              tone="accent"
              onClick={() => void fireSave()}
              disabled={!folder.trim() || saving}
              busy={saving}
              title={saving ? t("dbdump.busySaving") : undefined}
              hint={t("dbdump.saveHint")}
            />
          </div>
          <RestoreProgress
            state={saveState}
            isPending={saving}
            prog={prog}
            cancelKey={`container:${containerName}`}
            inPlace={false}
            name={containerName}
            cancelledRef={saveCancelled}
            cancelConfirm={t("dbdump.saveCancelHint")}
            successMessage={t("dbdump.savedTo").replace("{path}", savedPath)}
            showStartedHint={false}
            t={t}
          />
        </div>
      )}

      {(importing || importState.phase !== "idle") && (
        <RestoreProgress
          state={importState}
          isPending={importing}
          prog={prog}
          cancelKey={`container:${containerName}`}
          inPlace
          name={containerName}
          cancelledRef={importCancelled}
          cancellable={false}
          successMessage={importNote ? <RunReasonText reason={importNote} t={t} /> : t("dbdump.importDone")}
          successWarn={isWarningNote(importNote)}
          showStartedHint={false}
          t={t}
        />
      )}
      {keptStamp && <KeptCopy key={keptStamp} containerName={containerName} stamp={keptStamp} t={t} />}
      {confirmDialog}
      {ownLogin.dialog}
    </div>
  );
}

/** KeptCopy says that the data folder an import kept is taken along by
 *  whatever backs up the folder above it, and removes it on request. */
function KeptCopy({ containerName, stamp, t }: { containerName: string; stamp: string; t: T }) {
  const { push } = useToast();
  const [state, setState] = useState<"kept" | "removing" | "removed">("kept");

  async function remove() {
    setState("removing");
    try {
      const res = await removeKeptDataDir(containerName, stamp);
      if (res.ok) {
        setState("removed");
        return;
      }
      push(res.error ?? t("common.deleteFailed"), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("common.deleteFailed"), "fail");
    }
    setState("kept");
  }

  if (state === "removed") return <p className="text-xs text-stone-textMuted">{t("dbdump.keptRemoved")}</p>;
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs text-stone-textSub">
      <span className="min-w-0 flex-1">{t("dbdump.keptIncluded")}</span>
      <ConfirmButton
        label={t("dbdump.removeKept")}
        labelKey="dbdump.removeKept"
        verb="remove"
        glyph={<IconTrash />}
        tone="subtle"
        onConfirm={() => void remove()}
        busy={state === "removing"}
        disabled={state === "removing"}
      />
    </div>
  );
}

export function DatabaseDumpList({
  containerName,
  source,
  recognised,
  canImport,
  importStops = [],
  hostMountRoot,
  defaultFolder,
  reloadTick,
  onDumps,
  preselect = "",
  preselectAt = 0,
  t,
}: {
  containerName: string;
  source: string;
  /** The container is a database BombVault dumps, so an empty list is news. */
  recognised: boolean;
  /** Installed and running: the import needs the server it writes into. */
  canImport: boolean;
  /** The running apps the import stops while it runs, from the container's
   *  stop list. */
  importStops?: string[];
  hostMountRoot: string;
  defaultFolder: string;
  /** Bumped by the panel around it when something changed the repository. */
  reloadTick: number;
  /** Hands the loaded dumps to the panel, whose snapshot rows mark the one
   *  taken in the same backup. */
  onDumps?: (dumps: DBDumpView[]) => void;
  /** The dump a finding's restore link asked for. */
  preselect?: string;
  /** When that dump was taken, in Unix seconds. */
  preselectAt?: number;
  t: T;
}) {
  const [dumps, setDumps] = useState<DBDumpView[]>([]);
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState(false);
  const [ownTick, setOwnTick] = useState(0);
  const [format, setFormat] = useState<DumpFormat>(storedFormat);
  const { flagged } = useOpenAnomalies();
  const onDumpsRef = useRef(onDumps);
  onDumpsRef.current = onDumps;

  useEffect(() => {
    let current = true;
    const fail = () => {
      if (!current) return;
      setDumps([]);
      onDumpsRef.current?.([]);
      setFailed(true);
    };
    setLoading(true);
    setFailed(false);
    listDbDumps(containerName, source)
      .then((res) => {
        if (!current) return;
        if (res.ok) {
          setDumps(res.dumps ?? []);
          onDumpsRef.current?.(res.dumps ?? []);
        } else fail();
      })
      .catch(fail)
      .finally(() => {
        if (current) setLoading(false);
      });
    return () => {
      current = false;
    };
  }, [containerName, source, reloadTick, ownTick]);

  function pickFormat(next: DumpFormat) {
    setFormat(next);
    try {
      localStorage.setItem(FORMAT_STORAGE_KEY, next);
    } catch {
      // Without storage the choice lasts as long as the panel is open.
    }
  }

  // A container nobody dumps says nothing about dumps, even while the list is
  // still loading.
  if (!recognised && dumps.length === 0) return null;
  if (loading) return null;

  return (
    <div className="py-2 border-t border-stone-border">
      <div className="flex items-center gap-1.5 pb-1">
        <span className="text-xs font-medium text-stone-textSub">{t("dbdump.listTitle")}</span>
        <InfoBubble tip={t("dbdump.listHint")} />
      </div>
      {failed && <p className="text-xs text-statusFail">{t("dbdump.loadFailed")}</p>}
      {!failed && (
        <MissingRestorePoint
          requested={preselect}
          requestedAt={preselectAt}
          points={dumps.map(restorePointOf)}
          t={t}
        />
      )}
      {!failed && dumps.length === 0 && (
        <EmptyState nested glyph={<EmptyArt name="dumps" />} title={t("dbdump.none")} />
      )}
      {dumps.map((dump) => (
        <DumpRow
          key={dump.id}
          dump={dump}
          containerName={containerName}
          source={source}
          canImport={canImport}
          importStops={importStops}
          hostMountRoot={hostMountRoot}
          defaultFolder={defaultFolder}
          format={format}
          onFormat={pickFormat}
          onChanged={() => setOwnTick((n) => n + 1)}
          flagged={flagged.has(dump.id)}
          preselected={dump.id === preselect}
          t={t}
        />
      ))}
    </div>
  );
}
