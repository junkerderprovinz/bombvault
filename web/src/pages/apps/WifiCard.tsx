import { useCallback, useEffect, useState } from "react";
import { Card } from "@glimstone/react/Card";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { IconBackupNow, IconRestore } from "../../components/navGlyphs";
import { backUpAndroidWifi, getAndroidWifi, restoreAndroidWifi, type AndroidWifi } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { CardFoot } from "../settings/shared";

interface Props {
  root: boolean;
  running: boolean;
  onStarted: () => void;
}

/** WifiCard backs up and restores the networks the phone has saved. The page
 *  gets their number and the time of the last backup, never a passphrase. */
export function WifiCard({ root, running, onStarted }: Props) {
  const { t } = useT();
  const { push } = useToast();
  const [wifi, setWifi] = useState<AndroidWifi | null>(null);

  const load = useCallback(() => {
    getAndroidWifi()
      .then((r) => setWifi(r.ok ? r : null))
      .catch(() => setWifi(null));
  }, []);

  useEffect(load, [load, running]);

  async function start(call: typeof backUpAndroidWifi) {
    const r = await call().catch(() => null);
    if (!r?.ok) push(r?.error ?? t("settings.error"), "fail");
    onStarted();
  }

  const off = !root || running;
  return (
    <Card title={t("android.wifi.title")} hint={t("android.wifi.hint")} hueIndex={4}>
      <div className="flex flex-col gap-3">
        {wifi && root && <p className="text-sm text-stone-text">{t("android.wifi.saved", wifi.saved)}</p>}
        <p className="text-sm text-stone-textMuted">
          {wifi && wifi.lastBackup > 0 ? t("android.wifi.last").replace("{when}", relativeTime(t, wifi.lastBackup)) : t("android.wifi.never")}
        </p>
        {!root && <p className="text-sm text-stone-textMuted">{t("android.part.needsRoot")}</p>}
        <CardFoot>
          <Button label={t("android.wifi.backUp")} labelKey="android.wifi.backUp" glyph={<IconBackupNow />} disabled={off} onClick={() => void start(backUpAndroidWifi)} />
          <ConfirmButton
            label={t("android.wifi.restore")}
            labelKey="android.wifi.restore"
            verb="overwrite"
            question={t("android.wifi.restoreAsk")}
            glyph={<IconRestore />}
            disabled={off || !wifi || wifi.lastBackup === 0}
            onConfirm={() => void start(restoreAndroidWifi)}
          />
        </CardFoot>
      </div>
    </Card>
  );
}
