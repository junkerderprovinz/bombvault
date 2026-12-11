import { useEffect, useState } from "react";

import { getImager, installImager, type ImagerState } from "../../lib/disks";
import { useT } from "../../lib/i18n";
import { useToast } from "../../lib/toast";
import { Card } from "../../pages/settings/shared";
import { Button } from "../Button";
import { IconShieldOn } from "../glyphs";

type Outcome = { reason: "refused" } | { reason: "failed"; error: string } | null;

/**
 * ImagerCard offers to set up the helper that reads whole disks with
 * administrator rights, wherever the desktop app needs it and it is missing.
 * It renders nothing once the helper runs or where no helper is needed.
 */
export function ImagerCard({ hueIndex = 0, onReady }: { hueIndex?: number; onReady?: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const [state, setState] = useState<ImagerState | null>(null);
  const [os, setOs] = useState("");
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<Outcome>(null);

  useEffect(() => {
    getImager()
      .then((res) => {
        setState(res.state);
        setOs(res.os);
      })
      .catch(() => undefined);
  }, []);

  if (state !== "missing" && state !== "admins-only") return null;

  async function install() {
    setBusy(true);
    setOutcome(null);
    const res = await installImager().catch((err: unknown) => ({ ok: false, reason: "failed" as const, error: String(err) }));
    setBusy(false);
    if (res.ok) {
      setState("ready");
      push(t("disks.imager.ready"), "success");
      onReady?.();
      return;
    }
    if (res.reason === "admins-only") setState("admins-only");
    else if (res.reason === "refused") setOutcome({ reason: "refused" });
    else setOutcome({ reason: "failed", error: res.error ?? "" });
  }

  const adminsOnly = state === "admins-only";
  return (
    <div data-imager={state} className="grid">
      <Card
        title={t("disks.imager.title")}
        hueIndex={hueIndex}
        foot={
          adminsOnly ? undefined : (
            <Button
              label={t(outcome ? "disks.imager.retry" : "disks.imager.install")}
              labelKey={outcome ? "disks.imager.retry" : "disks.imager.install"}
              glyph={<IconShieldOn />}
              onClick={() => void install()}
              busy={busy}
              disabled={busy}
            />
          )
        }
      >
        {adminsOnly ? (
          <p className="text-sm text-stone-textSub">{t("disks.imager.adminsOnly")}</p>
        ) : (
          <>
            <p className="text-sm text-stone-textSub">{t("disks.imager.why")}</p>
            <p className="text-sm text-stone-textSub">{t(os === "windows" ? "disks.imager.promptWindows" : "disks.imager.promptLinux")}</p>
            {outcome?.reason === "refused" && <p className="text-sm text-stone-text">{t("disks.imager.refused")}</p>}
            {outcome?.reason === "failed" && <p className="text-sm text-statusFail">{t("disks.imager.failed").replace("{error}", outcome.error)}</p>}
          </>
        )}
      </Card>
    </div>
  );
}
