// The two backups a person starts by hand, shared by every place that offers
// them so each one refuses, warns and reports the same way.

import { ApiError, backupEverythingNow, type BackupItem, type OkEnvelope } from "./api";
import { ENTRY_KIND } from "./backupEntry";
import type { TranslationKey } from "./i18n";

type Push = (message: string, severity?: "success" | "warn" | "fail") => void;
type T = (key: TranslationKey, n?: number) => string;

// A coded refusal says why the entry cannot go at all, except the one for a
// section another task holds, which ends by itself like a running batch.
export function refusedAsBusy(err: unknown, res?: OkEnvelope): boolean {
  if (err instanceof ApiError) {
    return err.status === 409 && (!err.code || err.code === "domain-busy" || err.code === "offsite-busy" || err.code === "batch-busy" || err.code === "replica-busy");
  }
  return !!res && !res.ok && (res.error ?? "").toLowerCase().includes("already running");
}

/** startEntryBackup starts the backup of one entry and reports a refusal. A
 *  start that went through reports on the entry's own row. It returns whether
 *  the backup started. */
export async function startEntryBackup(item: BackupItem, push: Push, t: T): Promise<boolean> {
  let res: OkEnvelope | undefined;
  let thrown: unknown;
  try {
    res = await ENTRY_KIND[item.kind].backup(item.key);
  } catch (err) {
    thrown = err;
  }
  if (res?.ok) return true;
  const message = thrown instanceof Error ? thrown.message : res?.error;
  push(message ?? t("containers.backupStartFailed"), refusedAsBusy(thrown, res) ? "warn" : "fail");
  return false;
}

/** startFullBackup starts the backup of every section in turn. */
export async function startFullBackup(push: Push, t: T): Promise<void> {
  try {
    const res = await backupEverythingNow();
    if (res.ok) push(t("settings.everythingStarted"), "success");
    else push(res.error ?? t("containers.backupStartFailed"), "fail");
  } catch (err) {
    if (err instanceof ApiError && err.status === 409) push(t("settings.everythingAlreadyRunning"), "warn");
    else push(err instanceof Error ? err.message : t("containers.backupStartFailed"), "fail");
  }
}
