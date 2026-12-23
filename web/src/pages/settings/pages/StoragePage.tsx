import { LocationCards } from "../../../components/storage/LocationCards";
import { useDesktopApp } from "../../../lib/usePlatform";
import { useStorageLocationsOnDemand } from "../../../lib/useStorageLocations";
import { ReposCard } from "../ReposCard";
import { OffsiteCards } from "../sections/OffsiteCards";
import { RetentionCard } from "../sections/RetentionCard";
import { hueCounter } from "../shared";

export function StoragePage() {
  const list = useStorageLocationsOnDemand();
  const nextHue = hueCounter();
  // The desktop app's sidebar always holds Storage locations.
  const desktopApp = useDesktopApp();

  return (
    <>
      <LocationCards
        list={list}
        nextHue={nextHue}
        newId="settings-storage-list"
        flowNewId="settings-storage-flow"
        pin={desktopApp ? undefined : "storage"}
        signIns
      />

      <ReposCard hueIndex={nextHue()} />

      <RetentionCard hueIndex={nextHue()} />
      <OffsiteCards nextHue={nextHue} />
    </>
  );
}
