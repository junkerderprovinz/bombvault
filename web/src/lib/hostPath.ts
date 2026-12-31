/** hostPath is a folder as the person knows it on their machine: below the
 *  host mount on a server, and as the computer itself writes it in the
 *  desktop app, whose root is the whole computer, so a Windows drive reads
 *  C:\Users. */
export function hostPath(root: string, path: string): string {
  if (root !== "" && root !== "/") return `${root}/${path}`;
  const drive = /^([A-Za-z])(?:\/(.*))?$/.exec(path);
  if (drive) return `${drive[1]}:\\${(drive[2] ?? "").replaceAll("/", "\\")}`;
  return `/${path}`;
}

/** folderExample is a folder the way the desktop app's folder field takes it
 *  on the system the instance reports, and empty while that is unknown. */
export function folderExample(os: string): string {
  if (os === "") return "";
  if (/^windows/i.test(os)) return "C/Users/Name/Documents";
  if (/^(darwin|mac)/i.test(os)) return "Users/name/Documents";
  return "home/name/Documents";
}

/** programFolders are the two folders of a user's own where programs on the
 *  system keep their settings. */
export function programFolders(os: string): [string, string] {
  if (/^windows/i.test(os)) return ["AppData\\Roaming", "AppData\\Local"];
  if (/^(darwin|mac)/i.test(os)) return ["Library/Application Support", "Library/Preferences"];
  return [".config", ".local/share"];
}
