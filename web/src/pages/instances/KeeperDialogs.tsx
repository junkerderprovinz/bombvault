// Making a key deposit.
import { useState } from "react";

import { Button } from "../../components/Button";
import { IconKey } from "../../components/glyphs";
import { askKeeper } from "../../lib/api";
import { depositSentence } from "../../lib/depositCodes";
import { useT, type TranslationKey } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { RecoveryCodes } from "./RecoveryCodes";
import { RoleDialog } from "./RoleDialog";
import { ROLES } from "./RoleTile";
import type { Instance } from "./instancesModel";

/** KeeperDialog gives an instance this server's key deposit. It says what the
 *  deposit is and what the person will need on the day it is used, and lets
 *  them make the recovery codes first where there are none. An instance too
 *  old to keep a deposit gets the reason and none. */
export function KeeperDialog({
  instance,
  codes,
  onCodes,
  onClose,
  onDone,
}: {
  instance: Instance;
  /** How many recovery codes of this server are unused. */
  codes: number;
  /** Runs once there are new ones. */
  onCodes: () => void;
  onClose: () => void;
  onDone: () => void;
}) {
  const { t } = useT();
  const { push } = useToast();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const ownLogin = useOwnLogin();
  const named = (key: TranslationKey) => t(key).replaceAll("{peer}", () => instance.name);
  const title = named("instances.role.asTitle").replace("{role}", t(ROLES.keeper.label));

  async function deposit() {
    setError(null);
    setBusy(true);
    try {
      const res = await askKeeper(instance.memberId);
      if (!res.ok) {
        if (!ownLogin.handled(res)) setError(depositSentence(t, res));
        return;
      }
      push(named("keeper.made"), "success");
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("instances.role.saveError"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <RoleDialog
      title={title}
      hint={t(ROLES.keeper.tip)}
      lead={named("keeper.lead")}
      onClose={onClose}
      footer={
        <>
          <Button label={t("common.cancel")} labelKey="common.cancel" tone="neutral" onClick={onClose} disabled={busy} />
          <Button
            label={t("keeper.make")}
            labelKey="keeper.make"
            glyph={<IconKey />}
            tone="accent"
            onClick={() => void deposit()}
            disabled={busy || codes === 0}
            busy={busy}
          />
        </>
      }
    >
      <div className="flex flex-col gap-2">
        <span className="text-subline font-semibold text-stone-textSub">{t("keeper.need.title")}</span>
        <ol data-testid="keeper-needs" className="flex list-decimal flex-col gap-1 ps-5 text-sm text-stone-text">
          <li>{t("keeper.need.words")}</li>
          <li>{t("keeper.need.code")}</li>
          <li>{named("keeper.need.access")}</li>
        </ol>
      </div>
      <p className="text-sm text-stone-textSub">{named("keeper.without")}</p>
      <RecoveryCodes count={codes} onMade={onCodes} />
      {error && <p className="text-xs text-statusFail wrap-break-word">{error}</p>}
      {ownLogin.dialog}
    </RoleDialog>
  );
}
