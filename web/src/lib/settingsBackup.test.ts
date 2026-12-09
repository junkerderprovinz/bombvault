import { isBackupPasswordError } from "@glimstone/core";
import { describe, expect, it } from "vitest";
import { en, type TranslationKey } from "./i18n";
import { importFailure, settingsLocked } from "./settingsBackup";

const t = (key: TranslationKey) => en[key];

describe("settings backup", () => {
  it("tells a file locked with a password from a plain one", () => {
    expect(settingsLocked("-----BEGIN AGE ENCRYPTED FILE-----\nYWdl\n-----END AGE ENCRYPTED FILE-----\n")).toBe(true);
    expect(settingsLocked("\n  -----BEGIN AGE ENCRYPTED FILE-----\n")).toBe(true);
    expect(settingsLocked('{"schemaVersion": 1}')).toBe(false);
  });

  it("asks for the password again when the one given does not open the file", () => {
    const e = importFailure(t, "en", { ok: false, code: "import-password", error: "wrong" });
    expect(isBackupPasswordError(e)).toBe(true);
  });

  it("says in words why any other import was refused", () => {
    const e = importFailure(t, "en", { ok: false, code: "import-unreadable", error: "malformed" });
    expect(isBackupPasswordError(e)).toBe(false);
    expect(e.message).toBe(en["settingsIO.problem.unreadable"]);
  });
});
