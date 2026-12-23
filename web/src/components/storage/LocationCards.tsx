import { useEffect, useState } from "react";
import { useT } from "../../lib/i18n";
import { isPlacementDomain } from "../../lib/placement";
import { subscribePlacement } from "../../lib/placementEvents";
import { flowDomains } from "../../lib/storageFlow";
import type { NavPin } from "../../lib/navPins";
import { subscribeOffsiteTargets } from "../../lib/useOffsiteTargets";
import { useOwnChoices } from "../../lib/useOwnChoices";
import { usePlacementDefaults } from "../../lib/usePlacementDefaults";
import { storageLocationsChanged, type StorageLocationList } from "../../lib/useStorageLocations";
import { Card } from "../../pages/settings/shared";
import { PinRow } from "../../pages/settings/SidebarTile";
import { SignInsCard } from "../../pages/settings/SignInsCard";
import { useGroupOffers } from "../destinations/useGroupOffers";
import { AddLocationWindow, type AddGroup } from "./AddLocationWindow";
import { AddTiles } from "./AddTiles";
import { FlowCard } from "./FlowCard";
import { LocationList } from "./LocationList";

/**
 * LocationCards are the ways to add a storage location, the storage locations as
 * a list, and under them which section is backed up to which of them. The
 * Storage locations page and its settings page both show them, each reading
 * the list the way it hears of finished runs.
 */
export function LocationCards({
  list,
  nextHue,
  newId,
  flowNewId,
  pin,
  signIns = false,
}: {
  list: StorageLocationList;
  nextHue: () => number;
  newId: string;
  flowNewId?: string;
  /** Puts the sidebar switch of the page under the list, as the settings page does. */
  pin?: NavPin;
  /** Shows the saved sign-ins under the list, as the settings page does. */
  signIns?: boolean;
}) {
  const { t } = useT();
  const { locations } = list;
  const defaults = usePlacementDefaults();
  const sections = flowDomains(locations);
  const own = useOwnChoices(sections.filter(isPlacementDomain), defaults.rows);
  const [adding, setAdding] = useState<AddGroup | null>(null);
  const fromGroup = useGroupOffers({ onPick: () => undefined, onAsked: () => undefined }).items.length > 0;

  // A location is one view of the targets and defaults the cards write.
  useEffect(() => {
    const offs = [subscribeOffsiteTargets(storageLocationsChanged), subscribePlacement(storageLocationsChanged)];
    return () => offs.forEach((off) => off());
  }, []);

  return (
    <>
      <Card title={t("storage.add.title")} hueIndex={nextHue()}>
        <AddTiles fromGroup={fromGroup} onAdd={setAdding} />
      </Card>
      <Card title={t("storage.title")} hint={t("storage.listHint")} hueIndex={nextHue()} newId={newId}>
        <LocationList list={list} />
        {pin && <PinRow pin={pin} />}
      </Card>
      {signIns && <SignInsCard hueIndex={nextHue()} />}
      {sections.length > 0 && <FlowCard locations={locations} defaults={defaults} own={own} hueIndex={nextHue()} newId={flowNewId} />}
      {adding && <AddLocationWindow domains={sections} defaults={defaults.rows} group={adding} onClose={() => setAdding(null)} />}
    </>
  );
}
