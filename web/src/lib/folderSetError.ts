import type { OkEnvelope } from "./api";
import type { TranslationKey } from "./i18n";

const DESKTOP_KEYS: Record<string, TranslationKey> = {
  "set-path-invalid": "files.pathInvalidDesktop",
  "set-path-missing": "files.pathNotFoundDesktop",
  "set-inside-repo": "files.setInsideRepoDesktop",
  "location-not-on-drive": "files.notOnDriveDesktop",
  "location-network-share": "files.networkShareDesktop",
};

/** folderSetError is what a refused folder set shows. The desktop app speaks
 *  of a folder on this computer, a server keeps its own words. */
export function folderSetError(t: (key: TranslationKey) => string, res: OkEnvelope, desktop: boolean): string {
  const key = desktop && res.code ? DESKTOP_KEYS[res.code] : undefined;
  if (key) return t(key).replace("{browse}", () => t("folder.browseTitle"));
  return res.error ?? t("settings.error");
}
