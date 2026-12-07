/** hostPath is a folder as the person knows it on their machine: below the
 *  host mount on a server, and as the computer itself writes it in the
 *  desktop app, which has no mount, so a Windows drive reads C:\Users. */
export function hostPath(root: string, path: string): string {
  if (root !== "") return `${root}/${path}`;
  const drive = /^([A-Za-z])(?:\/(.*))?$/.exec(path);
  if (drive) return `${drive[1]}:\\${(drive[2] ?? "").replaceAll("/", "\\")}`;
  return `/${path}`;
}
