import { useState, type ReactNode } from "react";
import { componentText, type ConnectionState, type TileMark } from "@glimstone/core";
import { Badge as GlimBadge } from "@glimstone/react/Badge";
import { ConnectionRow, type ConnectionTest } from "@glimstone/react/ConnectionRow";
import { Meter } from "@glimstone/react/Meter";
import { Link, useNavigate } from "react-router-dom";
import { EmptyState } from "@glimstone/react/EmptyState";

import { checkStorageLocation, type LocationState, type StorageLocation } from "../../lib/api";
import { isErrorCode } from "../../lib/errorCode";
import { useT, type TranslationKey } from "../../lib/i18n";
import { relativeTime } from "../../lib/reltime";
import { amountText, fillOf, locationRoute, shownWhere, spaceOf } from "../../lib/storageLocations";
import { useDesktopApp } from "../../lib/usePlatform";
import type { StorageLocationList } from "../../lib/useStorageLocations";
import { CardFoot } from "../../pages/settings/shared";
import { Button } from "../Button";
import { ProviderMark, storageEntry } from "../destinations/providers";
import { IconForward } from "../glyphs";
import { InfoBubble } from "../InfoBubble";
import { IconCloud, IconLocal } from "../navGlyphs";
import { fillTip, forecastText } from "./Vessel";
import { EmptyArt } from "../emptyArt";

/** Every row as tall as one with its space meter, so the tiles line up. */
export const LOCATION_ROWS = "glim-connection-list";

/** The tile a location wears: its provider's mark on the brand's colour, or
 *  a glyph on the accent for a folder on this host and an address typed in. */
function locationMark(location: StorageLocation): TileMark | ReactNode {
  const brand = storageEntry(location.provider)?.mark;
  if (brand) return brand;
  if (location.provider) return <ProviderMark id={location.provider} />;
  return location.kind === "local" ? <IconLocal /> : <IconCloud />;
}

type T = ReturnType<typeof useT>["t"];

/** The row's badge for a check: a refused sign-in and a full location get
 *  words of their own, the rest the row's own. */
function stateBadge(t: T, state: LocationState | undefined): { state?: ConnectionState; label?: string } {
  switch (state?.state) {
    case undefined:
    case "unknown":
      return { state: "unchecked" };
    case "ok":
      return { state: "ok" };
    case "full":
      return { state: "warn", label: t("storage.state.full") };
    case "auth":
      return { state: "fail", label: t("storage.state.signIn") };
    default:
      return { state: "fail" };
  }
}

/** Why a check failed, in the words of its error code where there is one. */
function stateReason(t: T, state: LocationState): string | undefined {
  if (state.state === "ok" || state.state === "unknown") return undefined;
  if (isErrorCode(state.code)) return t(`errorCode.${state.code}.what` as TranslationKey);
  return state.reason;
}

/** useLocationCheck checks a location by hand and holds the newer of that
 *  answer and the one the list brought. */
function useLocationCheck(location: StorageLocation) {
  const { t } = useT();
  const [checked, setChecked] = useState<LocationState | null>(null);
  const [running, setRunning] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const listed = location.state;
  const state = checked && (!listed || checked.at >= listed.at) ? checked : listed;

  async function run() {
    setRunning(true);
    setFailed(null);
    try {
      const r = await checkStorageLocation(location.id);
      if (r.ok && r.state) setChecked(r.state);
      else setFailed(r.error || t("offsite.testFailed"));
    } catch (e) {
      setFailed(e instanceof Error && e.message ? e.message : t("offsite.testFailed"));
    }
    setRunning(false);
  }

  const face: ConnectionTest = { busy: running, tone: failed ? "danger" : undefined, title: failed ?? undefined };
  return { state, face, run };
}

/** LocationRow is one storage location as a connection row: how its last
 *  check went as a badge, the address it lies at and how full it is. The
 *  whole row opens the location's page, as does Open. `note` stands in for
 *  the sections that use it. */
