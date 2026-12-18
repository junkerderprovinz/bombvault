import { useEffect, useState } from "react";
import { appCardView, memberName, type FortressApp, type FortressInstance, type FortressText } from "@glimstone/core";
import { FortressDoubtWindow } from "@glimstone/react/FortressAppCard";
import { Badge } from "../../../components/Badge";
import { Button } from "../../../components/Button";
import { IconEye } from "../../../components/glyphs";
import { IconTabApps } from "../../../components/navGlyphs";
import { getFortress, type FortressState } from "../../../lib/api";
import { useT } from "../../../lib/i18n";
import { relativeTime } from "../../../lib/reltime";
import { Facts, GlyphMark, InstanceCard, LogoMark } from "../../instances/InstanceCard";
import { fortressApps } from "./fortressModel";
import { useFortressText, useOpenMember } from "./FortressSection";

/** AppCard is another app of the fortress in the card the Instances tab draws
 *  for an instance: its logo, its state and where it runs, with Open along
 *  the foot as the Instances tab has it, and an Open on each row
 *  where it runs in more than one place. An instance another member claims as
 *  well asks before it opens. */
function AppCard({
  app,
  text,
  hueIndex,
  onOpen,
}: {
  app: FortressApp;
  text: FortressText;
  hueIndex: number;
  onOpen: (app: FortressApp, instance: FortressInstance) => void;
}) {
  const { lang } = useT();
  const view = appCardView(app, text, lang);
  const [asking, setAsking] = useState<FortressInstance | null>(null);
  const open = (instance: FortressInstance) => (instance.doubt ? setAsking(instance) : onOpen(app, instance));
  const presence = (p: string) => (p === "connected" ? text.connected : p === "checking" ? text.checking : text.away);
  return (
    <>
      <InstanceCard
        cardKey={`app-${app.id}`}
        name={app.name}
        kind="app"
        caption={view.eyebrow}
        mark={
          app.logo ? (
            <LogoMark src={app.logo} />
          ) : (
            <GlyphMark>
              <IconTabApps />
            </GlyphMark>
          )
        }
        badges={
          <>
            {view.doubt && (
              <Badge tone="warn" size="large" title={view.doubt.tip}>
                {view.doubt.label}
              </Badge>
            )}
            {view.needs && (
              <Badge tone="warn" size="large">
                {view.needs}
              </Badge>
            )}
            {view.relay && <Badge size="large">{text.viaRelay}</Badge>}
            <Badge tone={view.presence === "connected" ? "ok" : "neutral"} size="large">
              {presence(view.presence)}
            </Badge>
          </>
        }
        facts={<Facts items={view.facts} />}
        actions={
          <>
            {view.open && (
              <Button label={view.open.label} labelKey="instances.open" glyph={<IconEye />} tone="neutral" onClick={() => open(view.main)} />
            )}
          </>
        }
        index={hueIndex}
      >
        {view.rows.length > 0 && (
          <ul className="flex flex-col gap-2" data-app-rows>
            {view.rows.map(({ instance, sub, open: opens }) => (
              <li key={instance.id} className="flex items-center gap-3 rounded-control bg-stone-surface2 px-3 py-2">
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="text-sm font-medium text-stone-text wrap-anywhere">{instance.device}</span>
                  <span className="glim-num text-xs text-stone-textMuted">{sub}</span>
                </span>
                <Badge tone={instance.presence === "connected" ? "ok" : "neutral"}>{presence(instance.presence)}</Badge>
                {opens && (
                  <Button
                    label={text.open}
                    labelKey="instances.open"
                    glyph={<IconEye />}
                    tone="neutral"
                    title={memberName(text, app, instance)}
                    onClick={() => open(instance)}
                  />
                )}
              </li>
            ))}
          </ul>
        )}
      </InstanceCard>
      {asking && <FortressDoubtWindow app={app} instance={asking} text={text} onOpen={() => onOpen(app, asking)} onClose={() => setAsking(null)} />}
    </>
  );
}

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
  const { t } = useT();
  const text = useFortressText(false);
  const [onOpen, statusWindow] = useOpenMember(view, text);
  const apps = fortressApps(view.members, (unix) => relativeTime(t, unix));
  if (apps.length === 0) return null;
  return (
    <section aria-label={t("instances.fortressApps")} className="flex flex-col gap-3">
      <h2 className="text-sm font-semibold text-stone-textSub">{t("instances.fortressApps")}</h2>
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,36rem),1fr))] gap-4">
        {apps.map((app, i) => (
          <AppCard key={app.id} app={app} text={text} hueIndex={hueStart + i} onOpen={onOpen} />
        ))}
      </div>
      {statusWindow}
    </section>
  );
}
