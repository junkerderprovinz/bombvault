import { useEffect, useId, useState } from "react";
import { Button } from "../components/Button";
import { BackupExportImport } from "../components/glim-local/BackupExportImport";
import { BottomSheet } from "../components/mobile/BottomSheet";
import { IconClose } from "../components/navGlyphs";
import type { useT } from "../lib/i18n";
import type { PairError, Request, RestoreStep } from "./bridge";
import { collectLook, putLook } from "./backupLook";

type T = ReturnType<typeof useT>["t"];

/** Set before the page reloads with a restored look, so the next page says it worked. */
const RESTORED = "bv-settings-restored";

const FIELD =
  "w-full rounded-control bg-stone-surface2 px-3.5 py-3 text-sm text-stone-text placeholder:text-fieldPlaceholder glim-field-focus";

function wordsError(t: T, e: PairError): string {
  switch (e.reason) {
    case "count":
      return t("pairing.errWordCount").replace("{count}", String(e.count));
    case "word":
      return t("pairing.errUnknownWord").replace("{position}", String(e.position)).replace("{word}", e.word);
    case "checksum":
      return t("pairing.errChecksum");
  }
}

/**
 * What a restore came to, as a sentence. A finished restore puts the look
 * back and reloads, because every axis of the look reads its storage before
 * the first paint.
 */
export function useRestoreOutcome(t: T, restore: RestoreStep | undefined): string | null {
  const [said, setSaid] = useState<string | null>(() => {
    try {
      const done = sessionStorage.getItem(RESTORED) !== null;
      sessionStorage.removeItem(RESTORED);
      return done ? t("settingsFile.restored") : null;
    } catch {
      return null;
    }
  });
  useEffect(() => {
    if (!restore) return;
    if (restore.stage === "refused") {
      setSaid(t(restore.why === "kind" ? "settingsFile.notSettings" : restore.why === "version" ? "settingsFile.newer" : "settingsFile.broken"));
    } else if (restore.stage === "done") {
      putLook(localStorage, restore.launcher);
      try {
        sessionStorage.setItem(RESTORED, "1");
      } catch {
        // The look is back either way, only the sentence is lost.
      }
      window.location.reload();
    }
    // The step is a new object for every message of the app.
  }, [restore, t]);
  return said;
}

