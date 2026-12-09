import type { OkEnvelope } from "./api";
import type { TranslationKey } from "./i18n";
import { isolateLtr } from "./ltrFragments";

const DESKTOP_KEYS: Record<string, TranslationKey> = {
  "set-path-invalid": "files.pathInvalidDesktop",
  "set-path-missing": "files.pathNotFoundDesktop",
  "set-inside-repo": "files.setInsideRepoDesktop",
  "location-not-on-drive": "files.notOnDriveDesktop",
  "location-network-share": "files.networkShareDesktop",
};

/** folderSetError is what a refused folder set shows. The desktop app speaks
 *  of a folder on this computer, a server keeps its own words. A full path
 *  comes back with the path to enter instead, as a repository's does. */
export function folderSetError(t: (key: TranslationKey) => string, res: OkEnvelope & { suggest?: string }, desktop: boolean): string {
  const suggest = res.suggest;
  if (res.code === "set-path-invalid" && suggest) {
    return t(desktop ? "files.pathAbsoluteToDesktop" : "files.pathAbsoluteTo")
      .replace("{path}", () => isolateLtr(suggest))
      .replace("{browse}", () => t("folder.browseTitle"));
  }
  const key = desktop && res.code ? DESKTOP_KEYS[res.code] : undefined;
  if (key) return t(key).replace("{browse}", () => t("folder.browseTitle"));
  return res.error ?? t("settings.error");
}
