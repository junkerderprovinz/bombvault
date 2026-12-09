import type { OkEnvelope } from "./api";
import type { TranslationKey } from "./i18n";
import { isolateLtr } from "./ltrFragments";
import { setNameFor } from "./setName";

const DESKTOP_KEYS: Record<string, TranslationKey> = {
  "set-path-invalid": "files.pathInvalidDesktop",
  "set-path-missing": "files.pathNotFoundDesktop",
  "set-inside-repo": "files.setInsideRepoDesktop",
  "location-not-on-drive": "files.notOnDriveDesktop",
  "location-network-share": "files.networkShareDesktop",
};

// The refusals every build words in the page's language.
const KEYS: Record<string, TranslationKey> = {
  "no-location": "apiError.noLocation",
};

/** folderSetError is what a refused folder set shows. The desktop app speaks
 *  of a folder on this computer, a server keeps its own words. A full path
 *  comes back with the path to enter instead, as a repository's does, and a
 *  name a set cannot carry with one made from `name`. */
export function folderSetError(
  t: (key: TranslationKey) => string,
  res: OkEnvelope & { suggest?: string },
  desktop: boolean,
  name = ""
): string {
  if (res.code === "set-name-invalid") {
    const fit = setNameFor(name);
    return fit ? t("files.nameInvalidTry").replace("{name}", () => isolateLtr(fit)) : t("files.nameInvalid");
  }
  const suggest = res.suggest;
  if (res.code === "set-path-invalid" && suggest) {
    return t(desktop ? "files.pathAbsoluteToDesktop" : "files.pathAbsoluteTo")
      .replace("{path}", () => isolateLtr(suggest))
      .replace("{browse}", () => t("folder.browseTitle"));
  }
  const key = res.code ? (KEYS[res.code] ?? (desktop ? DESKTOP_KEYS[res.code] : undefined)) : undefined;
  if (key) return t(key).replace("{browse}", () => t("folder.browseTitle"));
  return res.error ?? t("settings.error");
}
