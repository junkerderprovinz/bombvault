// PairingSection is the Pairing page of Settings, where instances, phones and
// the other apps of the family come together under twelve words. Three cards
// explain it, the card of the phrase follows, then the group with whoever
// waits to be let in, this instance's name, the relay, which is set up once,
// and last the fortress that takes the group along to the other apps.
// ZFS servers and nodes join no group, so they are added on the Instances page.
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { InfoBubble } from "../../../components/InfoBubble";
import { getFortress, getGroup, openedAsPairedPhone, type FortressState, type GroupState } from "../../../lib/api";
import type { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { Card } from "../shared";
import { fortressApps } from "./fortressModel";
import { FortressSection, type GiveBack } from "./FortressSection";
import { GroupCard } from "./GroupCard";
import { PairingSteps } from "./PairingSteps";
import { PhraseCard, useJoinedAgo } from "./PhraseCard";
import { RelayCard } from "./RelayCard";
import { pairStage } from "./pairStage";

type T = ReturnType<typeof useT>["t"];

// How often the page asks again who is reachable. Members come and go with the
// relay connection and the local network, which nothing pushes here.
const REFRESH_MS = 10_000;

/** take reserves n rainbow positions in a row, for the fortress's cards, its
 *  switch and its permissions, and returns the first. */
function take(nextHue: () => number, n: number): number {
  const first = nextHue();
  for (let i = 1; i < n; i++) nextHue();
  return first;
}

function Cards({
  group,
  view,
  onGroup,
  onRefresh,
  nameRow,
  giveBack,
  t,
  nextHue,
}: {
  group: GroupState;
  view: FortressState;
  onGroup: (g: GroupState) => void;
  onRefresh: () => void;
  nameRow: (defaultName: string) => ReactNode;
  giveBack?: GiveBack;
  t: T;
  nextHue: () => number;
}) {
  const joinedAgo = useJoinedAgo(group);
  const apps = view.joined ? fortressApps(view.members, (unix) => relativeTime(t, unix), !openedAsPairedPhone()) : [];
  // With other apps in the fortress nobody waits for a first member, so the
  // card has nothing to suggest and no line counts the seconds.
  const found = pairStage(group, joinedAgo);
  const stage = apps.length > 0 && (found === "new" || found === "searching" || found === "alone") ? "paired" : found;
  return (
    <>
      <PhraseCard
        group={group}
        view={view}
        stage={stage}
        onGroup={onGroup}
        onRefresh={onRefresh}
        t={t}
        hueIndex={nextHue()}
      />
      <GroupCard group={group} stage={stage} joinedAgo={joinedAgo} onGroup={onGroup} onRefresh={onRefresh} hueIndex={nextHue()} />
      <Card title={t("instances.thisInstance")} hueIndex={nextHue()}>
        <div className="flex flex-col gap-4">
          {nameRow(view.defaultDevice)}
          {group.fingerprint && (
            <p className="flex items-center justify-end gap-1.5 text-sm text-stone-textMuted">
              <span dir="ltr">{t("pairing.ownKey").replace("{fingerprint}", () => group.fingerprint ?? "")}</span>
              <InfoBubble tip={t("pairing.ownKeyTip")} />
            </p>
          )}
        </div>
      </Card>
      <RelayCard group={group} onGroup={onGroup} onRefresh={onRefresh} hueIndex={nextHue()} />
      <FortressSection view={view} apps={apps} group={group} giveBack={giveBack} hueStart={take(nextHue, apps.length + 2)} onChanged={onRefresh} />
    </>
  );
}

export function PairingSection({
  t,
  nextHue,
  nameRow,
  giveBack,
}: {
  t: T;
  nextHue: () => number;
  /** Draws the row that names this instance, with the name it goes by without one. */
  nameRow: (defaultName: string) => ReactNode;
  giveBack?: GiveBack;
}) {
  const [group, setGroup] = useState<GroupState | null>(null);
  const [view, setView] = useState<FortressState | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    Promise.all([getGroup(), getFortress()])
      .then(([g, f]) => {
        if (g.ok && f.ok) {
          setGroup(g);
          setView(f);
          setError(null);
        } else {
          setError((g.ok ? f.error : g.error) ?? t("pairing.loadError"));
        }
      })
      .catch((err) => setError(err instanceof Error ? err.message : t("pairing.loadError")));
  }, [t]);

  useEffect(() => {
    load();
    const id = setInterval(load, REFRESH_MS);
    return () => clearInterval(id);
  }, [load]);

  const hues: [number, number, number] = [nextHue(), nextHue(), nextHue()];

  return (
    <>
      <PairingSteps t={t} hues={hues} />
      {error && <p className="text-sm text-statusFail wrap-break-word">{error}</p>}
      {group && view && (
        <Cards
          group={group}
          view={view}
          onGroup={setGroup}
          onRefresh={load}
          nameRow={nameRow}
          giveBack={giveBack}
          t={t}
          nextHue={nextHue}
        />
      )}
    </>
  );
}
