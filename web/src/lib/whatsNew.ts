// What each release brought, as the green dots on the pages show it. A browser
// that last saw an older release gets the dots of everything that came after.

import type { TranslationKey } from "./i18n";

/** A step on the way to a change: the path a link leads to, the name a row
 *  carries in data-new-way, or a tab of the strip inside the element that
 *  carries `within` there. */
export type WayStep = string | { within: string; tab: string };

/** A change on a page, marked on its element and on the way there. */
interface Placed {
  /** The value of data-new on the element the change is about. */
  id: string;
  /** The route of the page that element is on. */
  page: string;
  /** Where the list leads, for a page whose address names one entry. */
  go?: string;
  /** The page's name in the list, outermost first. */
  where: TranslationKey[];
  /** What leads to the page, outermost first. */
  way: WayStep[];
  /** The element is there at desktop width only, so a phone marks neither it
   *  nor the way to it. */
  wide?: boolean;
  /** The element is there in the Android app only, so a browser marks neither
   *  it nor the way to it. */
  app?: boolean;
  /** The element is there in the desktop app only, so a server's page marks
   *  neither it nor the way to it. */
  desktop?: boolean;
  /** The element is there on a server only, so the desktop app marks neither
   *  it nor the way to it. */
  server?: boolean;
  /** The page is closed to a paired phone's session, so that session neither
   *  lists nor counts the change. */
  unpaired?: boolean;
  text: TranslationKey;
}

/** A change no page shows, such as how a backup behaves. Its dot stands in the
 *  list only. */
interface Unplaced {
  id: string;
  page?: undefined;
  text: TranslationKey;
}

export interface Release {
  version: string;
  changes: (Placed | Unplaced)[];
}

export type Change = (Placed | Unplaced) & { since: string };
export type PlacedChange = Placed & { since: string };

export function placed(change: Change): change is PlacedChange {
  return change.page !== undefined;
}

const ENTRY = "/backups/:kind/:id";
const LOCATION = "/storage/:id";
const TO_STORAGE: WayStep[] = ["/settings", "/settings/storage", "/storage"];
const TO_INSTANCES: WayStep[] = ["/settings", "/settings/instances", "/instances"];
// Only a ZFS entry with a replica shows the Replica card, on its Settings tab.
const TO_REPLICA_CARD: WayStep[] = ["/backups", "zfs-replica", { within: "entry-tabs", tab: "settings" }];
// A container's own settings are on its Settings tab.
const TO_CONTAINER_SETTINGS: WayStep[] = ["/backups", "container", { within: "entry-tabs", tab: "settings" }];

