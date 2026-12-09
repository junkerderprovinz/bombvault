import { describe, expect, it } from "vitest";
import { folderSetError } from "./folderSetError";
import { de, en, type TranslationKey } from "./i18n";
import { isolateLtr } from "./ltrFragments";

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

  it("asks in the desktop app for a folder on a drive instead of a Windows or network path", () => {
    const onDrive = folderSetError(t, { ok: false, error: "x", code: "location-not-on-drive" }, true);
    const share = folderSetError(t, { ok: false, error: "x", code: "location-network-share" }, true);
    expect(onDrive).toBe(en["files.notOnDriveDesktop"].replace("{browse}", en["folder.browseTitle"]));
    expect(share).toBe(en["files.networkShareDesktop"]);
  });

  it("names the path to enter instead of a full path, in the desktop app and on a server", () => {
    const res = { ok: false, error: server, code: "set-path-invalid", suggest: "C/Users/anna/Docs" };
    const path = isolateLtr("C/Users/anna/Docs");
    expect(folderSetError(t, res, true)).toBe(en["files.pathAbsoluteToDesktop"].replace("{path}", path).replace("{browse}", en["folder.browseTitle"]));
    expect(folderSetError(t, res, false)).toBe(en["files.pathAbsoluteTo"].replace("{path}", path));
    const german = (key: TranslationKey) => de[key];
    expect(folderSetError(german, res, false)).toContain("gib also");
    expect(folderSetError(german, res, false)).toContain(path);
  });

  it("words a section without a storage location in the page's language", () => {
    const res = { ok: false, error: "Folders has no storage location yet.", code: "no-location" };
    const german = (key: TranslationKey) => de[key];
    expect(folderSetError(german, res, true)).toBe(de["apiError.noLocation"]);
    expect(folderSetError(german, res, false)).toBe(de["apiError.noLocation"]);
  });

  it("says which names a set takes and offers one made from the name typed", () => {
    const res = { ok: false, error: "invalid file set name", code: "set-name-invalid" };
    const german = (key: TranslationKey) => de[key];
    expect(folderSetError(german, res, true, "Quelle Daten")).toBe(de["files.nameInvalidTry"].replace("{name}", isolateLtr("Quelle-Daten")));
    expect(folderSetError(t, res, false, "Übersicht")).toBe(en["files.nameInvalidTry"].replace("{name}", isolateLtr("Uebersicht")));
    expect(folderSetError(t, res, false, "§§")).toBe(en["files.nameInvalid"]);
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