export function LocationRow({ location, note }: { location: StorageLocation; note?: string }) {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const where = shownWhere(location.where, location.backend, useDesktopApp());
  const folder = location.object === "path";
  // Only a backend that opens several connections at once has the setting.
  const network = location.connections !== undefined;
  const route = locationRoute(location.id);
  const fill = fillOf(location.capacity);
  const soon = location.enabled && fill.state === "measured" && fill.warn;
  const space = spaceOf(location.capacity);
  const amount = amountText(t, location.capacity);
  const tip = <InfoBubble tip={fillTip(t, fill)} />;
  const check = useLocationCheck(location);
  // A switched-off location is checked by hand only, so it shows no state
  // until somebody did.
  const badge = location.enabled || check.state ? stateBadge(t, check.state) : {};
  const state = check.state;
  const checked = state && [stateReason(t, state), t("storage.state.checked").replace("{when}", () => relativeTime(t, state.at))];
  return (
    <li data-new-way={folder ? "location folder" : network ? "location network" : "location"} className="glim-row-linked">
      {/* Stretched over the row below it, so the whole row opens the location
          while a screen reader hears one named link. */}
      <Link to={route} className="glim-row-link">
        {location.name}
      </Link>
      <ConnectionRow
        name={location.name}
        title={location.name}
        mark={locationMark(location)}
        state={badge.state}
        stateLabel={badge.label}
        stateText={componentText(lang).connectionRow}
        badges={
          <>
            {location.protection.immutable && (
              <GlimBadge tone="ok" size="small">
                {t("storage.protected")}
              </GlimBadge>
            )}
            {!location.enabled && (
              <GlimBadge tone="neutral" size="small">
                {t("storage.off")}
              </GlimBadge>
            )}
            {soon && (
              <GlimBadge tone="warn" size="small">
                {forecastText(t, fill.weeks)}
              </GlimBadge>
            )}
          </>
        }
        actions={[{ id: "open", label: t("instances.open"), labelKey: "instances.open", glyph: <IconForward />, onClick: () => navigate(route) }]}
        test={check.face}
        onTest={() => void check.run()}
        text={{ test: t("offsite.test"), edit: t("common.edit"), remove: t("offsite.targets.remove") }}
        labelKeys={{ test: "offsite.test" }}
      >
        <p dir="ltr" title={where} className="glim-connection-status text-start">
          {where}
        </p>
        {note && <p className="glim-connection-status">{note}</p>}
        {checked && <p className="glim-connection-status">{checked.filter(Boolean).join(" · ")}</p>}
        {location.enabled &&
          (space ? (
            <span className="flex w-full items-end gap-1.5">
              <Meter space={space} text={componentText(lang).spaceMeter} label={`${location.name}: ${amount}`} />
              {tip}
            </span>
          ) : (
            <span className="flex items-center gap-1.5 text-meta tabular-nums">
              {[amount, t("storage.vessel.unknown")].filter(Boolean).join(" · ")}
              {tip}
            </span>
          ))}
      </ConnectionRow>
    </li>
  );
}

/** LocationList lists the storage locations, each row opening its page. */
export function LocationList({ list }: { list: StorageLocationList }) {
  const { t } = useT();
  const { locations, loaded, failed, retry } = list;
  if (failed && !loaded) {
    // A list that never arrived says nothing about what is stored where, so
    // it must not look like an empty one.
    return (
      <div className="flex flex-col gap-2">
        <p className="text-sm text-statusWarn">{t("storage.loadFailed")}</p>
        <CardFoot>
          <Button label={t("anomaly.retry")} labelKey="anomaly.retry" onClick={retry} />
        </CardFoot>
      </div>
    );
  }
  if (!loaded) return <p className="text-sm text-stone-textSub">{t("dashboard.checking")}</p>;
  if (locations.length === 0) return <EmptyState nested glyph={<EmptyArt name="shelf" />} title={t("storage.empty")} />;
  return (
    <ul className={LOCATION_ROWS}>
      {locations.map((location) => (
        <LocationRow key={location.id} location={location} />
      ))}
    </ul>
  );
}
