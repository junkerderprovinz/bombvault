import type { OkEnvelope, RefusalTarget, SaveWarning, Settings, TargetUse } from "./api";
import { busySentence } from "./busySentence";
import { fullPathText } from "./folderSetError";
import type { TranslationKey, useT } from "./i18n";
import { isolateLtr, tLtr } from "./ltrFragments";
import type { ToastSeverity } from "./toastEngine";
import { isDesktopApp } from "./usePlatform";

type T = ReturnType<typeof useT>["t"];

/** A refusal from the placement routes, with the fields some codes carry. */
export type PlacementRefusal = OkEnvelope & {
  defaultDomains?: string[];
  use?: TargetUse;
  target?: RefusalTarget;
  at?: string;
  /** The relative path to enter instead of a full host path. */
  suggest?: string;
  /** The section a refusal for a busy section is about, and what holds it. */
  domain?: string;
  busyWith?: string;
};

const CODE_KEYS: Record<string, TranslationKey> = {
  "placement-unreadable": "placementCode.unreadable",
  "invalid-placement": "placementCode.invalid",
  "copies-not-allowed": "placementCode.copiesNotAllowed",
  "unknown-target": "placementCode.unknownTarget",
  "stack-rule": "placementCode.stackRule",
  "copy-rule-taken": "placementCode.copyRuleTaken",
  "domain-busy": "placementCode.domainBusy",
  "has-backups": "placementCode.hasBackups",
  "home-uncheckable": "placementCode.homeUncheckable",
  stale: "placementCode.stale",
  "repo-invalid": "placementCode.repoInvalid",
  "default-repo-missing": "placementCode.defaultRepoMissing",
  "nested-location": "placementCode.nestedLocation",
  "foreign-domain": "placementCode.foreignDomain",
  "mirrored-field": "placementCode.mirroredField",
  "companion-taken": "placementCode.companionTaken",
  "exclusion-unsaved": "placementCode.exclusionUnsaved",
  "append-only": "placementCode.appendOnly",
  "removal-grown": "placementCode.removalGrown",
  "name-mismatch": "placementCode.nameMismatch",
  "home-unreadable": "placementCode.homeUnreadable",
  "snapshot-missing": "placementCode.snapshotMissing",
  "direct-access-denied": "placementCode.directAccessDenied",
  "rest-path-too-deep": "placementCode.restPathTooDeep",
  "repo-wrong-key": "placementCode.repoWrongKey",
  "bucket-missing": "placementCode.bucketMissing",
  "repo-unopened": "placementCode.repoUnopened",
  "repo-gone": "placementCode.repoGone",
  "destination-holds-backups": "placementCode.destinationHoldsBackups",
  "backups-not-there": "placementCode.backupsNotThere",
  "last-copies": "placementCode.lastCopies",
  "nothing-to-erase": "placementCode.nothingToErase",
  "home-needed": "placementCode.homeNeeded",
  "home-same": "placementCode.homeSame",
  "move-same-place": "placementCode.moveSamePlace",
  "move-section-there": "placementCode.moveSectionThere",
  "move-direct-repo": "placementCode.moveDirectRepo",
  "move-running": "placementCode.moveRunning",
  "erase-running": "storage.remove.erasingNow",
  "own-folder-unreadable": "placementCode.ownFolderUnreadable",
  "own-folder-there": "placementCode.ownFolderThere",
  "copy-on-own-folder": "placementCode.copyOnOwnFolder",
  "own-folder-on-copy": "placementCode.ownFolderOnCopy",
  "own-folder-on-typed-copy": "placementCode.ownFolderOnTypedCopy",
  "place-unchecked": "placementCode.placeUnchecked",
  "replication-paused": "placementCode.replicationPaused",
  "nothing-to-copy": "placementCode.nothingToCopy",
  "named-repo-overlap": "placementCode.namedRepoOverlap",
  "location-password-hidden": "placementCode.locationPasswordHidden",
  "location-dash": "placementCode.locationDash",
  "link-out-of-mount": "placementCode.linkOutOfMount",
  "unprefixed-remote": "placementCode.unprefixedRemote",
  "location-not-on-drive": "repos.locationNotOnDriveDesktop",
  "location-network-share": "repos.locationNetworkShareDesktop",
  "location-needed": "placementCode.locationNeeded",
  "restore-folder-remote": "placementCode.restoreFolderRemote",
  "copies-folder-unwritable": "placementCode.copiesFolder",
  "path-absolute": "placementCode.pathAbsolute",
  "path-outside": "placementCode.pathOutside",
  "age-recipient-invalid": "export.encrypt.recipientsInvalid",
  "age-recipients-mixed": "export.encrypt.recipientsMixed",
  "age-recipients-too-many": "export.encrypt.recipientsTooMany",
};

