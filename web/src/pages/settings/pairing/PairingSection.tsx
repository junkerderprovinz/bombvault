// PairingSection is the Pairing page of Settings, where instances, phones and
// the other apps of the family come together under twelve words.
// ZFS servers and nodes join no group, so they are added on the Instances page.
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { storedShowOthers, storeShowOthers } from "@glimstone/core";
import { getFortress, getGroup, openedAsPairedPhone, type FortressState, type GroupState } from "../../../lib/api";
import type { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { fortressApps } from "./fortressModel";
import { FortressSection, OtherAppsRow, type GiveBack } from "./FortressSection";
import { GroupCard } from "./GroupCard";
import { PairingSteps } from "./PairingSteps";
import { RelayCard } from "./RelayCard";
import { ThisInstanceCard, useJoinedAgo } from "./ThisInstanceCard";
import { pairStage } from "./pairStage";

type T = ReturnType<typeof useT>["t"];

// How often the page asks again who is reachable. Members come and go with the
// relay connection and the local network, which nothing pushes here.
const REFRESH_MS = 10_000;

/** take reserves n rainbow positions in a row, for the other apps' cards and
 *  their permissions, and returns the first. */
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
  const appsInReach = view.joined && !view.steppedOut;
  const [showOthers, setOthers] = useState(storedShowOthers);
  const setShowOthers = (on: boolean) => {
    storeShowOthers(on);
    setOthers(on);
  };
  // With other apps in the group nobody waits for a first member, so the
  // card has nothing to suggest and no line counts the seconds.
  const found = pairStage(group, joinedAgo);
  const stage = apps.length > 0 && (found === "new" || found === "searching" || found === "alone") ? "paired" : found;
  return (
    <>
      <ThisInstanceCard
        group={group}
        view={view}
        stage={stage}
        onGroup={onGroup}
        onRefresh={onRefresh}
        nameRow={nameRow(view.defaultDevice)}
        t={t}
        hueIndex={nextHue()}
      />
      <GroupCard
        group={group}
        stage={stage}
        joinedAgo={joinedAgo}
        otherApps={appsInReach && apps.length > 0 && <OtherAppsRow apps={apps} on={showOthers} onChange={setShowOthers} />}
        onGroup={onGroup}
        onRefresh={onRefresh}
        hueIndex={nextHue()}
      />
      <RelayCard group={group} onGroup={onGroup} onRefresh={onRefresh} hueIndex={nextHue()} />
      {appsInReach && (apps.length > 0 || view.removed.length > 0) && (
        <FortressSection
          view={view}
          apps={apps}
          group={group}
          giveBack={giveBack}
          showOthers={showOthers && apps.length > 0}
          hueStart={take(nextHue, apps.length + 1)}
          onChanged={onRefresh}
        />
      )}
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
