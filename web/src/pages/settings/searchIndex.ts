// What the settings search knows about: every card on every page, and the
// caption and (i) text of the rows on it, as translation keys. The search
// resolves them through `t`, so it searches in the reader's language.
//
// It is written by hand, because cards take their strings through helpers and
// from other files. searchIndex.test.ts checks every card title a page draws
// against it, page by page.
import { componentText, fill, withApp } from "@glimstone/core";
import type { TranslationKey } from "../../lib/i18n";
import type { SettingsPageId } from "./settingsPages";

/** The words GlimStone's cards show in the reader's language, which
 *  BombVault's own language files do not hold. */
export function kitWords(lang: string) {
  const { signInSwitch, signInScene, encryptionCard, autoBackupCard } = componentText(lang);
  return {
    "kit.signIn": signInSwitch.title,
    "kit.requireSignIn": signInSwitch.label,
    "kit.requireSignInHint": withApp(signInSwitch.hint, "BombVault"),
    "kit.signInScene": signInScene.label,
    "kit.encryption": encryptionCard.title,
    "kit.encryptionHint": withApp(encryptionCard.hint, "BombVault"),
    "kit.recoveryCodes": encryptionCard.codes,
    "kit.recoveryCodesHint": encryptionCard.codesHintAll,
    "kit.copiesLocked": autoBackupCard.guarded,
    "kit.copiesLockedHint": fill(autoBackupCard.openHint, { place: autoBackupCard.passwordPlace }),
  };
}

export type SearchText = TranslationKey | keyof ReturnType<typeof kitWords>;

export interface SearchRow {
  /** The caption key, which the row shows as its label. */
  key: SearchText;
  /** The key of its (i) text, when it has one. */
  hint?: SearchText;
}

export interface SearchCard {
  /** The card's title key. */
  title: SearchText;
  /** The data-signin-card of a card GlimStone draws, which has no search mark. */
  signInCard?: string;
  /** Replacements for `{name}` placeholders in the title, as keys. */
  vars?: Record<string, TranslationKey>;
  /** The card's own (i) text. */
  hint?: SearchText;
  rows: SearchRow[];
  /** Further text on the card that is searched but never shown as a result. */
  body?: TranslationKey[];
}

// The five keep rules, drawn with their (i) wherever a keep-policy is edited.
const KEEP_RULE_ROWS: SearchRow[] = [
  { key: "settings.retentionLast", hint: "settings.retentionLastInfo" },
  { key: "settings.retentionDaily", hint: "settings.retentionDailyInfo" },
  { key: "settings.retentionWeekly", hint: "settings.retentionWeeklyInfo" },
  { key: "settings.retentionMonthly", hint: "settings.retentionMonthlyInfo" },
  { key: "settings.retentionYearly", hint: "settings.retentionYearlyInfo" },
];

// The additional off-site targets editor (OffsiteTargetsSection) sits on
// every per-domain off-site Card, so its rows are shared rather than typed
// out six times.
const OFFSITE_TARGET_ROWS: SearchRow[] = [
  { key: "offsite.targets.title" },
  { key: "offsite.targets.name" },
  { key: "offsite.wizard.repoUrl" },
  { key: "offsite.targets.credsLabel" },
  { key: "cloud.storageClass.label" },
  { key: "settings.compression", hint: "settings.compressionInfo" },
  { key: "offsite.immutable", hint: "offsite.immutableHint" },
  { key: "offsite.targets.retentionTitle" },
  ...KEEP_RULE_ROWS,
  { key: "offsite.retention.budget" },
];