/** Every release that brought something new, newest first. */
export const RELEASES: Release[] = [
  {
    version: "11.0.2",
    changes: [{ id: "copy-room", text: "whatsNew.copyRoom" }],
  },
  {
    version: "11.0.1",
    changes: [
      // The button stands at a damaged section only, so a dot on it would
      // hardly ever show.
      { id: "repair", text: "whatsNew.repair" },
      {
        id: "short-cloud-address",
        page: "/storage",
        where: ["storage.title"],
        way: [...TO_STORAGE, "add-location"],
        text: "whatsNew.shortCloudAddress",
      },
      { id: "window-place", text: "whatsNew.windowPlace" },
    ],
  },
  {
    version: "11.0.0",
    changes: [
      {
        id: "sign-in-picture",
        page: "/settings/look",
        where: ["nav.settings", "settings.tab.look"],
        way: ["/settings", "/settings/look"],
        text: "whatsNew.signInPicture",
      },
      {
        id: "more-dumps",
        page: "/settings/general",
        where: ["nav.settings", "settings.tab.general"],
        way: ["/settings", "/settings/general"],
        text: "whatsNew.moreDumps",
      },
      // Start test shows under Trial restore once that is on.
      {
        id: "start-test-dump",
        page: "/settings/integrity",
        where: ["nav.settings", "activityLog.typeVerify"],
        way: ["/settings", "/settings/integrity", "trial-restore"],
        server: true,
        text: "whatsNew.startTestDump",
      },
      {
        id: "damaged-sqlite",
        page: "/settings/integrity",
        where: ["nav.settings", "activityLog.typeVerify"],
        way: ["/settings", "/settings/integrity"],
        text: "whatsNew.damagedSqlite",
      },
      {
        id: "nearly-all-programs",
        page: "/backups",
        where: ["backups.title"],
        way: ["/backups", "add-entry"],
        desktop: true,
        text: "whatsNew.nearlyAllPrograms",
      },
      // The button stands on the card of a paired phone, and another phone's
      // session may not use it.
      {
        id: "phone-plan-from-server",
        page: "/instances",
        where: ["instances.title"],
        way: TO_INSTANCES,
        unpaired: true,
        server: true,
        text: "whatsNew.phonePlanFromServer",
      },
      { id: "phone-check-amount", text: "whatsNew.phoneCheckAmount" },
      { id: "phone-lock-picture", text: "whatsNew.phoneLockPicture" },
      {
        id: "weekly-check",
        page: "/settings/integrity",
        where: ["nav.settings", "activityLog.typeVerify"],
        way: ["/settings", "/settings/integrity"],
        text: "whatsNew.weeklyCheck",
      },
      { id: "phone-monthly-check", text: "whatsNew.phoneMonthlyCheck" },
      { id: "phone-pictures", text: "whatsNew.phonePictures" },
      { id: "phone-accounts", text: "whatsNew.phoneAccounts" },
      // The list of remotes stands two steps into the window that adds a location.
      { id: "rclone-delete", text: "whatsNew.rcloneDelete" },
      {
        id: "shared-give-up",
        page: "/instances",
        where: ["instances.title"],
        way: [...TO_INSTANCES, "shared-repo-details"],
        text: "whatsNew.sharedGiveUp",
      },
      // The pool shows only while a VM from another TrueNAS is restored.
      { id: "foreign-pool", text: "whatsNew.foreignPool" },
      { id: "instance-groups", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instanceGroups" },
      { id: "phone-notices-page", text: "whatsNew.phoneNoticesPage" },
      { id: "phone-plan-edit", text: "whatsNew.phonePlanEdit" },
      { id: "phone-errors", text: "whatsNew.phoneErrors" },
      // The codes stand on GlimStone's sign-in card, which carries no marks.
      { id: "one-code-set", text: "whatsNew.oneCodeSet" },
      {
        id: "password-opens",
        page: "/settings/security",
        where: ["nav.settings", "settings.tab.security"],
        way: ["/settings", "/settings/security"],
        text: "whatsNew.passwordOpens",
      },
      {
        id: "stacks-together",
        page: "/settings/schedules",
        where: ["nav.settings", "settings.schedule"],
        way: ["/settings", "/settings/schedules"],
        text: "whatsNew.stacksTogether",
      },
      {
        id: "new-containers",
        page: "/settings/schedules",
        where: ["nav.settings", "settings.schedule"],
        way: ["/settings", "/settings/schedules"],
        text: "whatsNew.newContainers",
      },
      { id: "one-password", text: "whatsNew.onePassword" },
      { id: "own-key", text: "whatsNew.ownKey" },
      { id: "sign-in-optional", text: "whatsNew.signInOptional" },
      { id: "settings-copies", text: "whatsNew.settingsCopies" },
      { id: "locked-exports", text: "whatsNew.lockedExports" },
      { id: "phone-messages", text: "whatsNew.phoneMessages" },
      { id: "phone-plans", text: "whatsNew.phonePlans" },
      { id: "phone-notices", text: "whatsNew.phoneNotices" },
      { id: "phone-layout", text: "whatsNew.phoneLayout" },
      { id: "shizuku-forks", text: "whatsNew.shizukuForks" },
      {
        id: "speed-unit",
        page: "/settings/look",
        where: ["nav.settings", "settings.tab.look"],
        way: ["/settings", "/settings/look"],
        text: "whatsNew.speedUnit",
      },
      { id: "phone-backup", text: "whatsNew.phoneBackup" },
      { id: "any-root", text: "whatsNew.anyRoot" },
      { id: "bug-report-zip", text: "whatsNew.bugReportZip" },
      { id: "new-phone", text: "whatsNew.newPhone" },
      { id: "phone-server-jobs", text: "whatsNew.phoneServerJobs" },
      { id: "relay-announced", text: "whatsNew.relayAnnounced" },
      { id: "rclone-form", text: "whatsNew.rcloneForm" },
      { id: "key-store", text: "whatsNew.keyStore" },
      { id: "confirm-button", text: "whatsNew.confirmButton" },
      { id: "android-settings-export", text: "whatsNew.androidSettingsExport" },
      { id: "backup-password", text: "whatsNew.backupPassword" },
      { id: "backup-key-shown", text: "whatsNew.backupKeyShown" },
      { id: "have-backups", text: "whatsNew.haveBackups" },
      { id: "network-disk-images", text: "whatsNew.networkDiskImages" },
      { id: "more-as-buttons", text: "whatsNew.moreAsButtons" },
      { id: "linux-disk-partitions", text: "whatsNew.linuxDiskPartitions" },
      { id: "desktop-approves-server", text: "whatsNew.desktopApprovesServer" },
      { id: "mcp-restore-requests", text: "whatsNew.mcpRestoreRequests" },
      { id: "quick-search", text: "whatsNew.quickSearch" },
      { id: "plain-run-errors", text: "whatsNew.plainRunErrors" },
      { id: "retry-failed", text: "whatsNew.retryFailed" },
      {
        id: "apps-obtainium",
        page: "/settings/apps",
        where: ["nav.settings", "settings.tab.apps"],
        way: ["/settings", "/settings/apps"],
        text: "whatsNew.obtainium",
      },
      { id: "tollroll-widget", text: "whatsNew.tollRoll" },
    ],
  },
  {
    version: "10.9.0",
    changes: [
      { id: "desktop-app", text: "whatsNew.desktopApp" },
      { id: "disk-images", text: "whatsNew.diskImages" },
      { id: "disk-reading", text: "whatsNew.diskReading" },
      { id: "disk-helper", text: "whatsNew.diskHelper" },
      { id: "disk-spanning", text: "whatsNew.diskSpanning" },
      { id: "disk-encrypted", text: "whatsNew.diskEncrypted" },
      { id: "firewall-rule", text: "whatsNew.firewallRule" },
      { id: "disk-write-back", text: "whatsNew.diskWriteBack" },
      { id: "disk-starts", text: "whatsNew.diskStarts" },
      { id: "partition-back", text: "whatsNew.partitionBack" },
      { id: "no-tpm", text: "whatsNew.noTpm" },
      { id: "image-files", text: "whatsNew.imageFiles" },
      { id: "image-checks", text: "whatsNew.imageChecks" },
      { id: "rescue-stick", text: "whatsNew.rescueStick" },
      { id: "rescue-restore", text: "whatsNew.rescueRestore" },
      { id: "rescue-tools", text: "whatsNew.rescueTools" },
      { id: "computer-joins", text: "whatsNew.computerJoins" },
      { id: "nodes-by-phrase", text: "whatsNew.nodesByPhrase" },
      { id: "disk-clone", text: "whatsNew.diskClone" },
      { id: "image-mount", text: "whatsNew.imageMount" },
      { id: "ransomware-folder", text: "whatsNew.ransomwareFolder" },
      { id: "start-test-companions", text: "whatsNew.startTestCompanions" },
      { id: "cloud-two-factor", text: "whatsNew.cloudTwoFactor" },
      { id: "app-lock", text: "whatsNew.appLock" },
      { id: "restic-guide", text: "whatsNew.resticGuide" },
      { id: "fortress-mcp", text: "whatsNew.fortressMcp" },
    ],
  },
  {
    version: "10.8.0",
    changes: [
      { id: "borgmatic-import", text: "whatsNew.borgmaticImport" },
      { id: "vorta-import", text: "whatsNew.vortaImport" },
      { id: "import-secrets", text: "whatsNew.importSecrets" },
      { id: "yggdrasil-links", text: "whatsNew.yggdrasilLinks" },
      {
        id: "settings-components",
        page: "/settings/info",
        where: ["nav.settings", "activityLog.glyphInfo"],
        way: ["/settings", "/settings/info"],
        text: "whatsNew.componentLibraries",
      },
      { id: "host-volumes", text: "whatsNew.hostVolumes" },
      // The choice stands in the window that Restore in the selection bar opens.
      {
        id: "restore-without-data",
        page: "/restore",
        where: ["nav.restore"],
        way: ["/restore", "restore-many"],
        text: "whatsNew.restoreWithoutData",
      },
      { id: "restore-networks", text: "whatsNew.restoreNetworks" },
      // The edit window carries the same row, and the way leads into the add form.
      {
        id: "files-size-limit",
        page: "/backups",
        where: ["backups.title"],
        way: ["/backups", "add-entry", "add-folder"],
        text: "whatsNew.filesSizeLimit",
      },
    ],
  },
  {
    version: "10.7.0",
    changes: [
      { id: "phone-zfs-replicas", text: "whatsNew.phoneZfsReplicas" },
      { id: "phone-restores", text: "whatsNew.phoneRestores" },
      { id: "phone-old-folder", text: "whatsNew.phoneOldFolder" },
      { id: "phone-anomalies", text: "whatsNew.phoneAnomalies" },
      { id: "phone-entry-actions", text: "whatsNew.phoneEntryActions" },
      { id: "phone-key-and-updates", text: "whatsNew.phoneKeyAndUpdates" },
      { id: "app-settings", text: "whatsNew.appSettings" },
      { id: "app-release-notes", text: "whatsNew.appReleaseNotes" },
      // The sign-in card is GlimStone's and carries no marks, so only the address row placed on it is marked.
      {
        id: "instance-address",
        page: "/settings/security",
        where: ["nav.settings", "settings.tab.security"],
        way: ["/settings", "/settings/security"],
        unpaired: true,
        text: "whatsNew.instanceAddress",
      },
      { id: "signin-sessions", text: "whatsNew.sessionsCard" },
      { id: "password-check", text: "whatsNew.passwordCheck" },
      { id: "signin-accounts", text: "whatsNew.accounts" },
      { id: "phones-always-pair", text: "whatsNew.phonesAlwaysPair" },
      // The switch stands in the window Edit placement opens on a node's card.
      {
        id: "node-copy-onward",
        page: "/instances",
        where: ["instances.title"],
        way: [...TO_INSTANCES, "edit-placement"],
        unpaired: true,
        text: "whatsNew.nodeCopyOnward",
      },
      // None of the next three brings an element of its own: the notes open
      // from the Version card's What's new, and the phone's cards are the app's own.
      { id: "password-optional", text: "whatsNew.passwordOptional" },
      { id: "release-notes-window", text: "whatsNew.releaseNotesWindow" },
      { id: "app-version-cards", text: "whatsNew.appVersionCards" },
      { id: "instances-add-node", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.nodes" },
      // The three places stand in the window that Add node opens.
      {
        id: "node-placement",
        page: "/instances",
        where: ["instances.title"],
        way: [...TO_INSTANCES, "add-node"],
        text: "whatsNew.nodePlacement",
      },
      // The Nodes card shows on the overview once a node has been added.
      { id: "overview-nodes", page: "/dashboard", where: ["nav.overview"], way: ["/dashboard"], text: "whatsNew.nodeHome" },
      // Home takes a rebuilt node on again by itself, so no page has an
      // element for it.
      { id: "node-rebuilt", text: "whatsNew.nodeRebuilt" },
      {
        id: "settings-no-offsite",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.noOffsite",
      },
      {
        id: "snapshots-page",
        page: "/snapshots",
        where: ["hostSnap.title"],
        way: ["/settings", "/settings/snapshots", "/snapshots"],
        text: "whatsNew.snapshots",
      },
      {
        id: "settings-snapshots",
        page: "/settings/snapshots",
        where: ["nav.settings", "hostSnap.title"],
        way: ["/settings", "/settings/snapshots"],
        text: "whatsNew.snapshotPlans",
      },
    ],
  },
  {
    version: "10.6.0",
    changes: [
      // The phrase shows on the Pairing page once it has loaded. The apps' own
      // backups, giving one back and the asks of the other apps show only where
      // an app takes part, so they stand in the list.
      {
        id: "fortress-join",
        page: "/settings/pairing",
        where: ["nav.settings", "pairing.title"],
        way: ["/settings", "/settings/pairing"],
        text: "whatsNew.fortress",
      },
      {
        id: "pairing-card",
        page: "/settings/pairing",
        where: ["nav.settings", "pairing.title"],
        way: ["/settings", "/settings/pairing"],
        text: "whatsNew.pairingCard",
      },
      // Remove shows only on the card of another app, so its dot stands in
      // the list.
      { id: "fortress-remove", text: "whatsNew.fortressRemove" },
      // Open shows only on the card of another app as well.
      { id: "fortress-open", text: "whatsNew.fortressOpen" },
      { id: "app-backups", text: "whatsNew.appBackups" },
      { id: "app-give-back", text: "whatsNew.giveBack" },
      { id: "fortress-asks", text: "whatsNew.fortressAsks" },
      { id: "shared-repo", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.sharedRepo" },
      { id: "shared-repo-member", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.sharedRepoMember" },
      {
        id: "shared-upkeep",
        page: "/instances",
        where: ["instances.title"],
        way: [...TO_INSTANCES, "shared-repo-details", { within: "shared-repo-tabs", tab: "upkeep" }],
        text: "whatsNew.sharedUpkeep",
      },
      { id: "restore-other-servers", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.restoreOtherServers" },
      { id: "shared-member-space", page: "/instances", where: ["instances.title"], way: [...TO_INSTANCES, "shared-membership-details"], text: "whatsNew.sharedMemberSpace" },
      { id: "shared-repo-own", page: "/instances", where: ["instances.title"], way: [...TO_INSTANCES, "shared-repo-details", { within: "shared-repo-tabs", tab: "members" }], text: "whatsNew.sharedOwnCopies" },
      // A copy waits, a join runs out of time and a server leaves only now
      // and then, so what shows them has no element that is always there.
      { id: "shared-copy-deferred", text: "whatsNew.sharedCopyDeferred" },
      { id: "shared-join-expiry", text: "whatsNew.sharedJoinExpiry" },
      { id: "shared-repo-former", text: "whatsNew.sharedFormer" },
      { id: "restore-file-search", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.fileSearch" },
      { id: "restore-tool-import", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.toolImport" },
      // A new folder set meets the junk lines first, in the form that Add
      // opens, and an existing set only behind a button on its Settings tab.
      { id: "files-junk", page: "/backups", where: ["backups.title"], way: ["/backups", "add-entry", "add-folder"], text: "whatsNew.systemJunk" },
      {
        id: "location-connections",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "network"],
        text: "whatsNew.connections",
      },
      { id: "delete-everywhere", text: "whatsNew.deleteEverywhere" },
      {
        id: "look-oled",
        page: "/settings/look",
        where: ["nav.settings", "settings.tab.look"],
        way: ["/settings", "/settings/look"],
        text: "whatsNew.oled",
      },
      // The wand shows only where the device has a colour, which most
      // browsers do not, so its dot stands in the list.
      { id: "accent-system", text: "whatsNew.systemAccent" },
      // Apply now shows only while the rule would remove backups, and the card
      // already carries the dot of location-keep, so this one stands on the
      // picture of the rule.
      {
        id: "keep-now",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.keepNow",
      },
      { id: "delete-no-password", text: "whatsNew.deleteNoPassword" },
    ],
  },
  {
    version: "10.5.0",
    changes: [
      {
        id: "folder-keep",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "folder"],
        text: "whatsNew.folderKeep",
      },
      { id: "restore-fetched", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.restoreFetched" },
      // The question shows only while backups wait for it, and the kit is a
      // download, so neither has an element to carry a dot.
      { id: "copy-decision", text: "whatsNew.copyDecision" },
      { id: "kit-sign-ins", text: "whatsNew.kitSignIns" },
      { id: "restore-stacks", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.restoreStacks" },
      {
        id: "entry-own-plan",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: TO_CONTAINER_SETTINGS,
        text: "whatsNew.entryOwnPlan",
      },
      {
        id: "location-risk-accepted",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.deleteRisk",
      },
    ],
  },
  {
    version: "10.4.0",
    changes: [
      { id: "overview-move-mode", page: "/dashboard", where: ["nav.overview"], way: ["/dashboard"], wide: true, text: "whatsNew.overviewMoveMode" },
      {
        id: "look-label-glyphs",
        page: "/settings/look",
        where: ["nav.settings", "settings.tab.look"],
        way: ["/settings", "/settings/look"],
        text: "whatsNew.labelGlyphs",
      },
      {
        id: "apps-fdroid",
        page: "/settings/apps",
        where: ["nav.settings", "settings.tab.apps"],
        way: ["/settings", "/settings/apps"],
        text: "whatsNew.fdroid",
      },
      {
        id: "location-rename",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.locationRename",
      },
      {
        id: "notify-gotify",
        page: "/settings/notifications",
        where: ["nav.settings", "settings.tab.notifications"],
        way: ["/settings", "/settings/notifications"],
        text: "whatsNew.gotify",
      },
      {
        id: "deferral-retry",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: TO_CONTAINER_SETTINGS,
        text: "whatsNew.deferral",
      },
      {
        id: "deferral-preset",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: TO_CONTAINER_SETTINGS,
        text: "whatsNew.activityPresets",
      },
      {
        id: "deferral-net",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: TO_CONTAINER_SETTINGS,
        text: "whatsNew.netGate",
      },
      {
        id: "zfs-replica-source-keep",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: TO_REPLICA_CARD,
        text: "whatsNew.replicaSourceKeep",
      },
    ],
  },
  {
    version: "10.3.0",
    changes: [
      {
        id: "storage-add-bucket",
        page: "/storage",
        where: ["storage.title"],
        way: [...TO_STORAGE, "add-location"],
        text: "whatsNew.bucketField",
      },
      {
        id: "wizard-setup-choice",
        page: "/storage",
        where: ["storage.title"],
        way: [...TO_STORAGE, "add-location"],
        text: "whatsNew.wizardSetupChoice",
      },
      { id: "dest-host-key", page: "/storage", where: ["storage.title"], way: [...TO_STORAGE, "add-location"], text: "whatsNew.serverHostKey" },
      { id: "dest-switches", page: "/storage", where: ["storage.title"], way: [...TO_STORAGE, "add-location"], text: "whatsNew.serverSwitches" },
      { id: "dest-smb-share", page: "/storage", where: ["storage.title"], way: [...TO_STORAGE, "add-location"], text: "whatsNew.smbShare" },
      {
        id: "storagebox-key-install",
        page: "/storage",
        where: ["storage.title"],
        way: [...TO_STORAGE, "add-location"],
        text: "whatsNew.keyInstall",
      },
      // Both appear only on a place that refused its folder or lost its
      // repository, so a dot on them would hardly ever show.
      { id: "replica-take-over", text: "whatsNew.replicaTakeOver" },
      { id: "location-start-over", text: "whatsNew.startOver" },
      {
        id: "backup-memory-limit",
        page: "/settings/system",
        where: ["nav.settings", "settings.tab.system"],
        way: ["/settings", "/settings/system"],
        text: "whatsNew.memoryLimit",
      },
      { id: "instances-card-logo", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesCardLogo" },
      { id: "instances-net-logos", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesNetLogos" },
      { id: "instances-card-size", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesCardSize" },
      { id: "instances-full-names", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesFullNames" },
      { id: "instances-net-labels", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesNetLabels" },
      { id: "instances-inactive", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesInactive" },
      { id: "instances-checking", page: "/instances", where: ["instances.title"], way: TO_INSTANCES, text: "whatsNew.instancesChecking" },
      {
        id: "pairing-inactive",
        page: "/settings/pairing",
        where: ["nav.settings", "pairing.title"],
        way: ["/settings", "/settings/pairing"],
        text: "whatsNew.pairingInactive",
      },
    ],
  },
  {
    version: "10.2.0",
    changes: [
      {
        id: "settings-sign-ins",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.signIns",
      },
      {
        id: "location-sign-in",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.locationSignIn",
      },
      {
        id: "own-folder-move",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.ownFolderMove",
      },
      {
        id: "own-folders-card",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.ownFoldersCard",
      },
      {
        id: "location-single-action",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.singleAction",
      },
      { id: "wizard-sign-in", text: "whatsNew.wizardSignIn" },
      {
        id: "sign-in-make-default",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.signInMakeDefault",
      },
      {
        id: "sign-in-edit",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.signInEdit",
      },
      { id: "got-it-check", text: "whatsNew.gotItCheck" },
      {
        id: "settings-storage-list",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.settingsStorageList",
      },
      {
        id: "settings-storage-flow",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.settingsStorageFlow",
      },
      {
        id: "card-foot",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.cardFoot",
      },
      {
        id: "settings-offsite-copies",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.offsiteCopies",
      },
      {
        id: "compression-row",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.compressionRow",
      },
      { id: "storage-add-own-rclone", text: "whatsNew.addOwnRclone" },
      { id: "provider-logos", text: "whatsNew.providerLogos" },
      { id: "local-protection-card", text: "whatsNew.localProtection" },
      {
        id: "lists-as-rows",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: ["/backups", "entry"],
        text: "whatsNew.listsAsRows",
      },
      { id: "card-buttons", text: "whatsNew.cardButtons" },
      {
        id: "crypt-picture",
        page: "/settings/security",
        where: ["nav.settings", "settings.tab.security"],
        way: ["/settings", "/settings/security"],
        text: "whatsNew.cryptPicture",
      },
      {
        id: "zfs-replica-only-switch",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: TO_REPLICA_CARD,
        text: "whatsNew.zfsReplicaOnlySwitch",
      },
      { id: "whats-new-cards", text: "whatsNew.releaseCards" },
      { id: "widget-domains", text: "whatsNew.widgetDomains" },
      {
        id: "location-remove",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.locationRemove",
      },
      {
        id: "location-rules",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.locationRules",
      },
      {
        id: "settings-retention",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.settingsRetention",
      },
    ],
  },
  {
    version: "10.1.0",
    changes: [
      {
        id: "schedule-snapshot",
        page: "/settings/schedules",
        where: ["nav.settings", "settings.schedule"],
        way: ["/settings", "/settings/schedules"],
        text: "whatsNew.scheduleSnapshot",
      },
      { id: "containers-restart", text: "whatsNew.containersRestart" },
      { id: "zvol-vms", text: "whatsNew.zvolVms" },
      { id: "zfs-replicate-now", page: ENTRY, go: "/backups", where: ["backups.title", "whatsNew.page.entry"], way: ["/backups", "zfs-replica"], text: "whatsNew.zfsReplicateNow" },
      { id: "zfs-replicate-all", page: "/backups", where: ["backups.title"], way: ["/backups"], wide: true, text: "whatsNew.zfsReplicateAll" },
      { id: "zfs-replica-only", text: "whatsNew.zfsReplicaOnly" },
      {
        id: "zfs-server-mount",
        page: "/instances/zfs/:id",
        go: "/instances",
        where: ["instances.title", "zfs.replica.servers.title"],
        way: ["/settings", "/settings/instances", "/instances", "zfs-server"],
        text: "whatsNew.zfsServerMount",
      },
    ],
  },
  {
    version: "10.0.0",
    changes: [
      { id: "overview-head", page: "/dashboard", where: ["nav.overview"], way: ["/dashboard"], text: "whatsNew.overviewHead" },
      { id: "overview-customize", page: "/dashboard", where: ["nav.overview"], way: ["/dashboard"], wide: true, text: "whatsNew.overviewCustomize" },
      { id: "overview-decline", page: "/dashboard", where: ["nav.overview"], way: ["/dashboard"], text: "whatsNew.overviewDecline" },
      { id: "overview-instances", page: "/dashboard", where: ["nav.overview"], way: ["/dashboard"], app: true, text: "whatsNew.overviewInstances" },

      { id: "backups-tiles", page: "/backups", where: ["backups.title"], way: ["/backups"], text: "whatsNew.backupsTiles" },
      { id: "backups-bar", page: "/backups", where: ["backups.title"], way: ["/backups"], text: "whatsNew.backupsBar" },
      { id: "backups-row", page: "/backups", where: ["backups.title"], way: ["/backups"], text: "whatsNew.backupsRow" },
      { id: "backups-actions", page: "/backups", where: ["backups.title"], way: ["/backups"], text: "whatsNew.backupsActions" },

      { id: "entry-page", page: ENTRY, go: "/backups", where: ["backups.title", "whatsNew.page.entry"], way: ["/backups", "entry"], text: "whatsNew.entryPage" },
      { id: "entry-menu", page: ENTRY, go: "/backups", where: ["backups.title", "whatsNew.page.entry"], way: ["/backups", "entry"], text: "whatsNew.entryActions" },
      {
        id: "entry-defaults",
        page: ENTRY,
        go: "/backups",
        where: ["backups.title", "whatsNew.page.entry"],
        way: ["/backups", "entry", { within: "entry-tabs", tab: "settings" }],
        text: "whatsNew.entryDefaults",
      },

      { id: "restore-tiles", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.restoreTiles" },
      { id: "restore-where", page: "/restore", where: ["nav.restore"], way: ["/restore", "restore-window"], text: "whatsNew.restoreWhere" },
      { id: "restore-many", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.restoreMany" },
      { id: "restore-emergency", page: "/restore", where: ["nav.restore"], way: ["/restore"], text: "whatsNew.restoreEmergency" },

      { id: "anomalies-tiles", page: "/anomalies", where: ["nav.anomalies"], way: ["/anomalies"], text: "whatsNew.anomaliesTiles" },
      { id: "anomalies-rings", page: "/anomalies", where: ["nav.anomalies"], way: ["/anomalies"], text: "whatsNew.anomaliesRings" },

      { id: "storage-list", page: "/storage", where: ["storage.title"], way: TO_STORAGE, text: "whatsNew.storageList" },
      { id: "storage-flow", page: "/storage", where: ["storage.title"], way: TO_STORAGE, text: "whatsNew.storageFlow" },
      {
        id: "location-keep",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.locationKeep",
      },
      {
        id: "location-move",
        page: LOCATION,
        go: "/storage",
        where: ["storage.title", "whatsNew.page.location"],
        way: [...TO_STORAGE, "location"],
        text: "whatsNew.locationMove",
      },

      {
        id: "instances-pair",
        page: "/instances",
        where: ["instances.title"],
        way: ["/settings", "/settings/instances", "/instances"],
        text: "whatsNew.instancesPair",
      },
      {
        id: "instances-phones",
        page: "/instances",
        where: ["instances.title"],
        way: ["/settings", "/settings/instances", "/instances"],
        text: "whatsNew.instancesPhones",
      },

      { id: "settings-tiles", page: "/settings/:page?", go: "/settings", where: ["nav.settings"], way: ["/settings"], text: "whatsNew.settingsTiles" },
      {
        id: "settings-pin",
        page: "/settings/storage",
        where: ["nav.settings", "storage.title"],
        way: ["/settings", "/settings/storage"],
        text: "whatsNew.settingsPin",
      },
      {
        id: "settings-week",
        page: "/settings/schedules",
        where: ["nav.settings", "settings.schedule"],
        way: ["/settings", "/settings/schedules"],
        text: "whatsNew.settingsWeek",
      },
      {
        id: "pairing-steps",
        page: "/settings/pairing",
        where: ["nav.settings", "pairing.title"],
        way: ["/settings", "/settings/pairing"],
        text: "whatsNew.pairingSteps",
      },
      {
        id: "settings-version",
        page: "/settings/info",
        where: ["nav.settings", "activityLog.glyphInfo"],
        way: ["/settings", "/settings/info"],
        text: "whatsNew.settingsVersion",
      },
      {
        id: "settings-manual",
        page: "/settings/info",
        where: ["nav.settings", "activityLog.glyphInfo"],
        way: ["/settings", "/settings/info"],
        text: "whatsNew.settingsManual",
      },
      {
        id: "look-glyphs",
        page: "/settings/look",
        where: ["nav.settings", "settings.tab.look"],
        way: ["/settings", "/settings/look"],
        text: "whatsNew.lookGlyphs",
      },
    ],
  },
];

export const CHANGES: Change[] = RELEASES.flatMap((release) => release.changes.map((change) => ({ ...change, since: release.version })));
