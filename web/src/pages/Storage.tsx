// The Storage locations page: every place backups are kept, each with how full
// it is, which section is backed up to which of them, and what applies to the
// copies to all of them.
import { AppImageCard } from "../components/AppImageCard";
import { PageTitle } from "../components/PageTitle";
import { LocationCards } from "../components/storage/LocationCards";
import { RansomwareGuide } from "../components/storage/RansomwareGuide";
import { StreamingCard } from "../components/storage/StreamingCard";
import { useT } from "../lib/i18n";
import { useOffsiteKeptOff } from "../lib/offsiteChoice";
import { PAGE_SHELL_RESPONSIVE } from "../lib/pageShell";
import { useDesktopApp, useSandboxed } from "../lib/usePlatform";
import { useStorageLocations } from "../lib/useStorageLocations";
import { hueCounter } from "./settings/shared";

export function StoragePage() {
  const { t } = useT();
  const list = useStorageLocations();
  // Streaming only slows off-site copies, so it waits until it is clear there
  // can be some.
  const keptOff = useOffsiteKeptOff();
  const desktop = useDesktopApp();
  const sandboxed = useSandboxed();
  const nextHue = hueCounter();

  return (
    <div className={PAGE_SHELL_RESPONSIVE}>
      <PageTitle>{t("storage.title")}</PageTitle>
      {desktop &&
        (sandboxed ? (
          <AppImageCard dismissKey="flatpak-vault" title={t("ransom.title")} hueIndex={nextHue()}>
            {t("flatpak.vault")}
          </AppImageCard>
        ) : (
          <RansomwareGuide hueIndex={nextHue()} />
        ))}
      <LocationCards list={list} nextHue={nextHue} newId="storage-list" />
      {keptOff === false && <StreamingCard hueIndex={nextHue()} />}
    </div>
  );
}
