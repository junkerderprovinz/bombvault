
import { Button } from "../../components/Button";
import { CheckDraw } from "../../components/CheckDraw";
import { PasswordField } from "@glimstone/react/PasswordField";
import { BackupExportImport } from "../../components/glim-local/BackupExportImport";
import { IconImport } from "../../components/glyphs";
import {
  excludeFromTarget,
  exportSettings,
  getBackupPassword,
  importSettingsPreview,
  putBackupPassword,
  type ImportSettingsResponse,
  type ImportSettingsSummary,
  type NewTargetExclusion,
} from "../../lib/api";
import { type TranslationKey, useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { Rows, SettingRow } from "../../components/storage/rows";
import { Card, SubCard } from "./shared";
import { NewTargetPreviewLines } from "../../components/placement/NewTargetQuestion";
import { domainLabel, formatList } from "../../lib/placement";
import { importProblemText } from "../../lib/importProblems";
import { settingsLocked } from "../../lib/settingsBackup";
import { placementErrorText } from "../../lib/placementCodes";
import { placementChanged } from "../../lib/placementEvents";
import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";

const IMPORT_GROUP_KEYS: Record<string, TranslationKey> = {
  domains: "settings.domains",
  schedules: "settingsIO.group.schedules",
  everything: "settingsIO.group.everything",
  retention: "settingsIO.group.retention",
  offsite: "settingsIO.group.offsite",
  drills: "settingsIO.group.drills",
  digest: "settingsIO.group.digest",
  monitoring: "settingsIO.group.monitoring",
  language: "settingsIO.group.language",
  exportEncryption: "settingsIO.group.exportEncryption",
  anomalies: "settingsIO.group.anomalies",
  streaming: "settingsIO.group.streaming",
  idle: "settingsIO.group.idle",
  homeAssistant: "ha.title",
  network: "mdns.title",
};

const VALUE = "text-end text-sm text-stone-text wrap-break-word";
const VALUE_MONO = `${VALUE} font-mono`;
export function SettingsPortabilityCard({
  t,
  hueIndex,
  applyImport,
  simple = false,
}: {
  t: ReturnType<typeof useT>["t"];
  hueIndex?: number;
  // Supplied by SettingsPage rather than called from here: an apply replaces
  // the whole configuration, so the page that holds the save baseline has to be
  // the one that performs it and adopts the result. See applyImportedSettings.
  applyImport: (fileText: string, password: string) => Promise<ImportSettingsResponse>;
  /** Applies a picked file after one confirmation, without the summary of what it holds. */
  simple?: boolean;
}) {
  const { push } = useToast();
  const [exporting, setExporting] = useState(false);
  // With a password the file carries the credentials, locked with it.
  const [exportPassword, setExportPassword] = useState("");
  const [exportConfirmed, setExportConfirmed] = useState(false);
  // The server keeps a password of its own that seals an export when none is typed.
  const [locked, setLocked] = useState(false);
  const [keeping, setKeeping] = useState(false);
  const [importPassword, setImportPassword] = useState("");
  // The text of a picked file that is locked and waits for its password.
  const [lockedText, setLockedText] = useState<string | null>(null);
  // GlimStone standing rule (jdp, live review, emphatic — "Wenn etwas
  // fehlschlägt soll der Toggle/Button kurz zittern. Systemweit!!"): a failed
  // action shows its message via a TOAST, never as permanent page text, and
  // the button that triggered it replays `.glim-shake` once — the exact same
  // migration IntegrityCard/DashboardWidgetCard already
  // made elsewhere in this file (their own comments: "the persistent ✗
  // {error} banner... is now a toast"). Replaces the old permanent
  // exportError/importError paragraphs below each button. Export/Choose-
  // file/Import each get their own shake key so a failure in one never
  // shakes an unrelated button (same per-key nonce shape as IntegrityCard's
  // own `shake` state — see its `bumpShake` doc comment).
  const [shake, setShake] = useState<Record<string, number>>({});
  function bumpShake(key: string) {
    setShake((sh) => ({ ...sh, [key]: (sh[key] ?? 0) + 1 }));
  }

  // Import is a two-step flow: pick a file → preview summary + confirm → apply.
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [importBusy, setImportBusy] = useState<"idle" | "reading" | "applying">("idle");
  const [importDone, setImportDone] = useState(false);
  // The parsed preview and the raw file text held for the confirmed apply.
  const [preview, setPreview] = useState<ImportSettingsSummary | null>(null);
  const [pendingText, setPendingText] = useState<string | null>(null);
  const { lang } = useT();
  const [exclusions, setExclusions] = useState<Record<string, NewTargetExclusion>>({});

  function resetImport() {
    setPreview(null);
    setPendingText(null);
    setLockedText(null);
    setImportPassword("");
    setImportDone(false);
    setExclusions({});
    if (fileInputRef.current) fileInputRef.current.value = "";
  }

  useEffect(() => {
    let alive = true;
    getBackupPassword()
      .then((res) => {
        if (alive && res.ok) setLocked(!!res.locked);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);

  async function keepPassword(password: string) {
    setKeeping(true);
    try {
      const res = await putBackupPassword(password);
      if (res.ok) {
        setLocked(!!res.locked);
        setExportPassword("");
      } else {
        push(res.error ?? t("settings.error"), "fail");
      }
    } catch (err) {
      push(err instanceof Error ? err.message : String(err), "fail");
    } finally {
      setKeeping(false);
    }
  }

  async function handleExport() {
    setExporting(true);
    // Backend-provided error text (if any) is shown verbatim BY DESIGN — the API
    // answers English and is not translated client-side.
    const err = await exportSettings(exportPassword);
    setExporting(false);
    if (err) {
      push(err, "fail");
      bumpShake("export");
    }
  }

  async function handleFilePicked(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    setImportDone(false);
    setPreview(null);
    setExclusions({});
    setLockedText(null);
    setImportBusy("reading");
    try {
      const text = await file.text();
      if (settingsLocked(text)) {
        setLockedText(text);
        return;
      }
      if (simple) setPendingText(text);
      else await previewText(text, "");
    } catch (err) {
      push(err instanceof Error ? err.message : String(err), "fail");
      bumpShake("chooseFile");
    } finally {
      setImportBusy("idle");
    }
  }

  async function handleUnlock() {
    if (!lockedText) return;
    setImportBusy("reading");
    try {
      if (simple) {
        setPendingText(lockedText);
        setLockedText(null);
      } else await previewText(lockedText, importPassword);
    } catch (err) {
      push(err instanceof Error ? err.message : String(err), "fail");
      bumpShake("chooseFile");
    } finally {
      setImportBusy("idle");
    }
  }

  async function previewText(text: string, password: string) {
    const res = await importSettingsPreview(text, password);
    if (res.ok && res.summary) {
      setPendingText(text);
      setPreview(res.summary);
      setLockedText(null);
    } else {
      push(importProblemText(t, lang, res) ?? placementErrorText(t, lang, res, "settingsIO.importFailed"), "fail");
      bumpShake("chooseFile");
    }
  }

  // The file's targets exist only once the import is applied, so what their
  // question left out is written afterwards, under the ids the import keeps.
  async function excludeChosen(applied: ImportSettingsSummary) {
    let wrote = applied.placementDefaults !== null || applied.copyRules !== null;
    for (const target of applied.newTargets) {
      const ex = exclusions[target.id];
      if (!ex || (ex.identities.length === 0 && !ex.default)) continue;
      const r = await excludeFromTarget({ domain: target.domain, targetId: target.id, ...ex });
      if (r.ok) wrote = true;
      else push(placementErrorText(t, lang, r, "settings.error"), "fail");
    }
    if (wrote) placementChanged();
  }

  async function handleConfirmImport() {
    if (!pendingText || (!preview && !simple)) return;
    const applied = preview;
    setImportBusy("applying");
    try {
      const res = await applyImport(pendingText, importPassword);
      if (res.ok) {
        setImportDone(true);
        setPreview(null);
        setPendingText(null);
        setImportPassword("");
        if (fileInputRef.current) fileInputRef.current.value = "";
        if (applied) await excludeChosen(applied);
      } else {
        push(importProblemText(t, lang, res) ?? placementErrorText(t, lang, res, "settingsIO.importFailed"), "fail");
        bumpShake("import");
        // Nothing was replaced, so a locked file gets another try at its password.
        if (simple && res.code === "import-password") {
          setLockedText(pendingText);
          setPendingText(null);
        }
      }
    } catch (err) {
      push(err instanceof Error ? err.message : String(err), "fail");
      bumpShake("import");
    } finally {
      setImportBusy("idle");
    }
  }

  const busy = importBusy !== "idle" || exporting;
  const exportBlocked = exportPassword !== "" && !exportConfirmed;

  return (
    <Card title={t("settingsIO.title")} hint={t("settingsIO.desc")} hueIndex={hueIndex}>
      <BackupExportImport
        text={{
          sealed: t("settingsTransfer.passwordSealed"),
          open: t("settingsTransfer.passwordOpen"),
          info: t("settingsIO.passwordHint"),
          password: t("settingsFile.password"),
          exporting: t("settingsIO.exporting"),
          reading: t("settingsIO.reading"),
          export: t("settingsIO.exportButton"),
          import: t("settingsIO.importButton"),
          exportKey: "settingsIO.exportButton",
          importKey: "settingsIO.importButton",
        }}
        password={exportPassword}
        onPassword={setExportPassword}
        onConfirmed={setExportConfirmed}
        onExport={() => void handleExport()}
        onImport={() => fileInputRef.current?.click()}
        exporting={exporting}
        importing={importBusy === "reading"}
        disabled={busy}
        exportBlocked={exportBlocked}
        exportShake={shake.export || 0}
        importShake={shake.chooseFile || 0}
        stored={{
          locked,
          busy: keeping,
          onKeep: (password) => void keepPassword(password),
          onRemove: () => void keepPassword(""),
          text: {
            title: t("settingsTransfer.storedTitle"),
            info: t("settingsTransfer.storedInfo"),
            keep: t("settingsTransfer.keep"),
            change: t("settingsTransfer.change"),
            save: t("settingsTransfer.save"),
            cancel: t("settingsIO.cancel"),
            remove: t("settingsTransfer.remove"),
          },
        }}
      >
        <input
          ref={fileInputRef}
          type="file"
          accept="application/json,.json"
          onChange={(e) => void handleFilePicked(e)}
          className="hidden"
        />

        {lockedText && (
          <div className="flex flex-col gap-3">
            <PasswordField
              aria-label={t("settingsFile.password")}
              value={importPassword}
              onChange={(e) => setImportPassword(e.currentTarget.value)}
              autoComplete="current-password"
            />
            <Button
              label={t("settingsFile.import")}
              labelKey="settingsFile.import"
              glyph={<IconImport />}
              onClick={() => void handleUnlock()}
              disabled={busy || importPassword === ""}
              className="glim-btn-wrap self-end"
            />
          </div>
        )}

        {(preview || (simple && pendingText)) && (
          <div className="flex flex-col gap-3">
            {preview && <ImportPreview preview={preview} exclusions={exclusions} setExclusions={setExclusions} />}
            <div className="rounded-card bg-statusWarnBg px-3 py-2.5 text-xs text-statusWarn leading-relaxed">
              {t("settingsIO.confirmWarning")}
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2">
              <Button
                label={t("settingsIO.cancel")}
                labelKey="settingsIO.cancel"
                onClick={resetImport}
                disabled={busy}
              />
              <Button
                key={shake.import || 0}
                label={t("settingsIO.confirmButton")}
                labelKey="settingsIO.confirmButton"
                tone="accent"
                onClick={() => void handleConfirmImport()}
                disabled={busy}
                busy={importBusy === "applying"}
                title={importBusy === "applying" ? t("settingsIO.importing") : undefined}
                className={shake.import ? "glim-shake" : ""}
              />
            </div>
          </div>
        )}

        {importDone && (
          <span className="inline-flex items-center gap-1 text-xs text-statusOk">
            <CheckDraw />
            {t("settingsIO.importSuccess")}
          </span>
        )}
      </BackupExportImport>
    </Card>
  );
}

function ImportPreview({
  preview,
  exclusions,
  setExclusions,
}: {
  preview: ImportSettingsSummary;
  exclusions: Record<string, NewTargetExclusion>;
  setExclusions: Dispatch<SetStateAction<Record<string, NewTargetExclusion>>>;
}) {
  const { t, lang } = useT();
  return (
    <>
        <SubCard title={t("settingsIO.previewTitle")}>
          <Rows>
            <SettingRow label={t("settingsIO.previewExportedAt")}>
              <span className={VALUE_MONO}>{preview.exportedAt || "-"}</span>
            </SettingRow>
            <SettingRow label={t("settingsIO.previewAppVersion")}>
              <span className={VALUE_MONO}>{preview.appVersion || "-"}</span>
            </SettingRow>
            <SettingRow label={t("settingsIO.previewOffsiteTargets")}>
              <span dir="ltr" className={VALUE_MONO}>{preview.offsiteTargets}</span>
            </SettingRow>
            <SettingRow label={t("settingsIO.previewNamedRepos")}>
              <span dir="ltr" className={VALUE_MONO}>{preview.namedRepos ?? 0}</span>
            </SettingRow>
            <SettingRow label={t("dest.title")}>
              <span className={VALUE}>{preview.destinations ?? t("settingsIO.previewNotInFile")}</span>
            </SettingRow>
            <SettingRow label={t("placementDefaults.title")}>
              <span className={VALUE}>{preview.placementDefaults ?? t("settingsIO.previewNotInFile")}</span>
            </SettingRow>
            <SettingRow label={t("settingsIO.previewCopyRules")}>
              <span className={VALUE}>{preview.copyRules ?? t("settingsIO.previewNotInFile")}</span>
            </SettingRow>
            <SettingRow label={t("settingsIO.previewCredentials")}>
              <span className={VALUE}>
                {preview.credentials.present
                  ? t("settingsIO.previewCredsIncluded")
                  : t("settingsIO.previewCredsNotIncluded")}
              </span>
            </SettingRow>
            <SettingRow label={t("settingsIO.previewSettingsAreas")}>
              <span className={VALUE}>
                {preview.settingsGroups.length > 0
                  ? preview.settingsGroups
                      .map((g) => (IMPORT_GROUP_KEYS[g] ? t(IMPORT_GROUP_KEYS[g]) : g))
                      .join(", ")
                  : t("settingsIO.previewNone")}
              </span>
            </SettingRow>
          </Rows>
        </SubCard>
        {preview.backupKey && (
          <p className="text-sm text-stone-textSub">
            {t(preview.backupKey === "replace" ? "settingsIO.previewKeyReplace" : "settingsIO.previewKeySame")}
          </p>
        )}
        {preview.leftOut && preview.leftOut.length > 0 && (
          <p className="text-sm text-stone-textMuted">
            {t("settingsIO.previewLeftOut").replace("{sections}", () =>
              formatList(lang, [...new Set(preview.leftOut!.map((l) => l.domain))].map((d) => domainLabel(t, d)))
            )}
          </p>
        )}
        {preview.newTargets.map((target) => (
          <div key={target.id} className="flex flex-col gap-1">
            <span className="text-xs font-semibold text-stone-textSub">
              {t("newTarget.importHeading")
                .replace("{target}", () => target.name)
                .replace("{domain}", () => domainLabel(t, target.domain))}
            </span>
            <NewTargetPreviewLines
              domain={target.domain}
              target={target.name}
              preview={target.preview}
              exclusion={exclusions[target.id]}
              onExclusion={(next) => setExclusions((prev) => ({ ...prev, [target.id]: next }))}
            />
          </div>
        ))}
    </>
  );
}
