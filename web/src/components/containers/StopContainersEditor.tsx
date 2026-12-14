import { setStopContainers } from "../../lib/api";
import type { Container } from "../../lib/api";
import { useT } from "../../lib/i18n";
import { ContainerPicker } from "./ContainerPicker";

type T = ReturnType<typeof useT>["t"];

// StopContainersEditor picks the other containers to stop during this
// container's backup, a database for instance. The caller controls `open`.
// The choices come from the installed containers.
export function StopContainersEditor({
  name,
  initial,
  installedContainers,
  open,
  t,
}: {
  name: string;
  initial: string[];
  /** Every installed container, as the page already fetched it for its rows. */
  installedContainers: Container[];
  open: boolean;
  t: T;
}) {
  if (!open) return null;
  // A container cannot stop itself, and BombVault's own container is never
  // offered.
  const candidates = installedContainers.filter((c) => c.name !== name && !c.self);
  // A list saved by an older version can still hold BombVault's own container,
  // which the server refuses, so saving leaves it out.
  const ownNames = new Set(installedContainers.filter((c) => c.self).map((c) => c.name));
  // A backup or an import passes over a name no container has.
  const installedNames = new Set(installedContainers.map((c) => c.name));
  return (
    <div className="rounded-card bg-stone-ground p-3">
      <ContainerPicker
        initial={initial}
        candidates={candidates}
        title={t("stophook.title")}
        emptyText={t("stophook.noCandidates")}
        missingText={t("containers.notInstalled")}
        isMissing={(n) => !installedNames.has(n)}
        save={(names) => setStopContainers(name, names.filter((n) => !ownNames.has(n)))}
        t={t}
      />
    </div>
  );
}
