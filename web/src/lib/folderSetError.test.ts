import { describe, expect, it } from "vitest";
import { folderSetError } from "./folderSetError";
import { en, type TranslationKey } from "./i18n";

const t = (key: TranslationKey) => en[key];
const server = "invalid path: must be a relative subpath under the host mount";

describe("folderSetError", () => {
  it("speaks of a folder on this computer in the desktop app", () => {
    const invalid = folderSetError(t, { ok: false, error: server, code: "set-path-invalid" }, true);
    const missing = folderSetError(t, { ok: false, error: server, code: "set-path-missing" }, true);
    for (const text of [invalid, missing]) {
      expect(text).toContain("this computer");
      expect(text).not.toContain("host mount");
      expect(text).toContain(en["folder.browseTitle"]);
    }
    expect(invalid).not.toBe(missing);
  });

  it("says in the desktop app that a folder inside its storage location cannot be backed up", () => {
    const res = { ok: false, error: "the folder lies inside the repository its backups go to", code: "set-inside-repo" };
    expect(folderSetError(t, res, true)).toBe(en["files.setInsideRepoDesktop"]);
  });

  it("keeps the server's own words on a server", () => {
    expect(folderSetError(t, { ok: false, error: server, code: "set-path-invalid" }, false)).toBe(server);
  });

  it("keeps any other refusal as the server words it", () => {
    expect(folderSetError(t, { ok: false, error: "a file set with this name already exists" }, true)).toBe(
      "a file set with this name already exists"
    );
    expect(folderSetError(t, { ok: false }, true)).toBe(en["settings.error"]);
  });
});
