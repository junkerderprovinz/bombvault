import { useCallback, useEffect, useState } from "react";
import { listRepairs, type DamagedPlace, type Repair } from "./api";

const RUNNING_POLL_MS = 3000;

export interface Repairs {
  repairs: Repair[];
  damaged: DamagedPlace[];
  reload: () => Promise<void>;
}

/** useRepairs reads the repairs and the places one can be started for, and
 *  keeps reading while one is at work. */
export function useRepairs(): Repairs {
  const [found, setFound] = useState<Omit<Repairs, "reload">>({ repairs: [], damaged: [] });
  const reload = useCallback(
    () =>
      listRepairs()
        .then((r) => {
          if (r.ok) setFound({ repairs: r.repairs ?? [], damaged: r.damaged ?? [] });
        })
        .catch(() => undefined),
    []
  );
  useEffect(() => void reload(), [reload]);

  const running = found.repairs.some((r) => r.running);
  useEffect(() => {
    if (!running) return;
    const timer = window.setInterval(() => void reload(), RUNNING_POLL_MS);
    return () => window.clearInterval(timer);
  }, [running, reload]);
  return { ...found, reload };
}

/** What a section's repair button opens: the repair it already has, or else
 *  the first of its places with damage. */
export function placeToRepair({ repairs, damaged }: Pick<Repairs, "repairs" | "damaged">, domain: string): DamagedPlace | undefined {
  const own = repairs.find((r) => r.domain === domain);
  if (own) return { domain, source: own.source, name: own.place };
  const places = damaged.filter((p) => p.domain === domain);
  return places.find((p) => p.source === "local") ?? places[0];
}
