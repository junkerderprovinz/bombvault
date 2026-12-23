import { useState } from "react";

import { explainedError, getBackupKey } from "../../lib/api";
import { copyText } from "../../lib/clipboard";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { useIsDesktop } from "../../lib/useMediaQuery";
import { Button } from "../Button";
import { ConfirmButton } from "../ConfirmButton";
import { IconEye, IconEyeOff } from "../glyphs";
import { IconCopy } from "../navGlyphs";

// The height a finger needs, as the other actions of the overview rows take it.
const TOUCH = "pointer-coarse:[--btn-h:2.75rem]";

/** The key in blocks of eight, which is easier to read aloud and to compare. */
function inBlocks(key: string): string {
  return key.match(/.{1,8}/g)?.join(" ") ?? key;
}

/** BackupKeyReveal shows the key that opens this server's backups, but only
 *  after a second click. The key is fetched then and dropped again on Hide. */
export function BackupKeyReveal() {
  const { t } = useT();
  const { push } = useToast();
  const desktop = useIsDesktop();
  const [key, setKey] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);

  async function load() {
    setBusy(true);
    setFailure(null);
    try {
      const res = await getBackupKey();
      if (res.ok && res.key) setKey(res.key);
      else setFailure(t("backupKey.failed"));
    } catch (err) {
      setFailure(explainedError(err) ?? t("backupKey.failed"));
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    if (key && (await copyText(key))) push(t("backupKey.copied"), "success");
  }

  if (key === null)
    return (
      <div className="flex flex-col items-start gap-2 max-md:items-end">
        <ConfirmButton
          label={t("backupKey.show")}
          labelKey={null}
          question={t("backupKey.ask")}
          glyph={<IconEye />}
          busy={busy}
          className={TOUCH}
          onConfirm={() => void load()}
        />
        {failure && (
          <p role="alert" className="text-xs text-statusFail wrap-break-word">
            {failure}
          </p>
        )}
      </div>
    );

  return (
    <div className="flex max-w-full min-w-0 items-center gap-2">
      <input
        readOnly
        value={inBlocks(key)}
        aria-label={t("backupKey.field")}
        dir="ltr"
        spellCheck={false}
        onFocus={(e) => e.currentTarget.select()}
        className="w-[38rem] max-w-full min-w-0 rounded-control bg-stone-surface2 px-3 py-1.5 text-start font-mono text-xs tracking-wide text-stone-text glim-field-focus"
      />
      <Button className={TOUCH} glyphOnly={!desktop} label={t("common.copy")} labelKey="common.copy" glyph={<IconCopy />} onClick={() => void copy()} />
      <Button className={TOUCH} glyphOnly={!desktop} label={t("backupKey.hide")} labelKey={null} glyph={<IconEyeOff />} tone="neutral" onClick={() => setKey(null)} />
    </div>
  );
}
