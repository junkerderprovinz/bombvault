// The devices that wait to be let in, on the desktop app's server page.
import { useState } from "react";
import { listOf } from "@glimstone/core";
import { Card } from "../shared";
import { Button } from "../../../components/Button";
import { ConfirmButton } from "../../../components/ConfirmButton";
import { Rows, SettingRow } from "../../../components/storage/rows";
import { IconConfirm, IconReject } from "../../../components/glyphs";
import { IconFleet } from "../../../components/navGlyphs";
import { approveMember, refuseMember, type GroupState, type WaitingMember } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { PHONE_PATH } from "../../instances/InstanceCard";

type T = ReturnType<typeof useT>["t"];

function memberGlyph(kind: string | undefined) {
  if (kind !== "android") return <IconFleet />;
  return (
    <svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true">
      <path fillRule="evenodd" d={PHONE_PATH} />
    </svg>
  );
}

/** WaitingCard lists the devices that entered the twelve words and wait for
 *  somebody here to let them in, each with its key to compare with what it
 *  shows, and says when this instance waits on another one. It stands only
 *  while there is something to decide or wait for. */
export function WaitingCard({
  group,
  onGroup,
  t,
  hueIndex,
}: {
  group: GroupState;
  onGroup: (g: GroupState) => void;
  t: T;
  hueIndex: number;
}) {
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const waiting = group.waiting ?? [];
  const asks = waiting.filter((w) => !w.there);
  const there = waiting.filter((w) => w.there);
  const { lang } = useT();
  if (asks.length === 0 && there.length === 0) return null;

  async function decide(w: WaitingMember, approve: boolean) {
    setBusy(w.id);
    try {
      const res = await (approve ? approveMember(w.id) : refuseMember(w.id));
      if (res.ok) {
        onGroup(res);
        setError(null);
      } else {
        setError(res.error ?? t("pairing.loadError"));
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t("pairing.loadError"));
    } finally {
      setBusy(null);
    }
  }

  const ownKey = group.fingerprint ? t("pairing.ownKey").replace("{fingerprint}", () => group.fingerprint ?? "") : "";
  return (
    <Card title={t("pairing.pendingTitle")} hint={t("pairing.pendingTip")} hueIndex={hueIndex}>
      <div data-testid="waiting" className="flex flex-col gap-3">
        {asks.length > 0 && (
          <Rows as="ul">
            {asks.map((w) => (
              <SettingRow
                key={w.id}
                as="li"
                label={w.name || w.id}
                attention
                note={
                  <>
                    {w.fingerprint && <span>{t("pairing.fingerprint").replace("{fingerprint}", () => w.fingerprint ?? "")}</span>}
                    {!w.online && <span className="block text-statusWarn">{t("pairing.offRelay")}</span>}
                  </>
                }
                glyph={<span className="text-accentGlyph [&>svg]:h-4.5 [&>svg]:w-4.5">{memberGlyph(w.kind)}</span>}
              >
                <ConfirmButton
                  label={t("pairing.refuse")}
                  labelKey="pairing.refuse"
                  question={t("pairing.refuseAsk")}
                  glyph={<IconReject />}
                  tone="neutral"
                  onConfirm={() => void decide(w, false)}
                  disabled={busy !== null}
                />
                <Button
                  label={t("pairing.approve")}
                  labelKey="pairing.approve"
                  glyph={<IconConfirm />}
                  tone="neutral"
                  onClick={() => void decide(w, true)}
                  disabled={busy !== null}
                  busy={busy === w.id}
                />
              </SettingRow>
            ))}
          </Rows>
        )}
        {there.length > 0 && (
          <p className="text-sm text-stone-textSub">
            {t("pairing.awaiting").replace("{names}", () =>
              listOf(
                lang,
                there.map((w) => w.name || w.id)
              )
            )}
          </p>
        )}
        {ownKey && <SettingRow label={ownKey} hint={t("pairing.ownKeyTip")} />}
        {error && <p className="text-caption text-statusFail">{error}</p>}
      </div>
    </Card>
  );
}
