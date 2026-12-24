import { useEffect, useState } from "react";
import { FortressAppCard } from "@glimstone/react/FortressAppCard";
import { getFortress, type FortressState } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { CardGrid } from "../../instances/InstanceCard";
import { fortressApps } from "./fortressModel";
import { useFortressText, useOpenMember } from "./FortressSection";

/** FortressAppsSection is the other apps of the fortress on the Instances
 *  page, under BombVault's own instances, in the same cards and with Open. */
export function FortressAppsSection({ hueStart }: { hueStart: number }) {
  const [view, setView] = useState<FortressState | null>(null);
  useEffect(() => {
    let live = true;
    getFortress()
      .then((f) => {
        if (live && f.ok) setView(f);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, []);
  if (!view?.joined) return null;
  return <FortressApps view={view} hueStart={hueStart} />;
}

function FortressApps({ view, hueStart }: { view: FortressState; hueStart: number }) {
  const { t, lang } = useT();
  const text = useFortressText();
  const [onOpen, statusWindow] = useOpenMember(view, text);
  const apps = fortressApps(view.members, (unix) => relativeTime(t, unix));
  if (apps.length === 0) return null;
  return (
    <>
      <CardGrid title={t("instances.fortressApps")} hueIndex={hueStart}>
        {apps.map((app, i) => (
          <FortressAppCard key={app.id} app={app} text={text} lang={lang} hueIndex={hueStart + i} onOpen={onOpen} />
        ))}
      </CardGrid>
      {statusWindow}
    </>
  );
}
