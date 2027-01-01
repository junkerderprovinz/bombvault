// The name a run's kind carries wherever runs are listed: the run history, the
// error panel and the activity log's type filter.

import type { TranslationKey, useT } from "./i18n";

type T = ReturnType<typeof useT>["t"];

/** What happens to the key of the backups is recorded as a run of one of
 *  these kinds on a target of its own. */
export const KEY_RUN_KIND: Record<string, TranslationKey> = {
  keyread: "run.kindKeyRead",
  keyadopt: "run.kindKeyAdopt",
  keysignins: "run.kindKeySignIns",
  keysettings: "run.kindKeySettings",
  keyundo: "run.kindKeyUndo",
};

/** The kind of work a run did, in the reader's language. An unknown kind from a
 *  newer backend shows its raw literal rather than a wrong label. */
export function runKindLabel(t: T, kind: string): string {
  switch (kind) {
    case "backup":
      return t("run.kindBackup");
    case "restore":
      return t("run.kindRestore");
    case "update":
      return t("run.kindUpdate");
    case "prune":
      return t("activityLog.typePrune");
    case "verify":
      return t("activityLog.typeVerify");
    case "repair":
      return t("run.kindRepair");
    case "offsite":
      return t("activityLog.typeOffsite");
    case "drill":
      return t("activityLog.jobDrill");
    case "drdrill":
      return t("run.kindDRDrill");
    case "tamper":
      return t("activityLog.jobTamper");
    case "pull":
      return t("activityLog.jobPull");
    case "replica":
      return t("zfs.replica.title");
    case "export":
      return t("run.kindExport");
    case "import":
      return t("run.kindImport");
    case "dbdump":
      return t("run.kindDbDump");
    case "dbdumpsave":
      return t("run.kindDbDumpSave");
    case "dbimport":
      return t("run.kindDbImport");
    case "keydeposit":
      return t("run.kindKeyDeposit");
    case "keyrenew":
      return t("run.kindKeyRenew");
    case "keywithdraw":
      return t("run.kindKeyWithdraw");
    case "keycode":
      return t("run.kindKeyCode");
    case "keykeep":
      return t("run.kindKeyKeep");
    case "keygone":
      return t("run.kindKeyGone");
    case "keydrop":
      return t("run.kindKeyDrop");
    case "keyask":
      return t("run.kindKeyAsk");
    case "keyallow":
      return t("run.kindKeyAllow");
    case "keyrefuse":
      return t("run.kindKeyRefuse");
    case "keyrelease":
      return t("run.kindKeyRelease");
    case "opened":
      return t("run.kindOpened");
    default:
      return KEY_RUN_KIND[kind] ? t(KEY_RUN_KIND[kind]) : kind;
  }
}