const WARNING_KEYS: Record<SaveWarning["code"], TranslationKey> = {
  "direct-retention-lowered": "saveWarning.directRetentionLowered",
  "direct-append-only-off": "saveWarning.directAppendOnlyOff",
  "direct-creds-kept": "saveWarning.directCredsKept",
};

const DOMAIN_KEYS: Record<string, TranslationKey> = {
  containers: "nav.containers",
  vms: "nav.vms",
  files: "nav.files",
};

function domainNames(t: T, lang: string, domains: string[]): string {
  const names = domains.map((d) => (DOMAIN_KEYS[d] ? t(DOMAIN_KEYS[d]) : d));
  return new Intl.ListFormat(lang, { type: "conjunction" }).format(names);
}

/** placementErrorText is the sentence a refusal shows: the translated text for
 *  its code, the server's own error for a code this table does not know, and
 *  the fallback when there is neither. */
export function placementErrorText(t: T, lang: string, res: PlacementRefusal, fallback: TranslationKey): string {
  const busy = res.code === "domain-busy" ? busySentence(t, res) : undefined;
  if (busy) return busy;
  if (res.code === "repo-in-use") {
    const domains = res.defaultDomains ?? [];
    return domains.length > 0
      ? t("placementCode.repoInUseDefault").replace("{domains}", domainNames(t, lang, domains))
      : t("repos.deleteBlocked");
  }
  if (res.code === "target-in-use" && res.use) {
    return res.use.items > 0
      ? t("placementCode.targetInUseItems").replace("{n}", String(res.use.items))
      : t("placementCode.targetInUseDefault").replace("{domains}", domainNames(t, lang, res.use.defaultDomains));
  }
  if (res.code === "direct-repo" && res.target) {
    return t("placementCode.directRepo").replace("{target}", res.target.name);
  }
  if (res.code === "nested-location" && res.at) {
    return `${tLtr(t, "placementCode.nestedLocation")} ${isolateLtr(res.at)}`;
  }
  const suggest = res.suggest;
  if (res.code === "path-absolute" && suggest) {
    return t(isDesktopApp() ? "placementCode.pathAbsoluteToDesktop" : "placementCode.pathAbsoluteTo").replace("{path}", () =>
      isolateLtr(suggest)
    );
  }
  const link = linkRefusalText(t, res);
  if (link) return link;
  const key = res.code ? CODE_KEYS[res.code] : undefined;
  if (key) return tLtr(t, key);
  return res.error ?? t(fallback);
}

const HOST_FOLDERS: Partial<Record<keyof Settings, TranslationKey>> = {
  copiesFolder: "placementCode.copiesFolder",
  restoreFolder: "placementCode.restoreFolderRemote",
  restoreFolderOverrides: "placementCode.restoreFolderRemote",
};

/** settingRefusalText is placementErrorText for a save of `patch`. A setting
 *  that takes only a folder on the host is not told about restic remotes. */
export function settingRefusalText(
  t: T,
  lang: string,
  res: PlacementRefusal,
  patch: Partial<Settings>,
  fallback: TranslationKey
): string {
  const unfit = (Object.keys(patch) as (keyof Settings)[]).map((key) => HOST_FOLDERS[key]).find(Boolean);
  if (unfit && res.code === "path-absolute" && res.suggest) return fullPathText(t, res.suggest, isDesktopApp());
  if (unfit && (res.code === "path-absolute" || res.code === "path-outside")) return t(unfit);
  return placementErrorText(t, lang, res, fallback);
}

/** linkRefusalText is the desktop app's sentence for a folder behind a link:
 *  the folder and, when the link could be read, where it points. A server
 *  speaks of its Host Data mount instead, so it gets undefined. */
export function linkRefusalText(t: T, res: Pick<PlacementRefusal, "code" | "at" | "suggest">): string | undefined {
  const at = res.at;
  if (res.code !== "link-out-of-mount" || !at || !isDesktopApp()) return undefined;
  const target = res.suggest;
  if (!target) return t("placementCode.linkOutOfMountDesktopUnknown").replace("{folder}", () => isolateLtr(at));
  return t("placementCode.linkOutOfMountDesktop")
    .replace("{folder}", () => isolateLtr(at))
    .replace("{path}", () => isolateLtr(target));
}

/** saveWarningText is the message for one warning a save answered with. */
export function saveWarningText(t: T, w: SaveWarning): string {
  return t(WARNING_KEYS[w.code]).replace("{target}", w.targetName).replace("{n}", String(w.items));
}

/** pushSaveWarnings shows every warning a save answered with. */
export function pushSaveWarnings(
  push: (message: string, severity?: ToastSeverity) => void,
  t: T,
  warnings: SaveWarning[] | undefined
): void {
  for (const w of warnings ?? []) push(saveWarningText(t, w), "warn");
}
