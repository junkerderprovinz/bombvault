import { listOf, relayViaBadges } from "@glimstone/core";
import { relayCardText } from "@glimstone/core/relayCardTexts";
import { Badge } from "@glimstone/react/Badge";
import { Notice } from "@glimstone/react/Notice";
import { useState, type ReactNode } from "react";
import { Button } from "../../../components/Button";
import { ConfirmButton } from "../../../components/ConfirmButton";
import { IconConfirm, IconReject } from "../../../components/glyphs";
import { approveMember, refuseMember, type GroupMember, type GroupState, type WaitingMember } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { useToast } from "../../../lib/toast";
import { useIsDesktop } from "../../../lib/useMediaQuery";
import { useAbout, useSelfAbout } from "../../instances/about";
import { RemoveInstanceButton } from "../../instances/RemoveInstanceButton";
import { Card, SubCard } from "../shared";
import { InstanceBar, Rows, WaitRow } from "./parts";
import { STAGE_BADGE, type PairStage } from "./pairStage";
import { memberRoute } from "./routes";

/**
 * Who is in the group: the instances that wait for approval, those that did
 * not follow into the fortress, this instance with where it stands, the
 * others that are there and the ones that are away, each with the button
 * that takes it out.
 */
export function GroupCard({
  group,
  stage,
  joinedAgo,
  onGroup,
  onRefresh,
  hueIndex,
}: {
  group: GroupState;
  stage: PairStage;
  joinedAgo: number;
  onGroup: (g: GroupState) => void;
  onRefresh: () => void;
  hueIndex: number;
}) {
  const { t, lang } = useT();
  const { push } = useToast();
  const desktop = useIsDesktop();
  const self = useSelfAbout();
  const [busy, setBusy] = useState<string | null>(null);
  const waiting = group.waiting ?? [];
  const asks = waiting.filter((w) => !w.there);
  const there = waiting.filter((w) => w.there);
  const behind = group.behind ?? [];
  const badge = stage !== "unpaired" && stage !== "paired" ? STAGE_BADGE[stage] : null;

  async function decide(w: WaitingMember, approve: boolean) {
    setBusy(w.id);
    try {
      const res = await (approve ? approveMember(w.id) : refuseMember(w.id));
      if (res.ok) onGroup(res);
      else push(res.error ?? t("pairing.loadError"), "fail");
    } catch (err) {
      push(err instanceof Error ? err.message : t("pairing.loadError"), "fail");
    } finally {
      setBusy(null);
    }
  }

  const remove = (id: string, name: string) => (
    <RemoveInstanceButton inRow instance={{ memberId: id, name: name || id }} onRemoved={onRefresh} />
  );

  return (
    <Card title={t("instances.title")} hint={t("pairing.groupHint")} hueIndex={hueIndex}>
      <div data-testid="members" className="flex min-w-0 flex-col gap-4">
        {there.length > 0 && (
          <div role="status" data-testid="awaiting">
            <Notice tone="warn">{t("pairing.awaiting").replace("{names}", () => listOf(lang, there.map((w) => w.name || w.id)))}</Notice>
          </div>
        )}

        {asks.length > 0 && (
          <div data-testid="waiting">
            <SubCard title={t("pairing.pendingTitle")} hint={t("pairing.pendingTip")}>
              <Rows>
                {asks.map((w) => (
                  <InstanceBar
                    key={w.id}
                    name={w.name || w.id}
                    kind={w.kind ?? w.deployment}
                    note={[w.fingerprint && t("pairing.fingerprint").replace("{fingerprint}", () => w.fingerprint ?? ""), !w.online && t("pairing.offRelay")]
                      .filter(Boolean)
                      .join(" · ")}
                  >
                    <ConfirmButton
                      label={t("pairing.refuse")}
                      labelKey="pairing.refuse"
                      question={t("pairing.refuseAsk")}
                      glyph={<IconReject />}
                      tone="neutral"
                      glyphOnly={!desktop}
                      onConfirm={() => void decide(w, false)}
                      disabled={busy !== null}
                    />
                    <Button
                      label={t("pairing.approve")}
                      labelKey="pairing.approve"
                      glyph={<IconConfirm />}
                      glyphOnly={!desktop}
                      onClick={() => void decide(w, true)}
                      disabled={busy !== null}
                      busy={busy === w.id}
                    />
                  </InstanceBar>
                ))}
              </Rows>
            </SubCard>
          </div>
        )}

        {behind.length > 0 && (
          <div data-testid="behind">
            <SubCard title={t("pairing.behindTitle")} hint={t("pairing.behindTip")}>
              <Rows>
                {behind.map((m) => (
                  <InstanceBar key={m.id} name={m.name || m.id} kind={m.kind ?? m.deployment}>
                    {remove(m.id, m.name)}
                  </InstanceBar>
                ))}
              </Rows>
            </SubCard>
          </div>
        )}

        <div className="flex min-w-0 flex-col gap-3">
          <Rows>
            <InstanceBar
              name={group.name}
              kind={self?.kind}
              badges={<Badge>{t("instances.thisInstance")}</Badge>}
              state={
                badge && (
                  <span data-testid="pair-state" className="flex">
                    <Badge tone={badge.tone}>{t(badge.key)}</Badge>
                  </span>
                )
              }
            />
            {group.members.map((m) => (
              <MemberBar key={m.id} member={m}>
                {remove(m.id, m.name)}
              </MemberBar>
            ))}
            {group.away.map((m) => (
              <InstanceBar
                key={m.id}
                name={m.name || m.id}
                kind={m.kind ?? m.deployment}
                state={
                  <span data-new="pairing-inactive" className="flex">
                    <Badge>{t(group.settling ? "instances.checking" : "instances.notReachable")}</Badge>
                  </span>
                }
                note={m.lastSeen > 0 && !group.settling ? t("instances.lastSeen").replace("{time}", () => relativeTime(t, m.lastSeen)) : undefined}
              >
                {remove(m.id, m.name)}
              </InstanceBar>
            ))}
          </Rows>
          {stage === "new" ? (
            <WaitRow text={t("pairing.waitNext")} />
          ) : stage !== "paired" && stage !== "unpaired" ? (
            <WaitRow text={t("pairing.waitPhrase")} seconds={stage === "searching" ? joinedAgo : undefined} />
          ) : null}
        </div>
      </div>
    </Card>
  );
}

/** A member in reach, with the way its calls take after its name in the relay card's words. */
function MemberBar({ member, children }: { member: GroupMember; children: ReactNode }) {
  const { lang } = useT();
  const about = useAbout(member.id, member.kind !== "android");
  const [via] = relayViaBadges([memberRoute(member)], relayCardText(lang));
  return (
    <InstanceBar name={member.name || member.id} kind={member.kind ?? (about?.kind || member.deployment)} badges={<Badge tone={via.tone}>{via.word}</Badge>}>
      {children}
    </InstanceBar>
  );
}