function PasswordField({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  return (
    <input
      type="password"
      aria-label={label}
      placeholder={label}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      autoComplete="off"
      autoCapitalize="off"
      className={FIELD}
    />
  );
}

/** Asks for the password of a settings file that is locked. */
function PasswordSheet({
  t,
  open,
  error,
  onSubmit,
  onClose,
}: {
  t: T;
  open: boolean;
  error?: string;
  onSubmit: (password: string) => void;
  onClose: () => void;
}) {
  const hintId = useId();
  const [password, setPassword] = useState("");

  useEffect(() => {
    if (!open) setPassword("");
  }, [open]);

  return (
    <BottomSheet
      open={open}
      onClose={onClose}
      headerClose={false}
      title={t("settingsFile.import")}
      describedBy={hintId}
      footer={
        <div className="flex flex-col gap-3 py-3">
          <Button label={t("common.cancel")} labelKey="common.cancel" glyph={<IconClose />} tone="neutral" onClick={onClose} className="glim-btn-key w-full" />
          <Button
            label={t("settingsFile.restore")}
            labelKey="settingsFile.restore"
            tone="accent"
            onClick={() => {
              onSubmit(password);
              setPassword("");
            }}
            className="glim-btn-key w-full"
          />
        </div>
      }
    >
      <div className="flex flex-col gap-3 px-4 py-3">
        <p id={hintId} className="text-sm leading-relaxed text-stone-textSub wrap-break-word">
          {t("settingsFile.locked")}
        </p>
        <PasswordField label={t("settingsFile.password")} value={password} onChange={setPassword} />
        {error && (
          <p role="alert" className="text-sm text-stone-textSub">
            {error}
          </p>
        )}
      </div>
    </BottomSheet>
  );
}

function WordsSheet({ t, open, error, send }: { t: T; open: boolean; error?: PairError; send: (r: Request) => void }) {
  const hintId = useId();
  const [words, setWords] = useState("");
  const cancel = () => {
    setWords("");
    send({ op: "restoreCancel" });
  };
  return (
    <BottomSheet
      open={open}
      onClose={cancel}
      headerClose={false}
      title={t("settingsFile.import")}
      describedBy={hintId}
      footer={
        <div className="flex flex-col gap-3 py-3">
          <Button label={t("common.cancel")} labelKey="common.cancel" glyph={<IconClose />} tone="neutral" onClick={cancel} className="glim-btn-key w-full" />
          <Button
            label={t("settingsFile.restore")}
            labelKey="settingsFile.restore"
            tone="accent"
            onClick={() => send({ op: "restoreWords", words })}
            className="glim-btn-key w-full"
          />
        </div>
      }
    >
      <div className="flex flex-col gap-3 px-4 py-3">
        <p id={hintId} className="text-sm leading-relaxed text-stone-textSub wrap-break-word">
          {t("settingsFile.words")}
        </p>
        <textarea
          aria-label={t("settingsFile.wordsLabel")}
          placeholder={t("settingsFile.wordsLabel")}
          value={words}
          onChange={(e) => setWords(e.target.value)}
          rows={3}
          autoCapitalize="off"
          autoCorrect="off"
          spellCheck={false}
          className={FIELD}
        />
        {error && (
          <p role="alert" className="text-sm text-stone-textSub">
            {wordsError(t, error)}
          </p>
        )}
      </div>
    </BottomSheet>
  );
}

/** The sheets a restore asks its questions in, wherever the restore was started. */
export function RestoreSheets({ t, restore, send }: { t: T; restore?: RestoreStep; send: (r: Request) => void }) {
  return (
    <>
      <PasswordSheet
        t={t}
        open={restore?.stage === "password"}
        error={restore?.stage === "password" && restore.wrong ? t("settingsFile.wrong") : undefined}
        onSubmit={(password) => send({ op: "restorePassword", password })}
        onClose={() => send({ op: "restoreCancel" })}
      />
      <WordsSheet t={t} open={restore?.stage === "words"} error={restore?.stage === "words" ? restore.error : undefined} send={send} />
    </>
  );
}

/** Export and import in the shared card body, with the sheets a restore asks its questions in. */
export function BackupControls({ t, restore, send }: { t: T; restore?: RestoreStep; send: (r: Request) => void }) {
  const [password, setPassword] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const said = useRestoreOutcome(t, restore);
  return (
    <>
      <BackupExportImport
        text={{
          sealed: t("settingsTransfer.passwordSealed"),
          open: t("settingsTransfer.passwordOpen"),
          info: t("settingsIO.passwordHint"),
          password: t("settingsFile.password"),
          export: t("settingsFile.export"),
          import: t("settingsFile.import"),
          exportKey: "settingsFile.export",
          importKey: "settingsFile.import",
        }}
        password={password}
        onPassword={setPassword}
        onConfirmed={setConfirmed}
        exportBlocked={password !== "" && !confirmed}
        onExport={() => send({ op: "exportSettings", password, launcher: collectLook(localStorage) })}
        onImport={() => send({ op: "restoreSettings" })}
      >
        {said && (
          <p role="status" className="text-sm text-stone-textSub">
            {said}
          </p>
        )}
      </BackupExportImport>
      <RestoreSheets t={t} restore={restore} send={send} />
    </>
  );
}

/** The welcome screen's way back: restore settings from a file, with the line that says what it brings. */
export function WelcomeRestore({ t, restore, send }: { t: T; restore?: RestoreStep; send: (r: Request) => void }) {
  const said = useRestoreOutcome(t, restore);
  return (
    <div className="flex flex-col items-center gap-3 text-center">
      <Button label={t("settingsFile.welcome")} labelKey="settingsFile.welcome" onClick={() => send({ op: "restoreSettings" })} className="glim-btn-key" />
      <p className="text-sm text-stone-textSub">{said ?? t("settingsFile.welcomeBefore")}</p>
      <RestoreSheets t={t} restore={restore} send={send} />
    </div>
  );
}
