// Gaps the parity test cannot see. A value still identical to English is
// keyed and placeholdered correctly, yet untranslated, and only a reader of that
// language notices. Two en keys holding the same sentence are maintained twice
// and drift apart the first time one is edited. A German string can name a
// thing differently from the rest of the German UI. The checks fail rather than
// warn, and every exception sits on an allow-list.
import { describe, expect, it } from "vitest";
import { de, en } from "./i18n";
import { allLocales as locales } from "./localesForTests";

/**
 * SAME_AS_EN_IS_FINE lists values that are legitimately identical to English:
 * product names, units, protocol names and loanwords. It is keyed by key rather
 * than by language, because a term that stays English in Dutch usually does in
 * Danish too.
 */
const SAME_AS_EN_IS_FINE = new Set<string>([
  // Literal input a user types or pastes. Translating a file path or a key
  // sample would make the example wrong, not localised.
  "excludes.placeholder",
  "export.encrypt.recipientsPlaceholder",
  "fleet.mesh.dockerRun",

  // Nothing but placeholders and punctuation once the tokens are removed, so
  // there is no prose to translate.
  "activityLog.lineOther",
  "anomaly.figure",
  "cadence.fmtCron",
  "placement.flow",
  "removeEverywhere.failed",
  "removeEverywhere.place",
  "storage.keep.pruneNowSection",
  "dbdump.versionLabel",
  "zfs.safety.row",

  // Protocol and product names every locale writes in Latin script. Each also
  // appears untranslated in the locales' own surrounding prose.
  "notify.webhook",
  "notify.appriseUrl",
  "notify.matrixHomeserver",
  "notify.healthchecks",
  "notify.smtp",
  "zfs.connection.version",
  // The relay container's name as the Community Apps list it, which is what
  // a reader searches for there.
  "relay.containerName",
  "apps.widget.title",
  "ha.title",
  // Apple's own name for the account an iCloud remote signs in with.
  "dest.field.apple_id",
  // Unraid's own name for its app store, which every locale leaves as Unraid
  // itself writes it.
  "launcher.appsUnraidSub",

  // "Containers" is the word el and he use in their own nav entry. Consistency
  // within the language decides, not whether the string looks English.
  "stack.members",

  // "direct" reads the same in fr, nl and ro as in English.
  "placement.homeDirect",
]);

/**
 * The strings of the desktop node's screens, which every locale shows in
 * English until their wording is settled together with the screens. They are
 * then translated in one pass and leave this list.
 */
const AWAITING_TRANSLATION = new Set<string>([
  "settingsIO.problem.password",
  "files.pathAbsoluteTo",
  "files.pathAbsoluteToDesktop",
  "nodes.step.kind",
  "nodes.kindIntro",
  "nodes.kindServer",
  "nodes.kindServerText",
  "nodes.kindComputer",
  "nodes.kindComputerText",
  "nodes.kindServerBombVault",
  "nodes.kindZfs",
  "nodes.kindZfsText",
  "nodes.awayWarning",
  "nodes.computerStartAtTip",
  "nodes.fig.lastBackup",
  "nodes.fig.waiting",
  "nodes.wait.battery",
  "nodes.wait.metered",
  "nodes.wait.paused",
  "nodes.wait.unreachable",
  "nodes.waitTip.battery",
  "nodes.waitTip.metered",
  "nodes.waitTip.paused",
  "nodes.waitTip.unreachable",
  "nodes.restoreFrom",
  "nodes.tip",
  "nodes.notAdopted",
  "nodes.step.phrase",
  "nodes.step.plan",
  "nodes.joinComputer",
  "nodes.joinServer",
  "nodes.phraseHidden",
  "nodes.phraseNone",
  "nodes.phraseNeedsPassword",
  "nodes.waitingForComputer",
  "nodes.waitingForServer",
  "nodes.joined",
  "nodes.planHere",
  "nodes.planHereTip",
  "nodes.planHereComputerTip",
  "nodes.planOffNote",
  "nodes.planStop",
  "nodes.planStopAsk",
  "nodes.fig.plan",
  "nodes.ownPlan",
  "nodes.rejoin",
  "nodes.rejoinIntro",
  "desktop.joinIntro",
  "desktop.joined",
  "desktop.leave",
  "desktop.leaveAsk",
  "desktop.plannedByServer",
  "desktop.plansItself",
  "desktop.restoreWhere",
  "settingsIO.includeCredsDesktop",
  "settingsIO.credsWarningDesktop",
  "desktop.restoreList",
  "desktop.restoreEmpty",
  "desktop.emergencyLink",
  "desktop.folderPlan",
  "desktop.folderPlanHint",
  "desktop.ownPlanHint",
  "desktop.copyPlan",
  "desktop.copyPlanHint",
  "desktop.catchUpHint",
  "desktop.navBackup",
  "backups.add.hintDesktop",
  "backups.add.hintDesktopFolders",
  "backups.add.folderHere",
  "backups.add.disk",
  "backups.add.diskLine",
  "files.pathHintDesktop",
  "files.pathInvalidDesktop",
  "files.pathNotFoundDesktop",
  "files.setInsideRepoDesktop",
  "files.notOnDriveDesktop",
  "files.networkShareDesktop",
  "runReason.repoLeftOut",
  "runReason.setFolderGoneDesktop",
  "runReason.repoGoneDesktop",
  "runReason.repoWentAway",
  "runReason.repoLeft",
  "repos.locationNotOnDriveDesktop",
  "repos.locationNetworkShareDesktop",
  "schedule.pausedHintDesktop",
  "tile.info.autoRefusedContainer",
  "tile.info.autoRefusedDesktop",
]);
const awaitingTranslation = (key: string) => key.startsWith("desk.") || AWAITING_TRANSLATION.has(key);

