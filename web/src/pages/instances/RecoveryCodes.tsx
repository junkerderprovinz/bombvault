// The recovery codes where the key deposits need them. They are the codes of the encryption card in the settings, so
// the words and the window that shows new ones are the kit's.
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import {
  componentText,
  createEncryptionCardFlow,
  encryptionCodesLeft,
  encryptionCodesWords,
  encryptionPasswordError,
  showTileRefusal,
  type EncryptionCardOptions,
} from "@glimstone/core";
import { Button } from "@glimstone/react/Button";
import { ConfirmButton } from "@glimstone/react/ConfirmButton";
import { FieldRow } from "@glimstone/react/FieldRow";
import { PasswordField } from "@glimstone/react/PasswordField";
import { Pill } from "@glimstone/react/Pill";
import { Window } from "@glimstone/react/Window";

import { getEncryption, newEncryptionCodes } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { signIn } from "../../lib/signInKit";
import { useToast } from "../../lib/toast";

/** What stands between a person and new codes, "" for nothing. */
type Missing = "" | "password" | "signIn";

/** RecoveryCodes says how many recovery codes are left and makes new ones. `onMade` runs once there are new ones. */
export function RecoveryCodes({ count, onMade }: { count: number; onMade: () => void }) {
  const { t, lang } = useT();
  const { push } = useToast();
  const [missing, setMissing] = useState<Missing>("");
  const [signedOff, setSignedOff] = useState(false);
  const text = componentText(lang).encryptionCard;

  useEffect(() => {
    void Promise.all([getEncryption().catch(() => null), signIn.me()]).then(([key, me]) => {
      if (me.ok) setSignedOff(me.value.via === "noSignIn");
      if (key?.offered && !key.recoverable) setMissing(me.ok && me.value.password ? "signIn" : "password");
    });
  }, []);

  const options = useRef<EncryptionCardOptions>(null!);
  options.current = {
    app: "BombVault",
    text,
    signedOff,
    notify: push,
    onNewCodes: async (password) => {
      const codes = await newEncryptionCodes(password);
      if (Array.isArray(codes)) onMade();
      return codes;
    },
  };
  const [flow] = useState(() => createEncryptionCardFlow(() => options.current));
  const s = useSyncExternalStore(flow.subscribe, flow.state);
  useEffect(() => showTileRefusal(s.refusal), [s.refusal]);
  const make = () => void flow.make();

  return (
    <div data-testid="recovery-codes" className="flex flex-col gap-2">
      <FieldRow label={text.codes} hint={t("keeper.codesHint")}>
        <Pill className="glim-num">{encryptionCodesLeft(count, text)}</Pill>
        {missing === "" && !s.asking && count > 0 && (
          <ConfirmButton
            label={text.codesAgain}
            labelKey="retry"
            verb="overwrite"
            text={text.confirmButton}
            onConfirm={make}
            busy={s.busy}
            data-signin-tile="encryption-codes"
          />
        )}
        {missing === "" && !s.asking && count === 0 && (
          <Button label={text.codesNew} labelKey="add" onClick={make} busy={s.busy} data-signin-tile="encryption-codes" />
        )}
      </FieldRow>
      {missing !== "" && <p className="text-sm text-stone-textSub">{t(missing === "signIn" ? "ownFiles.signInLine" : "keeper.codesPassword")}</p>}
      {s.asking && (
        <>
          <FieldRow label={text.current}>
            <PasswordField
              autoComplete="current-password"
              value={s.password}
              text={text.passwordField}
              error={encryptionPasswordError(s, text)}
              onChange={(e) => flow.setPassword(e.target.value)}
              onKeyDown={(e) => {
                if (e.key !== "Enter") return;
                e.preventDefault();
                make();
              }}
            />
          </FieldRow>
          <div className="flex flex-wrap justify-end gap-2">
            <Button label={text.cancel} labelKey="common.cancel" onClick={flow.cancel} />
            <Button
              label={text.codesNew}
              labelKey="add"
              tone="accent"
              onClick={make}
              busy={s.busy}
              disabled={s.password === ""}
              data-signin-tile="encryption-codes"
            />
          </div>
        </>
      )}
      {s.codes && (
        <Window
          title={text.codes}
          text={{ cancel: text.saved, close: text.saved }}
          closeOnBackdrop={false}
          onClose={flow.close}
          actions={[
            { label: text.copy, labelKey: "copy", onClick: () => (void flow.copy(), false) },
            { label: text.download, labelKey: "download", onClick: () => (flow.download(), false) },
            { label: text.saved, labelKey: "confirm", primary: true, wayOut: true },
          ]}
        >
          <div className="glim-signin-tile-body">
            <p className="glim-signin-tile-text">{encryptionCodesWords(text, true).text}</p>
            <ul className="glim-signin-tile-codes glim-signin-tile-codes--long">
              {s.codes.map((code) => (
                <li key={code}>{code}</li>
              ))}
            </ul>
          </div>
        </Window>
      )}
    </div>
  );
}
