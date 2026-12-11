import { useCallback, useEffect, useState } from "react";

import { listStorageLocations, type StorageLocation } from "../../lib/api";
import { listDiskSets, listDisks, type Disk, type DiskSet } from "../../lib/disks";

export interface DiskData {
  disks: Disk[];
  sets: DiskSet[];
  locations: StorageLocation[];
}

/** useDiskData reads this computer's disks, its image sets and the storage
 *  locations they can go to, and reads them again on reload. refused is the
 *  reason the disk reader gave for listing no disks, such as "admins-only". */
export function useDiskData(): { data: DiskData | null; failed: boolean; refused: string; reload: () => void } {
  const [data, setData] = useState<DiskData | null>(null);
  const [failed, setFailed] = useState(false);
  const [refused, setRefused] = useState("");
  const reload = useCallback(() => {
    Promise.all([listDisks(), listDiskSets(), listStorageLocations()])
      .then(([d, s, l]) => {
        setData({ disks: d.disks ?? [], sets: s.sets ?? [], locations: l.locations ?? [] });
        setFailed(!d.ok || !s.ok);
        setRefused(d.ok ? "" : (d.reason ?? ""));
      })
      .catch(() => setFailed(true));
  }, []);
  useEffect(reload, [reload]);
  return { data, failed, refused, reload };
}

/** setDisks are the disks of a set that this computer still has. */
export function setDisks(set: DiskSet, disks: Disk[]): Disk[] {
  return set.disks.map((id) => disks.find((d) => d.id === id)).filter((d): d is Disk => !!d);
}
