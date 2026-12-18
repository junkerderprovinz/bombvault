import { listOf } from "@glimstone/core";
import { Notice } from "@glimstone/react/Notice";
import { useState, type ReactNode } from "react";
import { Badge } from "../../../components/Badge";
import { Button } from "../../../components/Button";
import { IconConfirm, IconPhone, IconReject, IconServer } from "../../../components/glyphs";
import { approveMember, refuseMember, type GroupState, type WaitingMember } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { RemoveInstanceButton } from "../../instances/RemoveInstanceButton";
import { Card, SubCard } from "../shared";
import { Mark, Row, Rows, WaitRow } from "./parts";
import { STAGE_BADGE, type PairStage } from "./pairStage";

const glyphOf = (kind: string | undefined) => (kind === "android" ? <IconPhone /> : <IconServer />);

/** Paired is a state and nothing to press, so it is a dot and a word. */
function Approved({ label }: { label: string }) {
  return (
    <span className="inline-flex items-center gap-2 whitespace-nowrap text-sm text-stone-textSub">
      <i aria-hidden="true" className="h-[7px] w-[7px] flex-none rounded-full bg-statusOkSolid" />
      {label}
    </span>
  );
}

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
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const waiting = group.waiting ?? [];
  const asks = waiting.filter((w) => !w.there);
  const there = waiting.filter((w) => w.there);
  const behind = group.behind ?? [];
  const badge = stage !== "unpaired" && stage !== "paired" ? STAGE_BADGE[stage] : null;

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

  const remove = (id: string, name: string): ReactNode => <RemoveInstanceButton instance={{ memberId: id, name: name || id }} onRemoved={onRefresh} />;
  const kind = (k: string | undefined) => (k === "android" ? <Mark>{t("instances.kindApp")}</Mark> : <Mark>{t("nodes.kindServer")}</Mark>);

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
                  <Row
                    key={w.id}
                    glyph={glyphOf(w.kind)}
                    name={w.name || w.id}
                    note={[w.fingerprint && t("pairing.fingerprint").replace("{fingerprint}", () => w.fingerprint ?? ""), !w.online && t("pairing.offRelay")]
                      .filter(Boolean)
                      .join(" ") || undefined}
                  >
                    <Button
                      label={t("pairing.refuse")}
                      labelKey="pairing.refuse"
                      glyph={<IconReject />}
                      tone="neutral"
                      onClick={() => void decide(w, false)}
                      disabled={busy !== null}
                    />
                    <Button
                      label={t("pairing.approve")}
                      labelKey="pairing.approve"
                      glyph={<IconConfirm />}
                      tone="accent"
                      onClick={() => void decide(w, true)}
                      disabled={busy !== null}
                      busy={busy === w.id}
                    />
                  </Row>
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
                  <Row key={m.id} glyph={glyphOf(m.kind)} name={m.name || m.id}>
                    {kind(m.kind)}
                    {remove(m.id, m.name)}
                  </Row>
                ))}
              </Rows>
            </SubCard>
          </div>
        )}

        <div className="flex min-w-0 flex-col gap-2">
          <Rows>
            <Row glyph={<IconServer />} name={group.name}>
              <Mark>{t("instances.thisInstance")}</Mark>
              {stage === "paired" && <Approved label={t("pairing.paired")} />}
              {badge && (
                <span data-testid="pair-state" className="flex">
                  <Badge tone={badge.tone}>{t(badge.key)}</Badge>
                </span>
              )}
            </Row>
            {group.members.map((m) => (
              <Row key={m.id} glyph={glyphOf(m.kind)} name={m.name || m.id}>
                {kind(m.kind)}
                <Approved label={t("instances.connected")} />
                {remove(m.id, m.name)}
              </Row>
            ))}
            {group.away.map((m) => (
              <Row
                key={m.id}
                glyph={glyphOf(m.kind)}
                name={m.name || m.id}
                note={m.lastSeen > 0 && !group.settling ? t("instances.lastSeen").replace("{time}", () => relativeTime(t, m.lastSeen)) : undefined}
              >
                {kind(m.kind)}
                <span data-new="pairing-inactive" className="flex">
                  <Badge tone="neutral">{t(group.settling ? "instances.checking" : "instances.inactive")}</Badge>
                </span>
                {remove(m.id, m.name)}
              </Row>
            ))}
          </Rows>
          {stage === "new" ? (
            <WaitRow text={t("pairing.waitNext")} />
          ) : stage !== "paired" && stage !== "unpaired" ? (
            <WaitRow text={t("pairing.waitPhrase")} seconds={stage === "searching" ? joinedAgo : undefined} />
          ) : null}
        </div>
        {error && <p className="text-caption text-statusFail">{error}</p>}
      </div>
    </Card>
  );
}
