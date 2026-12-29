// KeyDepositWindow is this server's side of the key deposits: where its own
// recovery codes stand and which instances keep its deposit, and what it
// keeps for others, with the requests to hand that out.
import { useState } from "react";
import { EmptyState } from "@glimstone/react/EmptyState";

import { Badge, type BadgeTone } from "../../components/Badge";
import { Button } from "../../components/Button";
import { IconKey, IconUpload } from "../../components/glyphs";
import { unixOf } from "../../components/zfs/replica/replicaModel";
import { askKeeper, renewDeposits } from "../../lib/api";
import type { DepositState, Deposits } from "../../lib/api";
import { depositSentence } from "../../lib/depositCodes";
import { useT, type TranslationKey } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { useOwnLogin } from "../../lib/useOwnLogin";
import { hueCounter } from "../settings/shared";
import { KeptDeposits, ReleaseRequests } from "./DepositRows";
import { ENTRY_LIST, InstanceWindow, WindowSection } from "./InstanceWindow";
import { RecoveryCodes } from "./RecoveryCodes";
import { depositStateLabel } from "./RoleTile";
import type { InstancesState } from "./useInstances";
import { EmptyArt } from "../../components/emptyArt";

type Sent = Deposits["sent"][number];

const STATE_TONE: Partial<Record<string, BadgeTone>> = { held: "ok", changed: "fail", declined: "neutral" };

const DEPOSIT_HELP: Partial<Record<DepositState, TranslationKey>> = {
  stale: "keeper.staleText",
  changed: "keeper.changedText",
  declined: "keeper.declinedText",
};

/** depositHelp is what a deposit that is not current needs, in a sentence.
 *  A current deposit has none, and neither has one in a state this build
 *  does not know. */
export function depositHelp(state: string): TranslationKey | undefined {
  return state in DEPOSIT_HELP ? DEPOSIT_HELP[state as DepositState] : undefined;
}

export function KeyDepositWindow({ state, onClose }: { state: InstancesState; onClose: () => void }) {
  const { t } = useT();
  const { push } = useToast();
  const ownLogin = useOwnLogin();
  const [busy, setBusy] = useState("");
  const { codes, codesNeeded, sent, kept, releases } = state.deposits;
  const nextHue = hueCounter();
  const waiting = releases.some((r) => r.state === "asked");

  async function run(key: string, call: () => Promise<{ ok: boolean; code?: string; error?: string }>) {
    setBusy(key);
    try {
      const res = await call();
      if (!res.ok && !ownLogin.handled(res)) push(depositSentence(t, res), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("instances.role.saveError"), "fail");
    } finally {
      setBusy("");
      await state.reloadDeposits();
    }
  }

  function fix(deposit: Sent) {
    if (deposit.state === "held") return null;
    if (deposit.state === "declined") {
      return (
        <Button
          label={t("keeper.askAgain")}
          labelKey="keeper.askAgain"
          glyph={<IconKey />}
          tone="neutral"
          onClick={() => void run(deposit.memberId, () => askKeeper(deposit.memberId))}
          disabled={busy !== ""}
          busy={busy === deposit.memberId}
        />
      );
    }
    // Sending again is right for every other deposit that is not current, one
    // in a state this build does not know included.
    return (
      <Button
        label={t("keeper.sendNow")}
        labelKey="keeper.sendNow"
        glyph={<IconUpload />}
        tone="neutral"
        onClick={() => void run(deposit.memberId, renewDeposits)}
        disabled={busy !== ""}
        busy={busy === deposit.memberId}
      />
    );
  }

  return (
    <InstanceWindow
      title={t("keeper.window.title")}
      hint={t("keeper.window.tip")}
      onClose={onClose}
      footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />}
    >
      <WindowSection title={t("keeper.own.title")} hueIndex={nextHue()}>
        {sent.length === 0 ? (
          <EmptyState nested glyph={<EmptyArt name="keys" />} title={t("keeper.own.none")} />
        ) : (
          <RecoveryCodes count={codes} onMade={() => void state.reloadDeposits()} />
        )}
        {codesNeeded && <p className="text-sm text-statusWarn">{t("keeper.codesUsedUp")}</p>}
        {sent.length > 0 && (
          <ul className={ENTRY_LIST}>
            {sent.map((d) => {
              const name = d.name || d.memberId;
              const help = d.singleCode ? "keeper.singleCode" : depositHelp(d.state);
              return (
                <li
                  key={d.memberId}
                  data-keeper={d.memberId}
                  className="flex flex-wrap items-center gap-x-3 gap-y-2"
                >
                  <div className="flex min-w-0 flex-[1_1_14rem] flex-col gap-0.5">
                    <span className="flex flex-wrap items-center gap-2 text-sm font-semibold text-stone-text">
                      <span className="min-w-0 wrap-anywhere">{name}</span>
                      <Badge tone={STATE_TONE[d.state] ?? "warn"}>{depositStateLabel(t, d.state)}</Badge>
                    </span>
                    <span className="text-xs text-stone-textMuted wrap-anywhere">
                      {t("keeper.sent").replace("{when}", () => relativeTime(t, unixOf(d.sentAt)))}
                      {help && ` · ${t(help).replaceAll("{peer}", () => name)}`}
                    </span>
                  </div>
                  <span className="ms-auto">{fix(d)}</span>
                </li>
              );
            })}
          </ul>
        )}
      </WindowSection>

      <WindowSection title={t("keeper.kept.title")} hueIndex={nextHue()}>
        {kept.length === 0 && !waiting && <EmptyState nested glyph={<EmptyArt name="keys" />} title={t("keeper.kept.none")} />}
        <div className={ENTRY_LIST}>
          <ReleaseRequests releases={releases} state={state} />
          <KeptDeposits kept={kept} state={state} />
        </div>
      </WindowSection>

      {ownLogin.dialog}
    </InstanceWindow>
  );
}
