import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { componentText, type SignInMe, type ToastSeverity } from "@glimstone/core";
import { EncryptionCard } from "@glimstone/react/EncryptionCard";
import { FieldRowGroup } from "@glimstone/react/FieldRowGroup";
import { Notice } from "@glimstone/react/Notice";
import { getEncryption, newEncryptionCodes, type EncryptionState, type OwnFile } from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { signIn } from "../../lib/signInKit";
import { BackupEncryptionPicture, BackupEncryptionRows } from "./BackupEncryption";
import { useSettings } from "./settingsStore";
import { Card } from "./shared";

const FILE_NAME: Record<OwnFile, TranslationKey> = {
  settings: "ownFiles.settings",
  signIns: "ownFiles.signIns",
  templates: "ownFiles.templates",
  checkpoints: "ownFiles.checkpoints",
  startTests: "ownFiles.startTests",
  sshKey: "ownFiles.sshKey",
};

/** What the card goes by until the server has said how it keeps its own files. */
const NOT_SAID: EncryptionState = { ok: false, offered: false };

/** How long the card waits before it asks again while files are being changed. */
const CHANGING_MS = 1000;

/** OwnFilesCard is the card for the encryption: whether the password encrypts what BombVault itself keeps, with the
 *  recovery codes that open it on another machine, and the encryption of the backups. Only the backups are left where
 *  the system's own key store holds the key. */
export function OwnFilesCard({ hueIndex, notify }: { hueIndex: number; notify: (message: string, severity: ToastSeverity) => void }) {
  const { t, lang } = useT();
  const { settings } = useSettings();
  const [key, setKey] = useState<EncryptionState | null>(null);
  const [me, setMe] = useState<SignInMe | null>(null);
  const again = useRef<number | undefined>(undefined);

  const text = useMemo(() => {
    const words = {
      ...componentText(lang).encryptionCard,
      onLine: t(settings.encryptionEnabled ? "ownFiles.onLine" : "ownFiles.onLineOwn"),
      offLine: t("ownFiles.offLine"),
      signInLine: t("ownFiles.signInLine"),
    };
    if (!key?.unconverted?.length) return words;
    const files = new Intl.ListFormat(lang, { type: "conjunction" }).format(key.unconverted.map((id) => t(FILE_NAME[id])));
    const line = t("ownFiles.partlyLine").replace("{files}", () => files);
    return key.recoverable
      ? { ...words, readable: t("ownFiles.partly"), readableLine: line }
      : { ...words, off: t("ownFiles.partlyBack"), offLine: line, signInLine: line };
  }, [t, lang, key, settings.encryptionEnabled]);

  const load = useCallback(async () => {
    window.clearTimeout(again.current);
    const [state, visitor] = await Promise.all([getEncryption().catch(() => null), signIn.me()]);
    // Until the files are converted the card keeps what it showed before.
    setKey((shown) => (state?.ok && !state.changing ? state : (shown ?? NOT_SAID)));
    if (state?.changing) {
      window.clearTimeout(again.current);
      again.current = window.setTimeout(() => void load(), CHANGING_MS);
      return;
    }
    if (visitor.ok) setMe(visitor.value);
  }, []);

  useEffect(() => {
    void load();
    const stop = signIn.subscribe(() => void load());
    return () => {
      stop();
      window.clearTimeout(again.current);
    };
  }, [load]);

  async function makeCodes(password?: string) {
    const codes = await newEncryptionCodes(password);
    if (Array.isArray(codes)) void load();
    return codes;
  }

  if (!key) return null;
  const waits = me?.password && me.via !== "noSignIn" ? (key.passwordWaits ?? []) : [];
  const backups = (
    <>
      <BackupEncryptionRows />
      {waits.length > 0 && (
        <Notice tone="warn">
          {t("passwordKey.waitingSignIn").replace("{places}", () => new Intl.ListFormat(lang, { type: "conjunction" }).format(waits))}
        </Notice>
      )}
      {!key.offered && key.passwordWaits && me && !me.password && <Notice tone="warn">{t("passwordKey.noPassword")}</Notice>}
    </>
  );
  if (!key.offered)
    return (
      <Card title={componentText(lang).encryptionCard.title} hueIndex={hueIndex}>
        <BackupEncryptionPicture />
        <FieldRowGroup>{backups}</FieldRowGroup>
      </Card>
    );
  const partly = !!key.unconverted?.length;
  return (
    <EncryptionCard
      app="BombVault"
      oneSetOfCodes
      text={text}
      encryption={{ sealed: !!key.recoverable, readable: !!key.readable || partly, codes: key.codes ?? 0 }}
      passwordSet={me?.password}
      signedOff={me?.via === "noSignIn"}
      onNewCodes={makeCodes}
      notify={notify}
      hueIndex={hueIndex}
      picture={<BackupEncryptionPicture />}
    >
      {backups}
    </EncryptionCard>
  );
}
