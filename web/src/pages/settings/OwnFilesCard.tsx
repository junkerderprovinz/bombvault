import { useCallback, useEffect, useMemo, useState } from "react";
import { componentText, type SignInMe, type ToastSeverity } from "@glimstone/core";
import { EncryptionCard } from "@glimstone/react/EncryptionCard";
import { getEncryption, newEncryptionCodes, type EncryptionState } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { signIn } from "../../lib/signInKit";

/** OwnFilesCard shows whether the password encrypts what BombVault itself keeps, and makes the recovery codes that
 *  open it on another machine. It stays out where the system's own key store holds the key. */
export function OwnFilesCard({ hueIndex, notify }: { hueIndex: number; notify: (message: string, severity: ToastSeverity) => void }) {
  const { lang } = useT();
  const text = useMemo(() => componentText(lang).encryptionCard, [lang]);
  const [key, setKey] = useState<EncryptionState | null>(null);
  const [me, setMe] = useState<SignInMe | null>(null);

  const load = useCallback(async () => {
    const [state, visitor] = await Promise.all([getEncryption().catch(() => null), signIn.me()]);
    if (state?.ok) setKey(state);
    if (visitor.ok) setMe(visitor.value);
  }, []);

  useEffect(() => {
    void load();
    return signIn.subscribe(() => void load());
  }, [load]);

  async function makeCodes() {
    const codes = await newEncryptionCodes();
    if (codes) void load();
    return codes;
  }

  if (!key?.offered) return null;
  return (
    <EncryptionCard
      app="BombVault"
      text={text}
      encryption={{ sealed: !!key.encrypted, readable: !!key.readable, codes: key.codes ?? 0 }}
      passwordSet={me?.password}
      signedOff={me?.via === "noSignIn"}
      onNewCodes={makeCodes}
      notify={notify}
      hueIndex={hueIndex}
    />
  );
}
