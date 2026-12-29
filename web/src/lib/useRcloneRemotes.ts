import { useCallback, useEffect, useState } from "react";
import { getRclone } from "./api";

/** RcloneRemote is a remote in BombVault's rclone.conf. While usedBy names
 *  something, the server refuses to delete it. */
export interface RcloneRemote {
  name: string;
  usedBy: string[];
}

/** useRcloneRemotes is the remotes in BombVault's rclone.conf. A failed read
 *  keeps the ones it had. */
export function useRcloneRemotes(): { remotes: RcloneRemote[]; refresh: () => void } {
  const [remotes, setRemotes] = useState<RcloneRemote[]>([]);

  const refresh = useCallback(() => {
    getRclone()
      .then((r) => {
        if (r.ok) setRemotes((r.remotes ?? []).map((name) => ({ name, usedBy: (r.usedBy?.[name] ?? []).map((u) => u.name) })));
      })
      .catch(() => undefined);
  }, []);

  useEffect(refresh, [refresh]);

  return { remotes, refresh };
}