/** A value nobody would translate: a unit, a number, a protocol, a symbol. */
function isUntranslatable(value: string): boolean {
  const v = value.trim();
  if (v.length <= 3) return true; // "OK", "ID", "%", "s"
  if (!/[a-z]/i.test(v)) return true; // digits, punctuation, symbols only
  // A single token with no spaces that looks like an identifier or protocol:
  // "restic", "rclone", "WebDAV", "S3", "SFTP", "BombVault".
  if (!/\s/.test(v)) return true;
  return false;
}

describe("translations are actually translated", () => {
  // Latin-script languages share much vocabulary with English. In a Cyrillic,
  // Greek, Hebrew, Arabic, CJK or Thai locale a Latin sentence is always a gap.
  const NON_LATIN = ["ar", "bg", "el", "fa", "he", "hi", "ja", "ko", "ru", "sr", "th", "uk", "zh"];

  it.each(NON_LATIN)("%s does not leave English sentences in place", (code) => {
    const table = locales[code as keyof typeof locales] as Record<string, string>;
    expect(table, `no table for ${code}`).toBeTruthy();
    const leaks: string[] = [];
    for (const [key, value] of Object.entries(en)) {
      if (SAME_AS_EN_IS_FINE.has(key) || awaitingTranslation(key)) continue;
      if (typeof value !== "string" || typeof table[key] !== "string") continue;
      if (table[key] !== value) continue;
      if (isUntranslatable(value)) continue;
      leaks.push(`${key}: ${JSON.stringify(value.slice(0, 60))}`);
    }
    expect(
      leaks,
      `${code} carries English sentences verbatim. Translate them, or add the key to ` +
        "SAME_AS_EN_IS_FINE with a reason if it is genuinely the same word in this language.",
    ).toEqual([]);
  });
});

describe("placement text is not left in English", () => {
  // Every locale is checked here, not just the non-Latin ones above, because
  // a Latin-script locale can leave English text in place just as easily.
  const FAMILIES = ["placementCode.", "timeline.", "offsiteRemoval.", "placement."];
  const codes = Object.keys(locales).filter((c) => c !== "en");

  it.each(codes)("%s translates its placement text", (code) => {
    const table = locales[code as keyof typeof locales] as Record<string, string>;
    const leaks: string[] = [];
    for (const [key, value] of Object.entries(en)) {
      if (typeof value !== "string") continue;
      if (!FAMILIES.some((family) => key.startsWith(family))) continue;
      if (SAME_AS_EN_IS_FINE.has(key)) continue;
      if (typeof table[key] !== "string") continue;
      if (table[key] !== value) continue;
      if (isUntranslatable(value)) continue;
      leaks.push(`${key}: ${JSON.stringify(value.slice(0, 60))}`);
    }
    expect(
      leaks,
      `${code} leaves placement text identical to English. Translate it, or add the key to ` +
        "SAME_AS_EN_IS_FINE with a reason.",
    ).toEqual([]);
  });
});

