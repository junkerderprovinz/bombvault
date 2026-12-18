// Stands in for the body of GlimStone's BackupCard until the package ships it.
import { useState, type ReactNode } from "react";
import { PasswordField } from "@glimstone/react/PasswordField";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconExport, IconImport } from "../glyphs";

export type BackupExportImportText = {
  /** The band's title while a password is typed. */
  sealed: string;
  /** The band's title without one. */
  open: string;
  /** What the password does, under the title. */
  info: string;
  password: string;
  /** Said while the export or the picked file is being worked on. */
  exporting?: string;
  reading?: string;
  export: string;
  import: string;
  /** The translation keys behind the two labels, which pick their glyphs in glyph mode. */
  exportKey: string;
  importKey: string;
};

/** The password the server keeps, which seals an export when none is typed. */
export type StoredPassword = {
  locked: boolean;
  busy?: boolean;
  /** Keeps the typed password, or replaces the stored one. */
  onKeep: (password: string) => void;
  onRemove: () => void;
  text: {
    title: string;
    info: string;
    keep: string;
    change: string;
    save: string;
    cancel: string;
    remove: string;
  };
};

function Lock() {
  return (
    <svg className="glim-backup-lock" width="22" height="22" viewBox="0 0 24 24" aria-hidden>
      <path d="M7 10V7a5 5 0 0 1 10 0v3" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
      <rect x="4" y="10" width="16" height="12" rx="2.5" fill="currentColor" />
    </svg>
  );
}

/**
 * The protection band with the one optional password, and Export and Import
 * alone at the end. What an import asks for stands between the two as
 * children.
 */
export function BackupExportImport({
  text,
  password,
  onPassword,
  onConfirmed,
  onExport,
  onImport,
  exporting = false,
  importing = false,
  disabled = false,
  exportBlocked = false,
  exportShake = 0,
  importShake = 0,
  stored,
  children,
}: {
  text: BackupExportImportText;
  password: string;
  onPassword: (next: string) => void;
  onConfirmed?: (same: boolean) => void;
  onExport: () => void;
  onImport: () => void;
  exporting?: boolean;
  importing?: boolean;
  disabled?: boolean;
  /** A password that was typed once and not yet repeated. */
  exportBlocked?: boolean;
  /** Replays the shake of a refused export or import when it changes. */
  exportShake?: number;
  importShake?: number;
  stored?: StoredPassword;
  children?: ReactNode;
}) {
  const [changing, setChanging] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  const showStored = !!stored?.locked && !changing;
  const ready = password !== "" && confirmed;

  function leaveChange() {
    setChanging(false);
    onPassword("");
  }

  return (
    <div className="flex flex-col gap-4">
      <div data-glim="backup-band" className="glim-backup-band">
        <Lock />
        <div className="glim-backup-band-text">
          <p className="glim-backup-band-title">{showStored ? stored.text.title : password ? text.sealed : text.open}</p>
          <p className="glim-backup-band-info">{showStored ? stored.text.info : text.info}</p>
        </div>
        {showStored ? (
          <div className="glim-backup-band-field glim-backup-band-buttons">
            <Button label={stored.text.change} labelKey="settingsTransfer.change" onClick={() => setChanging(true)} disabled={stored.busy} />
            <ConfirmButton
              label={stored.text.remove}
              labelKey="settingsTransfer.remove"
              verb="remove"
              onConfirm={stored.onRemove}
              disabled={stored.busy}
            />
          </div>
        ) : (
          <div className="glim-backup-band-field">
            <PasswordField
              width="fill"
              aria-label={text.password}
              value={password}
              autoComplete="new-password"
              onChange={(e) => onPassword(e.currentTarget.value)}
              confirm
              onConfirmedChange={(same) => {
                setConfirmed(same);
                onConfirmed?.(same);
              }}
            />
            {stored && (
              <div className="glim-backup-band-buttons">
                {changing && <Button label={stored.text.cancel} labelKey="settingsIO.cancel" onClick={leaveChange} />}
                <Button
                  label={changing ? stored.text.save : stored.text.keep}
                  labelKey={changing ? "settingsTransfer.save" : "settingsTransfer.keep"}
                  onClick={() => {
                    stored.onKeep(password);
                    setChanging(false);
                  }}
                  disabled={!ready || stored.busy}
                />
              </div>
            )}
          </div>
        )}
      </div>
      {children}
      <div className="glim-backup-actions">
        <Button
          key={`export-${exportShake}`}
          label={text.export}
          labelKey={text.exportKey}
          glyph={<IconExport />}
          onClick={onExport}
          disabled={disabled || exporting || exportBlocked}
          busy={exporting}
          title={exporting ? text.exporting : undefined}
          className={`glim-btn-wrap ${exportShake ? "glim-shake" : ""}`}
        />
        <Button
          key={`import-${importShake}`}
          label={text.import}
          labelKey={text.importKey}
          glyph={<IconImport />}
          onClick={onImport}
          disabled={disabled || importing}
          busy={importing}
          title={importing ? text.reading : undefined}
          className={`glim-btn-wrap ${importShake ? "glim-shake" : ""}`}
        />
      </div>
    </div>
  );
}
