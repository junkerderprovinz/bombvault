import { useState } from "react";
import { componentText, type SignInMe, type ToastSeverity } from "@glimstone/core";
import { FieldRow } from "@glimstone/react/FieldRow";
import { Notice } from "@glimstone/react/Notice";
import { PasswordField } from "@glimstone/react/PasswordField";
import { Toggle } from "@glimstone/react/Toggle";
import { Button } from "../../components/Button";
import { IconKey } from "../../components/glyphs";
import { explainedError, openBackupsWithPassword, type PasswordKeyPlaceState, type PasswordKeyState } from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import type { SaveState } from "./shared";
import { useSettings } from "./settingsStore";

const LINE: Record<Exclude<PasswordKeyPlaceState, "held">, TranslationKey> = {
  waiting: "passwordKey.waiting",
  older: "passwordKey.older",
  removal: "passwordKey.removal",
};

/** PasswordOpensRows are the switch that has the password open the backups and what the storage locations still miss
 *  for it. */
export function PasswordOpensRows({
  state,
  me,
  reload,
  notify,
}: {
  state: PasswordKeyState;
  me: SignInMe | null;
  reload: () => Promise<void>;
  notify: (message: string, severity: ToastSeverity) => void;
}) {
  const { t, lang } = useT();
  const { settings, fieldPulse, autoSaveField, mergedFieldBusy, mergedFieldShake } = useSettings();
  const [, setSaveState] = useState<SaveState>("idle");
  const [, setSaveError] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const refused = mergedFieldShake.passwordOpensBackups ?? 0;
  const saved = fieldPulse.passwordOpensBackups ?? 0;

  const placesIn = (wanted: PasswordKeyPlaceState) => {
    const names = state.places.filter((place) => place.state === wanted).map((place) => place.location);
    return names.length > 0 ? new Intl.ListFormat(lang, { type: "conjunction" }).format(names) : null;
  };
  const line = (wanted: keyof typeof LINE, key = LINE[wanted]) => {
    const names = state.busy ? null : placesIn(wanted);
    return names && t(key).replace("{places}", () => names);
  };
  const canType = !!me?.password && !me.twoFactor;
  const waiting = line("waiting", canType ? LINE.waiting : "passwordKey.waitingSignIn");
  const adding = state.busy ? placesIn("waiting") : null;
  const older = line("older");
  const removal = line("removal");
  const missing = !state.on || !me ? null : !me.password ? t("passwordKey.noPassword") : state.tooShort ? t("passwordKey.short") : null;
  const complete = state.on && !state.busy && state.places.length > 0 && state.places.every((place) => place.state === "held");

  async function turn(on: boolean) {
    setAsking(false);
    if (await autoSaveField("passwordOpensBackups", on, setSaveState, setSaveError)) await reload();
  }

  return (
    <>
      <FieldRow data-new="password-opens" data-search-row={t("passwordKey.title")} label={t("passwordKey.title")} hint={t("passwordKey.hint")}>
        <Toggle
          key={`${refused}:${saved}`}
          className={refused ? "glim-shake" : saved ? "glim-confirm" : undefined}
          checked={settings.passwordOpensBackups}
          onChange={(v) => void turn(v)}
          disabled={mergedFieldBusy.passwordOpensBackups}
        />
      </FieldRow>
      {missing && <Notice tone="warn">{missing}</Notice>}
      {complete && <Notice tone="ok">{t("passwordKey.all")}</Notice>}
      {adding && <Notice tone="neutral">{t("passwordKey.adding").replace("{places}", () => adding)}</Notice>}
      {waiting && !asking && (
        <Notice
          tone="warn"
          action={canType && <Button label={t("passwordKey.add")} labelKey={null} glyph={<IconKey />} onClick={() => setAsking(true)} />}
        >
          {waiting}
        </Notice>
      )}
      {waiting && asking && <PasswordQuestion onClose={() => setAsking(false)} reload={reload} notify={notify} />}
      {older && <Notice tone="neutral">{older}</Notice>}
      {removal && <Notice tone="warn">{removal}</Notice>}
    </>
  );
}

/** PasswordQuestion takes the password the waiting places are to open with, which the server keeps nowhere. */
function PasswordQuestion({
  onClose,
  reload,
  notify,
}: {
  onClose: () => void;
  reload: () => Promise<void>;
  notify: (message: string, severity: ToastSeverity) => void;
}) {
  const { t, lang } = useT();
  const words = componentText(lang);
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  async function add() {
    if (busy || password === "") return;
    setBusy(true);
    try {
      const answer = await openBackupsWithPassword(password);
      if (answer === "wrongPassword") setError(words.encryptionCard.wrong);
      else if (answer === "throttled") setError(words.encryptionCard.throttled);
      else {
        onClose();
        await reload();
        if (answer?.places.some((place) => place.state === "waiting")) notify(t("passwordKey.unreached"), "warn");
      }
    } catch (err) {
      notify(explainedError(err) ?? t("settings.error"), "fail");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <FieldRow label={words.encryptionCard.current}>
        <PasswordField
          autoComplete="current-password"
          autoFocus
          value={password}
          text={words.passwordField}
          error={error}
          onChange={(e) => {
            setPassword(e.target.value);
            setError(undefined);
          }}
          onKeyDown={(e) => {
            if (e.key !== "Enter") return;
            e.preventDefault();
            void add();
          }}
        />
      </FieldRow>
      <div className="glim-signin-tile-foot">
        <Button label={t("common.cancel")} labelKey="common.cancel" onClick={onClose} />
        <Button label={t("passwordKey.add")} labelKey={null} glyph={<IconKey />} tone="accent" busy={busy} disabled={password === "" && !busy} onClick={() => void add()} />
      </div>
    </>
  );
}
