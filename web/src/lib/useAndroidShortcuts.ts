import { useEffect, useState } from "react";
import { getAndroidStatus } from "./api";
import { useAndroid } from "./usePlatform";

let cached: Promise<string[]> | null = null;

/** useAndroidShortcuts is the folders of a phone's shared storage the folder
 *  window offers first, and none anywhere else. */
export function useAndroidShortcuts(): string[] {
  const android = useAndroid();
  const [folders, setFolders] = useState<string[]>([]);
  useEffect(() => {
    if (!android) return;
    cached ??= getAndroidStatus().then(
      (s) => s.shortcuts ?? [],
      () => {
        cached = null;
        return [];
      },
    );
    let alive = true;
    void cached.then((list) => alive && setFolders(list));
    return () => {
      alive = false;
    };
  }, [android]);
  return folders;
}