describe("no sentence lives in two keys", () => {
  // English alone cannot decide this. containers.restoreSelected and
  // vms.restoreSelected differ in five locales because of noun gender (Galician
  // "os seleccionados" and "as seleccionadas"), and cloud.secretSet,
  // receiver.appKeyKeep and fleet.tokenKeep differ in every other language. So
  // a pair counts only when it is identical in English and in every locale
  // that carries both; anything else is two sentences English happens to
  // collapse.
  const TABLES = Object.entries(locales) as [string, Record<string, string>][];

  it("keeps a genuinely shared sentence to one key", () => {
    const byValue = new Map<string, string[]>();
    for (const [key, value] of Object.entries(en)) {
      if (typeof value !== "string") continue;
      const v = value.trim();
      // Short labels repeat legitimately across unrelated controls; the drift
      // risk lives in the long, distinctive ones.
      if (v.length < 25) continue;
      byValue.set(v, [...(byValue.get(v) ?? []), key]);
    }

    const dupes: string[] = [];
    for (const [value, keys] of byValue) {
      if (keys.length < 2) continue;
      // Identical in every table that has more than one of them, or it is a
      // distinction some language is making.
      const differsSomewhere = TABLES.some(([, table]) => {
        const present = keys.map((k) => table[k]).filter((v) => typeof v === "string");
        return present.length > 1 && new Set(present).size > 1;
      });
      if (differsSomewhere) continue;
      dupes.push(`${keys.join(" + ")} -> ${JSON.stringify(value.slice(0, 70))}`);
    }

    expect(
      dupes,
      "These keys hold the same sentence in EVERY language, so it is maintained " +
        "in several places and will drift. Point one at the other.",
    ).toEqual([]);
  });
});

describe("German keeps one name for each thing", () => {
  // A dialog that switches between Sicherung and Backup, or Snapshot and
  // Schnappschuss, reads like a different action. Backup survives only in the
  // plugin's name and in a setting's name.
  it("calls a backup a Sicherung and a snapshot a Snapshot", () => {
    const fixedNames = /Appdata\.Backup|BACKUP_/g;
    const odd = Object.entries(de)
      .filter(([, value]) => /Schnappschuss/.test(value) || /Backup/.test(value.replace(fixedNames, "")))
      .map(([key, value]) => `${key}: ${value}`);
    expect(odd).toEqual([]);
  });

  it("calls a backed-up thing an Eintrag, a domain a Bereich and a destination a Speicherort", () => {
    // These two speak of elements on the screen, not of entries.
    const screenElements = new Set(["settings.discoHint", "settings.rainbowReactiveHint"]);
    const odd = Object.entries(de)
      .filter(([key]) => !screenElements.has(key))
      .filter(([, value]) => /Domäne|\bElement|Off-site-Ziel|Ablage/.test(value))
      .map(([key, value]) => `${key}: ${value}`);
    expect(odd).toEqual([]);
  });
});

describe("a hint names a settings page as the column does", () => {
  const pageKeys: Record<string, keyof typeof en> = {
    General: "settings.tab.general",
    Look: "settings.tab.look",
    Schedule: "settings.schedule",
    "Storage locations": "storage.title",
    Restore: "activityLog.typeRestore",
    Notifications: "settings.tab.notifications",
    Verify: "activityLog.typeVerify",
    Security: "settings.tab.security",
    Instances: "instances.title",
    Pairing: "pairing.title",
    Integrations: "settings.tab.integrations",
    Apps: "settings.tab.apps",
    System: "settings.tab.system",
    Info: "activityLog.glyphInfo",
  };
  // Windows has a Settings app with a System page of its own, and ChatGPT's
  // settings have an Apps page.
  const notBombVault = new Set(["mcp.keyEnvTip", "mcp.certEnvTip", "mcp.setupChatGPT"]);

  it("uses each language's own page name wherever English says Settings, Page", () => {
    const wrong: string[] = [];
    for (const [key, value] of Object.entries(en)) {
      if (notBombVault.has(key)) continue;
      const pages = [...value.matchAll(/Settings, (Storage locations|[A-Z][A-Za-z-]+)/g)]
        .map((m) => m[1])
        .filter((p) => p in pageKeys);
      for (const [code, table] of Object.entries(locales)) {
        const local = table[key as keyof typeof en];
        if (!local) continue;
        for (const page of pages) {
          const name = table[pageKeys[page]] ?? en[pageKeys[page]];
          if (!local.includes(name)) wrong.push(`${code} ${key}: names ${page} without "${name}"`);
        }
      }
    }
    expect(wrong).toEqual([]);
  });
});
