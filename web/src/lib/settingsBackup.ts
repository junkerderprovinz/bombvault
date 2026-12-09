import { BackupPasswordError } from "@glimstone/core";
import type { OkEnvelope } from "./api";
import type { useT } from "./i18n";
import { importProblemText, type ImportProblem } from "./importProblems";
import { placementErrorText } from "./placementCodes";

type T = ReturnType<typeof useT>["t"];

/** settingsLocked tells a settings file locked with a password, an armored age file, from a plain one. */
export function settingsLocked(text: string): boolean {
  return text.trimStart().startsWith("-----BEGIN AGE ENCRYPTED FILE-----");
}

/** importFailure is what a refused import rejects with: the card asks for the
 *  password again on a BackupPasswordError and shows any other message. */
export function importFailure(t: T, lang: string, res: OkEnvelope & ImportProblem): Error {
  if (res.code === "import-password") return new BackupPasswordError(res.error);
  return new Error(importProblemText(t, lang, res) ?? placementErrorText(t, lang, res, "settingsIO.importFailed"));
}
