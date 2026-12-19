import { backupPasswordRow, componentText } from "@glimstone/core";
import { FieldRow } from "@glimstone/react/FieldRow";
import { PasswordField } from "@glimstone/react/PasswordField";
import { Button } from "../../components/Button";
import { CheckDraw } from "../../components/CheckDraw";
import { ConfirmButton } from "../../components/ConfirmButton";
import { ConfirmPrompt } from "../../components/ConfirmPrompt";
import { IconExport, IconImport } from "../../components/glyphs";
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
import { Rows, SettingRow } from "../../components/storage/rows";
import { Card, SubCard } from "./shared";
import { NewTargetPreviewLines } from "../../components/placement/NewTargetQuestion";
import { domainLabel, formatList } from "../../lib/placement";
import { importProblemText } from "../../lib/importProblems";
import { settingsLocked } from "../../lib/settingsBackup";
import { placementErrorText } from "../../lib/placementCodes";
import { placementChanged } from "../../lib/placementEvents";
import { useEffect, useMemo, useRef, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { createPortal } from "react-dom";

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

/** A picked file that waits for its question, which asks for the password when the file has one. */
type Picked = { name: string; text: string; locked: boolean };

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
  const { lang } = useT();
  const words = useMemo(() => componentText(lang).passwordField, [lang]);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  // The password the server keeps, which seals an export without being asked for.
  const [locked, setLocked] = useState(false);
  const [typed, setTyped] = useState("");
  const [typedConfirmed, setTypedConfirmed] = useState(false);
  const [keeping, setKeeping] = useState(false);
  const [refusedKeep, setRefusedKeep] = useState<string | undefined>();

  // The export window asks for the password that brings the secrets along.
  const [exporting, setExporting] = useState(false);
  const [exportPassword, setExportPassword] = useState("");
  const [exportConfirmed, setExportConfirmed] = useState(false);
  const [working, setWorking] = useState(false);

  const [reading, setReading] = useState(false);
  const [picked, setPicked] = useState<Picked | null>(null);
  const [importPassword, setImportPassword] = useState("");
  const [wrongPassword, setWrongPassword] = useState<string | undefined>();
  // The parsed preview, held with the file for the confirmed apply.
  const [preview, setPreview] = useState<ImportSettingsSummary | null>(null);
  const [applying, setApplying] = useState(false);
  const [importDone, setImportDone] = useState(false);
  const [exclusions, setExclusions] = useState<Record<string, NewTargetExclusion>>({});

  const [error, setError] = useState<string | null>(null);
  // Keys the error, so each refusal remounts it and shakes again.
  const [refused, setRefused] = useState(0);

  function fail(message: string) {
    setError(message);
    setRefused((n) => n + 1);
  }

  function closeImport() {
    setPicked(null);
    setPreview(null);
    setImportPassword("");
    setWrongPassword(undefined);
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
    setRefusedKeep(undefined);
    try {
      const res = await putBackupPassword(password);
      if (res.ok) {
        setLocked(!!res.locked);
        setTyped("");
      } else {
        setRefusedKeep(res.error ?? t("settings.error"));
      }
    } catch (err) {
      setRefusedKeep(err instanceof Error ? err.message : String(err));
    } finally {
      setKeeping(false);
    }
  }

  async function save(password: string) {
    setWorking(true);
    setError(null);
    // Backend-provided error text, if any, is shown verbatim: the API
    // answers English and is not translated client-side.
    const err = await exportSettings(password);
    setWorking(false);
    if (err) fail(err);
  }

  function startExport() {
    setError(null);
    if (locked) {
      void save("");
      return;
    }
    setExportPassword("");
    setExportConfirmed(false);
    setExporting(true);
  }

  function exportFile() {
    setExporting(false);
    void save(exportPassword);
  }

  async function handleFilePicked(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    setImportDone(false);
    setError(null);
    closeImport();
    setReading(true);
    try {
      const text = await file.text();
      const name = file.name ?? "";
      const lockedFile = settingsLocked(text);
      if (lockedFile || simple) setPicked({ name, text, locked: lockedFile });
      else if ((await previewText(text, "")) === "read") setPicked({ name, text, locked: false });
    } catch (err) {
      fail(err instanceof Error ? err.message : String(err));
    } finally {
      setReading(false);
    }
  }

  /** Reads what the file holds, and says whether it could be read or its password was refused. */
  async function previewText(text: string, password: string): Promise<"read" | "wrong" | "failed"> {
    const res = await importSettingsPreview(text, password);
    if (res.ok && res.summary) {
      setPreview(res.summary);
      return "read";
    }
    if (res.code === "import-password" && password !== "") {
      setWrongPassword(t("settingsFile.wrong"));
      return "wrong";
    }
    fail(importProblemText(t, lang, res) ?? placementErrorText(t, lang, res, "settingsIO.importFailed"));
    return "failed";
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
      else fail(placementErrorText(t, lang, r, "settings.error"));
    }
    if (wrote) placementChanged();
  }

  async function confirmImport() {
    if (!picked) return;
    setApplying(true);
    try {
      // A locked file shows what it holds only once its password has opened it.
      if (!simple && !preview) {
        if ((await previewText(picked.text, importPassword)) === "failed") closeImport();
        return;
      }
      const applied = preview;
      const res = await applyImport(picked.text, importPassword);
      if (res.ok) {
        closeImport();
        setImportDone(true);
        if (applied) await excludeChosen(applied);
      } else if (res.code === "import-password") {
        // Nothing was replaced, so the window stays for another try at the password.
        setWrongPassword(t("settingsFile.wrong"));
      } else {
        closeImport();
        fail(importProblemText(t, lang, res) ?? placementErrorText(t, lang, res, "settingsIO.importFailed"));
      }
    } catch (err) {
      closeImport();
      fail(err instanceof Error ? err.message : String(err));
    } finally {
      setApplying(false);
    }
  }

  const row = backupPasswordRow(locked, typed, keeping);
  const opening = !!picked && !simple && !preview;

  return (
    <Card title={t("settingsIO.title")} hueIndex={hueIndex}>
      <FieldRow label={t("settingsBackup.password")} hint={t("settingsTransfer.storedInfo")}>
        <span className="glim-backup-password">
          <PasswordField
            value={typed}
            onChange={(e) => setTyped(e.currentTarget.value)}
            autoComplete="new-password"
            placeholder={locked ? t("settingsTransfer.storedTitle") : undefined}
            text={words}
            confirm
            onConfirmedChange={setTypedConfirmed}
            error={refusedKeep}
          />
          <Button
            label={row.action === "replace" ? t("settingsTransfer.change") : t("settingsTransfer.keep")}
            labelKey={row.action === "replace" ? "settingsTransfer.change" : "settingsTransfer.keep"}
            busy={keeping}
            disabled={!row.canSave || !typedConfirmed}
            onClick={() => void keepPassword(typed)}
          />
          {locked && (
            <ConfirmButton
              label={t("settingsTransfer.remove")}
              labelKey="settingsTransfer.remove"
              verb="remove"
              disabled={!row.canRemove}
              onConfirm={() => void keepPassword("")}
            />
          )}
        </span>
      </FieldRow>

      <SettingRow label={t("settingsFile.title")} hint={t("settingsIO.desc")}>
        <div data-testid="backup-buttons" className="flex flex-wrap items-center justify-end gap-3">
          <Button
            label={t("settingsIO.exportButton")}
            labelKey="settingsIO.exportButton"
            glyph={<IconExport />}
            busy={working}
            disabled={working || applying}
            title={working ? t("settingsIO.exporting") : undefined}
            onClick={startExport}
          />
          <Button
            label={t("settingsIO.importButton")}
            labelKey="settingsIO.importButton"
            glyph={<IconImport />}
            busy={reading || applying}
            disabled={reading || working || applying}
            title={reading ? t("settingsIO.reading") : applying ? t("settingsIO.importing") : undefined}
            onClick={() => fileInputRef.current?.click()}
          />
          <input
            ref={fileInputRef}
            type="file"
            accept="application/json,.json"
            onChange={(e) => void handleFilePicked(e)}
            className="hidden"
          />
        </div>
      </SettingRow>
      {error && (
        <div key={refused} className="glim-shake text-subline">
          <p className="text-statusFail">{error}</p>
        </div>
      )}
      {importDone && (
        <span className="inline-flex items-center gap-1 text-xs text-statusOk">
          <CheckDraw />
          {t("settingsIO.importSuccess")}
        </span>
      )}

      {exporting && (
        <InBody>
        <ConfirmPrompt
          title={t("settingsIO.exportButton")}
          message={t("settingsBackup.exportAsk")}
          confirmLabel={t("settingsIO.exportButton")}
          confirmLabelKey="settingsIO.exportButton"
          cancelLabel={t("settingsIO.cancel")}
          confirmDisabled={exportPassword !== "" && !exportConfirmed}
          extra={
            <div className="flex flex-col gap-3">
              <FieldRow label={t("settingsFile.password")}>
                <PasswordField
                  value={exportPassword}
                  autoComplete="new-password"
                  text={words}
                  confirm
                  onConfirmedChange={setExportConfirmed}
                  onChange={(e) => setExportPassword(e.currentTarget.value)}
                />
              </FieldRow>
              <p className="text-subline text-stone-textMuted">{t("settingsIO.passwordHint")}</p>
            </div>
          }
          onCancel={() => setExporting(false)}
          onConfirm={exportFile}
        />
        </InBody>
      )}

      {picked && (
        <InBody>
        <ConfirmPrompt
          title={t("settingsIO.importButton")}
          message={t("settingsBackup.confirm").replace("{file}", () => picked.name)}
          confirmLabel={opening ? t("settingsIO.importButton") : t("settingsIO.confirmButton")}
          confirmLabelKey={opening ? "settingsIO.importButton" : "settingsIO.confirmButton"}
          cancelLabel={t("settingsIO.cancel")}
          confirmDisabled={applying || (picked.locked && !preview && importPassword === "")}
          confirmAsk={opening ? undefined : { verb: "overwrite" }}
          extra={
            <div className="flex flex-col gap-3">
              {picked.locked && !preview && (
                <FieldRow label={t("settingsFile.password")} hint={t("settingsBackup.locked")}>
                  <PasswordField
                    value={importPassword}
                    autoComplete="current-password"
                    text={words}
                    error={wrongPassword}
                    onChange={(e) => {
                      setImportPassword(e.currentTarget.value);
                      setWrongPassword(undefined);
                    }}
                  />
                </FieldRow>
              )}
              {preview && <ImportPreview preview={preview} exclusions={exclusions} setExclusions={setExclusions} />}
              {!opening && (
                <div className="rounded-card bg-statusWarnBg px-3 py-2.5 text-xs text-statusWarn leading-relaxed">
                  {t("settingsIO.confirmWarning")}
                </div>
              )}
            </div>
          }
          onCancel={closeImport}
          onConfirm={() => void confirmImport()}
        />
        </InBody>
      )}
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

/** Draws a window in the body, since the card slides in and a transformed ancestor would confine a fixed backdrop to its own box. */
function InBody({ children }: { children: ReactNode }) {
  return createPortal(children, document.body);
}
