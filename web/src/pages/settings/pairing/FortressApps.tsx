import { useCallback, useEffect, useState } from "react";
import { FortressAppCard } from "@glimstone/react/FortressAppCard";
import type { FortressApp } from "@glimstone/core";
import { getFortress, openedAsPairedPhone, type FortressState } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { CardGrid } from "../../instances/InstanceCard";
import { fortressApps } from "./fortressModel";
import { OtherApps, useFortressText, useOpenMember } from "./FortressSection";

// Members come and go with the relay connection and the local network, which
// nothing pushes here.
const REFRESH_MS = 10_000;

export interface OtherAppsState {
  /** Whether the question who is there had an answer, a refusal included. */
  loaded: boolean;
  /** Missing while this instance is in no group with other apps. */
  view: FortressState | null;
  apps: FortressApp[];
  reload: () => void;
}

/** useOtherApps reads the other apps of the group for the Instances page. */
export function useOtherApps(): OtherAppsState {
  const { t } = useT();
  const [loaded, setLoaded] = useState(false);
  const [view, setView] = useState<FortressState | null>(null);

  const reload = useCallback(() => {
    getFortress()
      .then((f) => {
        if (f.ok) setView(f);
      })
      .catch(() => {})
      .finally(() => setLoaded(true));
  }, []);
  useEffect(() => {
    reload();
    const id = setInterval(reload, REFRESH_MS);
    return () => clearInterval(id);
  }, [reload]);

  const joined = view?.joined && !view.steppedOut ? view : null;
  return {
    loaded,
    view: joined,
    apps: joined ? fortressApps(joined.members, (unix) => relativeTime(t, unix), !openedAsPairedPhone()) : [],
    reload,
  };
}

/** FortressApps is the other apps of the group on the Instances page, under
 *  BombVault's own instances and in the same cards. */
export function FortressApps({ view, apps, hueStart, onChanged }: { view: FortressState; apps: FortressApp[]; hueStart: number; onChanged: () => void }) {
  const { lang } = useT();
  const text = useFortressText();
  const [onOpen, statusWindow] = useOpenMember(view, text);
  return (
    <>
      <OtherApps view={view} onChanged={onChanged}>
        {apps.length > 0
          ? (remove) => (
              <div data-new="instance-groups" className="col-span-full">
                <CardGrid headed title={text.showOthers} hint={text.about} hueIndex={hueStart}>
                  {apps.map((app, i) => (
                    <FortressAppCard
                      key={app.id}
                      app={app}
                      text={text}
                      lang={lang}
                      hueIndex={hueStart + i}
                      onOpen={onOpen}
                      onRemove={remove}
                      removeKey="fortress.remove"
                    />
                  ))}
                </CardGrid>
              </div>
            )
          : undefined}
      </OtherApps>
      {statusWindow}
    </>
  );
}
