import { useEffect, useState } from "react";
import { setStartTestOff } from "../../lib/api";
import type { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { ToggleRow } from "../../pages/settings/shared";

type T = ReturnType<typeof useT>["t"];

/** StartTestOffRow keeps an entry out of start tests, scheduled and manual. */
export function StartTestOffRow({ name, initial, onSaved, t }: { name: string; initial: boolean; onSaved?: () => void; t: T }) {
  const [off, setOff] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [shake, setShake] = useState(0);
  const { push } = useToast();
  useEffect(() => setOff(initial), [initial]);

  async function save(next: boolean) {
    setBusy(true);
    try {
      const res = await setStartTestOff(name, next);
      if (res.ok) {
        setOff(next);
        onSaved?.();
      } else {
        push(res.error ?? t("containers.updateSettingFailed"), "fail");
        setShake((n) => n + 1);
      }
    } catch (err) {
      push(err instanceof Error ? err.message : t("containers.updateSettingFailed"), "fail");
      setShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  return (
    <ToggleRow
      label={t("settings.startTestOff")}
      hint={t("settings.startTestOffHint")}
      checked={off}
      onChange={(next) => void save(next)}
      disabled={busy}
      shakeNonce={shake}
    />
  );
}
