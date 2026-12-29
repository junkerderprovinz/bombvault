import { useState } from "react";
import { useNavigate } from "react-router-dom";

import { leaveSharedRepo, type SharedMembership, type SharedMembershipState } from "../../lib/api";
import { useT, type TranslationKey } from "../../lib/i18n";
import { isolateLtr } from "../../lib/ltrFragments";
import { formatTs, relativeTime } from "../../lib/reltime";
import { useToast } from "../../lib/toast";
import { Badge, type BadgeTone } from "../../components/Badge";
import { Button } from "../../components/Button";
import { ConfirmButton } from "../../components/ConfirmButton";
import { IconInfo, IconSignOut } from "../../components/glyphs";
import { IconTabStorage } from "../../components/navGlyphs";
import { Rows, SettingRow } from "../../components/storage/rows";
import { GlyphMark, InstanceCard } from "./InstanceCard";
import { InstanceWindow } from "./InstanceWindow";
import { SpaceLine } from "./SharedUpkeepSection";

const STATE: Record<SharedMembershipState, { label: TranslationKey; tone: BadgeTone; note?: TranslationKey }> = {
  asked: { label: "shared.member.asked", tone: "warn", note: "shared.member.askedNote" },
  allowed: { label: "shared.member.allowed", tone: "neutral", note: "shared.member.allowedNote" },
  refused: { label: "shared.member.refused", tone: "neutral", note: "shared.member.refusedNote" },
  expired: { label: "shared.member.expired", tone: "neutral", note: "shared.member.expiredNote" },
  joined: { label: "shared.member.joined", tone: "ok" },
  removed: { label: "shared.member.removed", tone: "neutral", note: "shared.member.removedNote" },
};

/** SharedMembershipCard is a shared repository of the group this instance
 *  copies into or asked to join. Its owner prunes it by its own rules, so this
 *  side only reads who does and who else is in. */