/** The cards of each page, in the order the page draws them. */
export const SETTINGS_INDEX: Record<SettingsPageId, SearchCard[]> = {
  general: [
    {
      title: "settings.domains",
      hint: "settings.domainsHint",
      rows: [
        { key: "settings.containersEnabled", hint: "settings.containersEnabledHint" },
        { key: "settings.dbDumps", hint: "settings.dbDumpsHint" },
        { key: "settings.vmsEnabled", hint: "settings.vmsEnabledHint" },
        { key: "settings.flashEnabled", hint: "settings.flashEnabledHint" },
        { key: "settings.filesEnabled", hint: "settings.filesEnabledHint" },
        { key: "settings.zfsEnabled", hint: "settings.zfsEnabledHint" },
        { key: "settings.configEnabled", hint: "settings.configEnabledHint" },
      ],
    },
  ],

  look: [
    {
      title: "tile.look.title",
      hint: "tile.look.hint",
      rows: [
        { key: "language.label" },
        { key: "settings.theme" },
        { key: "settings.shape", hint: "settings.shapeHint" },
        { key: "settings.motion", hint: "settings.motionHint" },
        { key: "settings.light", hint: "settings.lightHint" },
        { key: "settings.glyphs", hint: "settings.glyphsHint" },
        { key: "settings.layout", hint: "settings.layoutHint" },
        { key: "kit.signInScene", hint: "settings.signInSceneHint" },
        { key: "settings.quietToasts", hint: "settings.quietToastsHint" },
        { key: "settings.hiddenNotices", hint: "settings.hiddenNoticesHint" },
        { key: "tile.look.order", hint: "tile.look.orderHint" },
      ],
    },
    {
      title: "settings.labels",
      hint: "settings.labelsHint",
      rows: [
        { key: "settings.labels.buttons" },
        { key: "settings.labels.sidebar", hint: "settings.axisSidebarHint" },
        { key: "settings.labels.tabs" },
      ],
    },
    {
      title: "settings.colors",
      rows: [
        { key: "settings.accentColor", hint: "settings.accentRainbowHint" },
        { key: "settings.rainbow", hint: "settings.rainbowHint" },
        { key: "settings.disco", hint: "settings.discoHint" },
        { key: "settings.rainbowReactive", hint: "settings.rainbowReactiveHint" },
        { key: "settings.rainbowRotate", hint: "settings.rainbowRotateHint" },
        { key: "settings.rainbowPaletteLabel" },
      ],
    },
  ],

  schedules: [
    { title: "tile.week.title", hint: "tile.week.hint", rows: [] },
    {
      title: "settings.everythingTitle",
      hint: "schedules.fullCardHint",
      rows: [
        { key: "schedules.whenRuns", hint: "schedules.whenRunsHint" },
        { key: "settings.catchUpMissed", hint: "settings.catchUpMissedHint" },
        { key: "schedules.hookPre", hint: "schedules.hookPreHint" },
        { key: "schedules.hookPost", hint: "schedules.hookPostHint" },
      ],
    },
    {
      title: "schedules.plans",
      hint: "schedules.plansCardHint",
      rows: [{ key: "exceptions.add" }],
    },
    { title: "schedules.offsite", rows: [{ key: "exceptions.add" }] },
    {
      title: "schedules.entries",
      hint: "schedules.entriesHint",
      rows: [{ key: "schedules.entriesButton" }],
    },
    {
      title: "schedules.order",
      hint: "schedules.orderHint",
      rows: [
        { key: "settings.restartHealthWait", hint: "settings.restartHealthWaitHint" },
        { key: "settings.restartHealthTimeoutLabel", hint: "settings.restartHealthTimeoutHint" },
      ],
    },
    {
      title: "nav.containers",
      rows: [
        { key: "settings.containerSnapshots", hint: "settings.containerSnapshotsHint" },
        { key: "settings.stacksTogether", hint: "settings.stacksTogetherHint" },
        { key: "settings.includeNewContainers", hint: "settings.includeNewContainersHint" },
        { key: "settings.updateEveryContainer", hint: "settings.updateEveryContainerHint" },
        { key: "settings.pruneImageAfterUpdate", hint: "settings.pruneImageAfterUpdateHint" },
        { key: "settings.reconcileUnraidStatus", hint: "settings.reconcileUnraidStatusHint" },
      ],
    },
    {
      title: "idle.title",
      hint: "idle.hint",
      rows: [
        { key: "unitFields.idleCpu", hint: "idle.cpuHint" },
        { key: "unitFields.idleNet" },
        { key: "unitFields.idleQuiet", hint: "idle.quietHint" },
      ],
    },
  ],

  storage: [
    {
      title: "storage.title",
      rows: [{ key: "tile.sidebar.show", hint: "tile.sidebar.showHint" }],
      body: [
        "storage.add.title",
        "storage.add.ownRclone",
        "storage.add.ownRcloneTip",
        "rclone.paste",
        "rclone.configured",
        "storage.connection",
        "storage.folder",
        "storage.credentials",
        "storage.protected",
        "storage.copy.title",
        "storage.keep.title",
        "storage.rules.title",
        "storage.streaming.title",
        "streaming.toggle",
        "streaming.servers",
        "streaming.threshold",
        "streaming.limit",
        "streaming.hold",
      ],
    },
    {
      title: "signIns.title",
      hint: "signIns.hint",
      rows: [],
      body: ["signIns.makeDefault", "signIns.test", "cloud.credSets.name", "cloud.storageClass.label"],
    },
    {
      title: "storage.flow.title",
      hint: "storage.flow.hint",
      rows: [],
      body: ["storage.flow.graph", "storage.flow.switches"],
    },
    {
      title: "repos.title",
      hint: "repos.intro",
      rows: [
        { key: "repos.name" },
        { key: "repos.location", hint: "repos.locationHint" },
      ],
    },
    {
      title: "storage.keep.title",
      rows: [{ key: "retentionPreview.title", hint: "retentionPreview.hint" }],
    },
    {
      title: "offsite.copies.title",
      hint: "settings.offsiteHint",
      rows: [...OFFSITE_TARGET_ROWS, { key: "offsite.byChoice", hint: "offsite.byChoiceHint" }],
      body: ["offsite.targets.hint", "offsite.targets.scheduleNote", "offsite.test", "offsite.replicateNow", "offsite.wizard.setup"],
    },
    {
      title: "settings.offsiteLimits",
      hint: "settings.limitHint",
      rows: [{ key: "settings.limitUpload" }, { key: "settings.limitDownload" }],
    },
  ],

  restore: [
    {
      title: "tile.restore.folders",
      hint: "tile.restore.foldersHint",
      rows: [
        { key: "settings.restoreFolder", hint: "settings.restoreFolderHint" },
        { key: "tile.restore.perSection", hint: "tile.restore.perSectionHint" },
        { key: "tile.restore.exception" },
      ],
    },
    {
      title: "settings.registriesTitle",
      hint: "settings.registriesHint",
      rows: [
        { key: "settings.registryHost" },
        { key: "settings.registryUser" },
        { key: "settings.registryToken" },
      ],
    },
    {
      title: "tile.restore.emergency",
      rows: [{ key: "recovery.title", hint: "recovery.why" }],
      body: ["tile.restore.verifyLine"],
    },
  ],

  notifications: [
    {
      title: "notify.title",
      hint: "notify.hint",
      rows: [
        { key: "notify.scheduledSummary", hint: "notify.scheduledSummaryHint" },
        { key: "notify.notifyOnUpdate", hint: "notify.notifyOnUpdateHint" },
        { key: "settings.watchdogToggle", hint: "settings.watchdogHint" },
        { key: "settings.digestToggle", hint: "settings.digestHint" },
      ],
    },
    {
      title: "notify.channelsTitle",
      hint: "notify.channelsHint",
      rows: [
        { key: "notify.add" },
        { key: "notify.on" },
        { key: "notify.name" },
        { key: "notify.unraid", hint: "notify.unraidHint" },
        { key: "notify.kindNtfy", hint: "notify.ntfyHint" },
        { key: "notify.ntfyUrl" },
        { key: "notify.gotify", hint: "notify.gotifyHint" },
        { key: "notify.gotifyUrl" },
        { key: "notify.gotifyToken" },
        { key: "notify.kindDiscord" },
        { key: "notify.kindSlack" },
        { key: "notify.matrix" },
        { key: "notify.matrixHomeserver" },
        { key: "notify.matrixToken" },
        { key: "notify.matrixRoom" },
        { key: "notify.smtp" },
        { key: "notify.smtpHost" },
        { key: "notify.smtpPort" },
        { key: "notify.smtpTls" },
        { key: "notify.smtpUser" },
        { key: "notify.smtpPass" },
        { key: "notify.smtpFrom" },
        { key: "notify.smtpTo" },
        { key: "notify.apprise", hint: "notify.appriseHint" },
        { key: "notify.appriseUrl" },
        { key: "notify.appriseTags" },
        { key: "notify.appriseUrls", hint: "notify.appriseUrlsHint" },
        { key: "notify.webhookChannel" },
        { key: "notify.webhook" },
        { key: "notify.webhookMethod" },
        { key: "notify.webhookHeaders" },
        { key: "notify.webhookBody", hint: "notify.webhookBodyHint" },
        { key: "notify.healthchecksTitle", hint: "notify.healthchecksHint" },
        { key: "notify.healthchecks", hint: "notify.healthchecksLifecycle" },
      ],
    },
  ],

  integrity: [
    {
      title: "integrity.checkTitle",
      hint: "integrity.checkHint",
      rows: [],
    },
    {
      title: "verify.autoChecks",
      rows: [
        { key: "verify.trialRestore", hint: "verify.trialRestoreHint" },
        { key: "settings.offsiteDrills", hint: "settings.offsiteDrillsHelp" },
        { key: "settings.startTest", hint: "settings.startTestHelp" },
        { key: "verify.testTarget", hint: "verify.testTargetHint" },
        { key: "verify.testTargetVM" },
        { key: "verify.subsetPct", hint: "verify.subsetPctHint" },
        { key: "verify.tamper", hint: "verify.tamperHint" },
      ],
    },
    {
      title: "anomaly.settings.title",
      hint: "anomaly.settings.hint",
      rows: [
        { key: "anomaly.settings.toggle" },
        { key: "anomaly.settings.sensitivity", hint: "anomaly.settings.sensitivityHint" },
        { key: "anomaly.settings.notifyMin", hint: "anomaly.settings.notifyHint" },
        { key: "anomaly.settings.holdToggle", hint: "anomaly.settings.holdHint" },
      ],
    },
  ],

  security: [
    {
      title: "kit.signIn",
      signInCard: "signIn",
      rows: [
        { key: "signin.password", hint: "signin.tile.password.hint" },
        { key: "signin.tile.password.change" },
        { key: "signin.tile.password.remove" },
        { key: "signin.tile.twoFactor.title", hint: "signin.tile.twoFactor.hint" },
        { key: "signin.tile.twoFactor.setUp" },
        { key: "signin.tile.passkeys.title", hint: "signin.tile.passkeys.hint" },
        { key: "signin.tile.passkeys.add" },
        { key: "signin.tile.askPassword.label", hint: "signin.tile.askPassword.when" },
        { key: "kit.requireSignIn", hint: "kit.requireSignInHint" },
        { key: "signin.address.label", hint: "signin.address.hint" },
      ],
    },
    { title: "signin.tile.sessions.title", signInCard: "sessions", hint: "signin.tile.sessions.hint", rows: [] },
    { title: "signin.tile.services.title", signInCard: "services", hint: "signin.tile.services.hint", rows: [{ key: "signin.tile.services.add" }] },
    { title: "signin.tile.accounts.title", signInCard: "accounts", hint: "signin.tile.accounts.hint", rows: [] },
    {
      title: "kit.encryption",
      signInCard: "encryption",
      hint: "kit.encryptionHint",
      rows: [
        { key: "kit.recoveryCodes", hint: "kit.recoveryCodesHint" },
        { key: "tile.crypt.toggle", hint: "tile.crypt.toggleHint" },
        { key: "recovery.title", hint: "recovery.rowHint" },
      ],
      body: ["tile.crypt.line"],
    },
  ],

  instances: [
    {
      title: "tile.instances.modules",
      hint: "tile.instances.modulesHint",
      rows: [
        { key: "instances.title", hint: "settings.fleetEnabledHint" },
        { key: "receiver.title", hint: "settings.receiverEnabledHint" },
        { key: "pull.title", hint: "settings.pullEnabledHint" },
        { key: "tile.sidebar.show", hint: "tile.sidebar.showHint" },
      ],
    },
  ],

  snapshots: [
    {
      title: "hostSnap.plans.title",
      hint: "hostSnap.plans.hint",
      rows: [
        { key: "hostSnap.plans.keep" },
        { key: "hostSnap.plans.skipAsleep", hint: "hostSnap.plans.skipAsleepHint" },
        { key: "hostSnap.create.recursive" },
      ],
    },
    {
      title: "hostSnap.title",
      rows: [{ key: "tile.sidebar.show", hint: "tile.sidebar.showHint" }],
      body: ["hostSnap.link.sub"],
    },
  ],

  pairing: [
    { title: "pairing.step1Title", rows: [], body: ["pairing.step1Body"] },
    { title: "pairing.stepOtherTitle", rows: [], body: ["pairing.step2Body"] },
    { title: "pairing.step3Title", rows: [], body: ["pairing.step3Body"] },
    {
      title: "pairing.phraseTitle",
      hint: "pairing.phraseTip",
      rows: [{ key: "pairing.wordsLabel" }, { key: "pairing.enterLabel" }, { key: "pairing.enterLabelOther" }],
    },
    {
      title: "instances.thisInstance",
      rows: [
        { key: "settings.instanceName", hint: "pairing.nameHint" },
        { key: "fortress.groupRow", hint: "fortress.groupAbout" },
      ],
    },
    {
      title: "instances.title",
      hint: "pairing.groupHint",
      rows: [{ key: "instances.fortressApps", hint: "fortress.about" }],
    },
    { title: "pairing.pendingTitle", hint: "pairing.pendingTip", rows: [] },
    {
      title: "relay.title",
      hint: "relay.hint",
      rows: [
        { key: "relay.serve", hint: "relay.serveHint" },
        { key: "relay.serveAddress" },
        { key: "relay.addressLabel", hint: "relay.addressTip" },
      ],
    },
  ],

  integrations: [
    {
      title: "mcp.title",
      hint: "mcp.hint",
      rows: [
        { key: "mcp.endpointLabel", hint: "mcp.endpointHint" },
        { key: "mcp.oauthToggle", hint: "mcp.oauthHint" },
        { key: "mcp.oauthAddressLabel", hint: "mcp.oauthAddressHint" },
        { key: "mcp.oauthConnectorLabel", hint: "mcp.oauthConnectorHint" },
      ],
    },
    {
      title: "mcp.clientsTitle",
      hint: "mcp.connectHint",
      rows: [{ key: "mcp.chooseClient" }, { key: "mcp.allowStart" }],
    },
    {
      title: "api.title",
      hint: "api.hint",
      rows: [
        { key: "api.addressLabel", hint: "api.addressHint" },
        { key: "api.labelLabel" },
        { key: "mcp.allowStart", hint: "api.allowStartHint" },
        { key: "api.newTokenTitle", hint: "mcp.showOnce" },
        { key: "api.description", hint: "api.descriptionHint" },
      ],
    },
    {
      title: "integrations.services",
      rows: [
        { key: "ha.title", hint: "ha.hint" },
        { key: "ha.enable" },
        { key: "ha.host" },
        { key: "notify.smtpPort" },
        { key: "notify.smtpUser" },
        { key: "notify.smtpPass" },
        { key: "ha.prefix", hint: "ha.prefixHint" },
        { key: "ha.tls", hint: "ha.tlsHint" },
        { key: "ha.buttons", hint: "ha.buttonsHint" },
        { key: "mdns.enable", hint: "mdns.hint" },
        { key: "settings.metricsEnable", hint: "settings.metricsHint" },
        { key: "settings.metricsToken" },
      ],
    },
    {
      title: "settings.widget",
      hint: "settings.widgetHint",
      rows: [
        { key: "settings.widgetToken", hint: "settings.widgetAccess" },
        { key: "settings.dashTile", hint: "settings.dashTileHint" },
        { key: "settings.widgetSetup" },
      ],
    },
    {
      title: "vm.ssh.title",
      hint: "vm.ssh.cardHint",
      rows: [
        { key: "vm.ssh.host", hint: "vm.ssh.hostHint" },
        { key: "vm.ssh.keyLabel", hint: "vm.ssh.keyHint" },
        { key: "settings.widgetSetup" },
      ],
    },
  ],

  apps: [
    {
      title: "apps.phone.title",
      hint: "apps.phone.hint",
      rows: [],
    },
    {
      title: "apps.parleyport.title",
      hint: "apps.parleyport.hint",
      rows: [],
    },
    {
      title: "apps.widget.title",
      hint: "apps.widget.cardHint",
      rows: [{ key: "settings.dashTile", hint: "settings.dashTileHint" }],
    },
  ],

  system: [
    {
      title: "settingsCopies.title",
      rows: [
        { key: "settingsIO.exportButton" },
        { key: "settingsIO.importButton" },
        { key: "settingsTransfer.passwordOpen" },
        { key: "kit.copiesLocked", hint: "kit.copiesLockedHint" },
        { key: "settingsIO.previewCredentials" },
      ],
    },
    {
      title: "tile.system.performance",
      hint: "tile.system.performanceHint",
      rows: [
        { key: "unitFields.cacheLimit", hint: "settings.cacheHint" },
        { key: "unitFields.cores", hint: "settings.coresHint" },
        { key: "unitFields.memory", hint: "settings.memoryHint" },
      ],
    },
  ],

  info: [
    {
      title: "about.version",
      rows: [{ key: "tile.info.check" }, { key: "whatsNew.title", hint: "whatsNew.hint" }, { key: "whatsNew.markAll" }, { key: "whatsNew.showAll" }],
    },
    { title: "tile.info.components", rows: [], body: ["tile.info.resticHint", "tile.info.rcloneHint", "tile.info.yggdrasilHint", "tile.info.ageHint", "tile.info.adiantumHint", "tile.info.parleyportHint"] },
    {
      title: "tile.info.help",
      hint: "tile.info.helpHint",
      rows: [{ key: "tile.info.manual" }, { key: "tile.info.bugReport" }],
      body: ["about.report"],
    },
    { title: "about.title", rows: [], body: ["about.body"] },
  ],
};
