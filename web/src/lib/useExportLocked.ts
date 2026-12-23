import { useEffect, useState } from "react";
import { getEncryption } from "./api";

/** Whether the password of the sign-in locks what the server exports, null until it has said so. */
export function useExportLocked(): boolean | null {
  const [locked, setLocked] = useState<boolean | null>(null);
  useEffect(() => {
    let alive = true;
    getEncryption()
      .then((res) => {
        if (alive && res.ok) setLocked(!!res.exportLocked);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);
  return locked;
}