export function SharedMembershipCard({
  membership: m,
  onChanged,
  index,
}: {
  membership: SharedMembership;
  onChanged: () => Promise<void>;
  index: number;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const state = STATE[m.state];
  const joined = m.state === "joined";

  return (
    <>
      <InstanceCard
        cardKey={`shared:${m.ownerId}`}
        data-new="shared-repo-member"
        name={m.ownerName}
        kind="shared"
        index={index}
        mark={
          <GlyphMark>
            <IconTabStorage />
          </GlyphMark>
        }
        badges={
          <Badge tone={state.tone} size="large">
            {t(state.label)}
          </Badge>
        }
        facts={[m.repo && isolateLtr(m.repo)]}
        problem={m.move && t("shared.member.moveHeld").replaceAll("{name}", () => m.move!.holder)}
        figures={
          joined
            ? [
                { value: String(m.together.length + 1), label: t("shared.members") },
                { value: m.lastCopyAt ? relativeTime(t, m.lastCopyAt) : t("shared.member.noCopy"), label: t("shared.member.lastCopy") },
              ]
            : undefined
        }
        actions={
          <span data-new-way="shared-membership-details" className="flex">
            <Button label={t("fleet.details")} labelKey="fleet.details" glyph={<IconInfo />} tone="neutral" onClick={() => setOpen(true)} />
          </span>
        }
      />
      {open && <SharedMembershipWindow membership={m} onChanged={onChanged} onClose={() => setOpen(false)} />}
    </>
  );
}

function SharedMembershipWindow({
  membership: m,
  onChanged,
  onClose,
}: {
  membership: SharedMembership;
  onChanged: () => Promise<void>;
  onClose: () => void;
}) {
  const { t } = useT();
  const { push } = useToast();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const named = (key: TranslationKey, name: string) => t(key).replaceAll("{name}", () => name);
  const state = STATE[m.state];
  const joined = m.state === "joined";
  const inside = joined || m.state === "asked" || m.state === "allowed";

  async function leave() {
    setBusy(true);
    try {
      const r = await leaveSharedRepo(m.ownerId);
      if (!r.ok) {
        push(r.error ?? t("settings.error"), "fail");
        return;
      }
      push(named("shared.member.left", m.ownerName), "success");
      await onChanged();
    } catch (e) {
      push(e instanceof Error ? e.message : t("settings.error"), "fail");
    } finally {
      setBusy(false);
    }
  }

  return (
    <InstanceWindow
      title={named("shared.offer.tile", m.ownerName)}
      hint={t("shared.member.hint")}
      onClose={onClose}
      footer={<Button label={t("common.done")} labelKey="common.done" tone="accent" onClick={onClose} />}
    >
      <div className="flex flex-col items-start gap-2">
        <Badge tone={state.tone}>{t(state.label)}</Badge>
        {state.note && <p className="text-xs text-stone-textSub">{named(state.note, m.ownerName)}</p>}
      </div>
      {m.move && (
        <div className="flex flex-col gap-1">
          <p className="text-sm text-statusWarn">{named("shared.member.moveHeld", m.move.holder)}</p>
          <p className="text-xs text-stone-textSub wrap-break-word">{m.move.reason}</p>
        </div>
      )}
      {joined && (
        <>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
            <p className="min-w-0 flex-[1_1_16rem] text-sm text-stone-text">{t("shared.member.switchOn")}</p>
            <Button
              label={t("shared.member.openStorage")}
              labelKey="shared.member.openStorage"
              glyph={<IconTabStorage />}
              tone="neutral"
              onClick={() => navigate("/storage")}
            />
          </div>
          <div data-new="shared-member-space">
            <SpaceLine t={t} space={m.space} />
          </div>
        </>
      )}
      <Rows>
        {m.repo && (
          <SettingRow label={t("receiver.server.address")}>
            <bdi dir="ltr" className="font-mono text-xs text-stone-text break-all text-start">
              {m.repo}
            </bdi>
          </SettingRow>
        )}
        {m.move?.repo && (
          <SettingRow label={t("shared.member.moveAddress")}>
            <bdi dir="ltr" className="font-mono text-xs text-stone-text break-all text-start">
              {m.move.repo}
            </bdi>
          </SettingRow>
        )}
        <SettingRow label={t("shared.member.prunes")}>
          <span className="text-sm text-stone-text text-end">{named("shared.member.prunesValue", m.ownerName)}</span>
        </SettingRow>
        {joined && (
          <SettingRow label={t("shared.member.window")} hint={named("shared.member.windowTip", m.ownerName)}>
            <span className="text-sm text-stone-text text-end">
              {m.nextWindow ? formatTs(m.nextWindow) : t("shared.member.windowUnknown")}
            </span>
          </SettingRow>
        )}
        {joined && (
          <SettingRow
            label={t("shared.member.lastCopy")}
            note={m.deferredAt ? <span className="text-statusWarn">{named("shared.member.copyWaited", m.ownerName)}</span> : undefined}
          >
            <span className="text-sm text-stone-text text-end">
              {m.lastCopyAt ? relativeTime(t, m.lastCopyAt) : t("shared.member.noCopy")}
            </span>
          </SettingRow>
        )}
        <SettingRow label={t("shared.member.together")}>
          <span className="text-sm text-stone-text text-end wrap-anywhere">
            {m.together.length > 0 ? m.together.map((o) => o.name).join(", ") : t("shared.member.alone")}
          </span>
        </SettingRow>
      </Rows>
      {inside && (
        <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-2">
          <p className="me-auto min-w-0 flex-[1_1_16rem] text-xs text-stone-textMuted">{t("shared.member.readable")}</p>
          <ConfirmButton
            label={t("shared.member.leave")}
            labelKey="shared.member.leave"
            glyph={<IconSignOut />}
            tone="neutral"
            question={t("shared.member.leaveAsk")}
            warning={named("shared.member.leaveWarn", m.ownerName)}
            onConfirm={() => void leave()}
            disabled={busy}
            busy={busy}
          />
        </div>
      )}
    </InstanceWindow>
  );
}
