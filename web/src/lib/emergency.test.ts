import { describe, expect, it } from "vitest";

import type { EmergencyPlace, EmergencySession, EmergencyState } from "./api";
import {
  lossText,
  isStop,
  nextStep,
  placeAdvice,
  placeName,
  problemPlaces,
  recoveryCodeComplete,
  recoveryCodeShown,
  refusalText,
  selfBackupPlace,
  sessionKeyInUse,
  settingsOfPlaces,
  signInKind,
  takenOver,
  type Stop,
} from "./emergency";
import { countText, en, type TranslationKey } from "./i18n";

const t = (key: TranslationKey, n?: number) => (n === undefined ? en[key] : countText(en[key], "en", n));

function place(over: Partial<EmergencyPlace>): EmergencyPlace {
  return { kind: "local", location: "/mnt/user/backups/containers", state: "readable", ...over };
}

function state(over: Partial<EmergencyState>): EmergencyState {
  return { backupKey: "own", undoable: false, ...over };
}

const session = (over: Partial<EmergencySession> = {}): EmergencySession => ({
  id: "s1",
  source: "kit",
  kit: {},
  encrypted: true,
  places: [],
  expiresAt: 0,
  cloudSignIn: false,
  rcloneConfig: false,
  replaces: { cloudSignIn: false, rcloneConfig: false },
  setUp: false,
  ...over,
});

describe("refusalText", () => {
  it("is the sentence of a code this client knows", () => {
    expect(refusalText(t, "kit-sealed", "this recovery kit is sealed with your age key")).toBe(en["emergency.code.kit-sealed"]);
    expect(refusalText(t, "password-no-key", "this password opens the repository")).toBe(en["emergency.code.password-no-key"]);
    expect(refusalText(t, "settings-other-key", undefined)).toBe(en["emergency.code.settings-other-key"]);
  });

  it.each(["deposit-none", "release-declined", "release-limit", "deposit-version", "deposit-code-shape", "deposit-code", "member-gone", "member-silent", "keeper-too-old"] as const)(
    "has a sentence for a request in the group that was refused as %s",
    (code) => {
      expect(refusalText(t, code, "what the server said")).toBe(en[`emergency.code.${code}`]);
    }
  );

  it("is what the server said for a code it does not know, and a plain failure without either", () => {
    expect(refusalText(t, "kit-from-the-future", "the kit is from the future")).toBe("the kit is from the future");
    expect(refusalText(t, undefined, undefined)).toBe(en["settings.error"]);
  });
});

describe("a typed recovery code", () => {
  it("is shown in four groups of five, in upper case", () => {
    expect(recoveryCodeShown("abcdefghjkmnpqrstvwx")).toBe("ABCDE-FGHJK-MNPQR-STVWX");
    expect(recoveryCodeShown(" abcde fghjk\tmnpqr--stvwx ")).toBe("ABCDE-FGHJK-MNPQR-STVWX");
  });

  it("is grouped while it is typed and cut where a code ends", () => {
    expect(recoveryCodeShown("")).toBe("");
    expect(recoveryCodeShown("abc")).toBe("ABC");
    expect(recoveryCodeShown("abcdef")).toBe("ABCDE-F");
    expect(recoveryCodeShown("abcdefghjkmnpqrstvwxyz")).toBe("ABCDE-FGHJK-MNPQR-STVWX");
  });

  it("is complete with twenty letters and digits, however they are spaced", () => {
    expect(recoveryCodeComplete("ABCDE-FGHJK-MNPQR-STVW")).toBe(false);
    expect(recoveryCodeComplete("abcde fghjk mnpqr stvwx")).toBe(true);
    expect(recoveryCodeComplete("ABCDE-FGHJK-MNPQR-STVW!")).toBe(false);
  });
});

describe("placeName", () => {
  it("names the section of a place and whether it is the local or the off-site one", () => {
    expect(placeName(t, place({ domain: "containers" }))).toBe(`${en["nav.containers"]} · ${en["source.local"]}`);
    expect(placeName(t, place({ domain: "vms", kind: "offsite", location: "rest:https://box/vms" }))).toBe(
      `${en["nav.vms"]} · ${en["source.offsite"]}`
    );
  });

  it("names a named repository and a destination by what the old install called them", () => {
    expect(placeName(t, place({ kind: "named", name: "Photos on B2", location: "s3:b2/photos" }))).toBe("Photos on B2");
    expect(placeName(t, place({ kind: "destination", name: "Storage Box", domain: "files", location: "rclone:box:files" }))).toBe(
      `Storage Box · ${en["nav.files"]}`
    );
  });

  it("names a shared repository by the server that holds it", () => {
    expect(placeName(t, place({ kind: "shared", name: "Atlas", location: "rest:http://atlas:8001/shared" }))).toBe(
      en["emergency.placeShared"].replace("{name}", "Atlas")
    );
  });

  it("falls back to the address of a place that was typed", () => {
    expect(placeName(t, place({ location: "backups/old" }))).toBe("backups/old");
  });
});

describe("placeAdvice", () => {
  it("has nothing to say about a place that opened", () => {
    expect(placeAdvice(t, place({}), "kit")).toBeUndefined();
  });

  it("names the folder that was looked for, or says that there was none to look for", () => {
    expect(placeAdvice(t, place({ state: "missing", folder: "old/vms" }), "kit")).toBe(en["emergency.place.missingDo"].replace("{folder}", "old/vms"));
    expect(placeAdvice(t, place({ state: "missing" }), "kit")).toBe(en["emergency.place.missingOutside"]);
    expect(placeAdvice(t, place({ state: "missing", kind: "offsite", location: "rest:http://box/tower" }), "typed")).toBe(
      en["emergency.place.missingRemote"]
    );
  });

  it("tells a wrong password from the key of another server", () => {
    expect(placeAdvice(t, place({ state: "wrong-key" }), "typed")).toBe(en["emergency.place.wrong-passwordDo"]);
    expect(placeAdvice(t, place({ state: "wrong-key" }), "kit")).toBe(en["emergency.place.wrong-keyDo"]);
  });

  it.each([
    ["unreachable", "emergency.place.unreachableDo"],
    ["sign-in", "emergency.place.sign-inDo"],
  ] as const)("says what to do about a place that answered %s", (answered, key) => {
    expect(placeAdvice(t, place({ state: answered }), "typed")).toBe(en[key]);
  });
});

describe("signInKind", () => {
  it.each([
    ["s3:https://s3.example/bucket", "s3"],
    [" B2:bucket:path", "b2"],
    ["rest:https://box:8000/tower", "rest"],
    ["rest:https://bv:secret@box:8000/tower", null],
    ["sftp:user@box:/backups", null],
    ["rclone:box:bombvault", null],
    ["user/bombvault", null],
  ])("of %s is %s", (address, kind) => {
    expect(signInKind(address)).toBe(kind);
  });
});

describe("settingsOfPlaces", () => {
  it("points each section at the folder and the address its kit names", () => {
    expect(
      settingsOfPlaces([
        place({ domain: "containers", folder: "old/containers" }),
        place({ domain: "containers", kind: "offsite", location: "rest:https://box/containers" }),
        place({ domain: "config", folder: "old/config" }),
        place({ domain: "zfs", kind: "offsite", location: "s3:b2/zfs", state: "sign-in" }),
      ])
    ).toEqual({
      containersPath: "old/containers",
      containersOffsite: "rest:https://box/containers",
      configPath: "old/config",
      zfsOffsite: "s3:b2/zfs",
    });
  });

  it("points a section's copies at the folder of a disk", () => {
    expect(
      settingsOfPlaces([place({ domain: "files", kind: "offsite", location: "/media/usb/files", folder: "media/usb/files" })])
    ).toEqual({ filesOffsite: "media/usb/files" });
  });

  it("leaves out a local place outside the mount and what belongs to no section", () => {
    expect(
      settingsOfPlaces([
        place({ domain: "vms", location: "/mnt/disks/usb/vms" }),
        place({ kind: "named", name: "Photos", location: "s3:b2/photos" }),
        place({ kind: "destination", domain: "files", name: "Box", location: "rclone:box:files" }),
        place({ domain: "someday", folder: "old/someday" }),
      ])
    ).toEqual({});
  });

  it("prefers the place that opened where two hold one section", () => {
    expect(
      settingsOfPlaces([
        place({ domain: "containers", folder: "user/bombvault/container" }),
        place({ domain: "containers", folder: "user/bombvault/containers", state: "wrong-key" }),
      ])
    ).toEqual({ containersPath: "user/bombvault/container" });
  });

  it("keeps an own folder that lies at a remote address", () => {
    expect(settingsOfPlaces([place({ domain: "files", location: "rest:http://box:8000/files" })])).toEqual({
      filesPath: "rest:http://box:8000/files",
    });
  });
});

describe("selfBackupPlace", () => {
  const dead = place({ domain: "config", location: "/host/user/old/config", folder: "old/config", state: "missing" });
  const inLocation = place({ domain: "config", kind: "destination", name: "Box", location: "rest:http://box/selfbackup" });

  it("is the place the key opened", () => {
    expect(selfBackupPlace([dead, inLocation])).toEqual({ source: "offsite", at: "rest:http://box/selfbackup" });
  });

  it("prefers a local folder the key opened", () => {
    expect(selfBackupPlace([inLocation, { ...dead, state: "readable" }])).toEqual({ source: "local", at: "old/config" });
  });

  it("reads an own folder in a storage location as an off-site copy", () => {
    expect(selfBackupPlace([place({ domain: "config", location: "rest:http://box/config" })])).toEqual({
      source: "offsite",
      at: "rest:http://box/config",
    });
  });

  it("is none while no place of it opened", () => {
    expect(selfBackupPlace([dead, { ...inLocation, state: "sign-in" }])).toBeUndefined();
    expect(selfBackupPlace([place({ domain: "files", location: "rest:http://box/files" })])).toBeUndefined();
  });
});

describe("problemPlaces", () => {
  it("leaves out a place whose section opened elsewhere", () => {
    const lost = place({ domain: "vms", folder: "old/vms", state: "missing" });
    const named = place({ kind: "named", name: "Photos", state: "unreachable" });
    expect(
      problemPlaces([
        place({ domain: "containers", folder: "old/containers", state: "missing" }),
        place({ domain: "containers", kind: "offsite", location: "rest:https://box/containers" }),
        lost,
        named,
      ])
    ).toEqual([lost, named]);
  });
});

describe("nextStep", () => {
  const local = place({ domain: "containers", folder: "old/containers" });
  const remote = place({ domain: "vms", kind: "offsite", location: "rclone:box:vms", state: "sign-in" });
  const next = (over: Partial<EmergencySession>, ctx: { agreed?: Stop[]; signInsSaved?: boolean; reopening?: boolean } = {}) =>
    nextStep(state({ session: session({ places: [local], ...over }) }), {
      agreed: new Set(ctx.agreed),
      signInsSaved: ctx.signInsSaved ?? false,
      reopening: ctx.reopening ?? false,
    });

  it("takes the key over and brings the settings back without asking on a new server", () => {
    expect(next({})).toBe("adopt");
    expect(next({ refusal: "adopt-same-key" })).toBe("bring-back");
  });

  it("asks before it replaces anything of a server that is set up, also under its own key", () => {
    expect(next({ setUp: true })).toBe("set-up");
    expect(next({ setUp: true, refusal: "adopt-same-key" })).toBe("set-up");
    expect(next({ setUp: true, places: [local, remote], cloudSignIn: true })).toBe("set-up");
    expect(next({ setUp: true }, { agreed: ["set-up"] })).toBe("adopt");
  });

  it("goes no further on a server with backups of its own, whatever was agreed to", () => {
    expect(next({ setUp: true, refusal: "adopt-own-backups" }, { agreed: ["set-up", "places"] })).toBe("own-backups");
  });

  it("saves the kit's sign-ins by itself unless they replace some of this server", () => {
    const carried = { places: [local, remote], rcloneConfig: true };
    expect(next(carried)).toBe("save-sign-ins");
    expect(next({ ...carried, replaces: { cloudSignIn: false, rcloneConfig: true } })).toBe("replace-sign-ins");
    expect(next(carried, { signInsSaved: true })).toBe("sign-in");
    expect(next({ rcloneConfig: true })).toBe("adopt");
  });

  it("stops at what did not open until the person goes on without it", () => {
    const gone = place({ domain: "vms", folder: "old/vms", state: "missing" });
    expect(next({ places: [local, gone] })).toBe("places");
    expect(next({ places: [local, gone] }, { agreed: ["places"] })).toBe("adopt");
    expect(next({ places: [gone], refusal: "adopt-nothing-readable" }, { agreed: ["places"] })).toBe("nothing");
  });

  it("sends a refused sign-in back to where it was typed", () => {
    const refused = place({ kind: "offsite", location: "rest:http://box/tower", state: "sign-in" });
    expect(next({ source: "typed", places: [refused] })).toBe("nothing");
    expect(next({ source: "typed", places: [{ ...refused, location: "rclone:box:" }] })).toBe("sign-in");
  });

  it("stops at what a kit says about itself before anything is stored", () => {
    expect(next({ kit: { newerWith: "attic" }, setUp: true })).toBe("kit");
    expect(next({ places: [{ ...local, kind: "shared", held: true }] })).toBe("kit");
    expect(next({ kit: { newerWith: "attic" } }, { agreed: ["kit"] })).toBe("adopt");
  });

  it("gives a locked server its key back and leaves its settings alone", () => {
    expect(next({ setUp: true, places: [local, remote], cloudSignIn: true }, { reopening: true })).toBe("adopt");
    expect(next({ setUp: true, refusal: "adopt-same-key" }, { reopening: true })).toBe("done");
  });

  it("tells a stop from what goes on by itself", () => {
    expect(isStop("set-up")).toBe(true);
    expect(isStop("adopt")).toBe(false);
  });
});

describe("the key of an emergency", () => {
  it("is undecided while it is only shown", () => {
    expect(sessionKeyInUse(state({ session: session() }))).toBe(false);
    expect(sessionKeyInUse(state({ session: session({ refusal: "adopt-own-backups" }) }))).toBe(false);
    expect(sessionKeyInUse(null)).toBe(false);
  });

  it("is taken over once the server backs up under it as an adopted key", () => {
    expect(takenOver(state({ backupKey: "adopted", session: session({ refusal: "adopt-same-key" }) }))).toBe(true);
  });

  it("is in use without a takeover when APP_KEY was set to it by hand", () => {
    const byHand = state({ session: session({ refusal: "adopt-same-key" }) });
    expect(sessionKeyInUse(byHand)).toBe(true);
    expect(takenOver(byHand)).toBe(false);
  });

  it("is not taken over by a server that adopted a key earlier and has none shown", () => {
    expect(takenOver(state({ backupKey: "adopted" }))).toBe(false);
  });
});

describe("lossText", () => {
  it("says nothing when the restore brought everything over", () => {
    expect(lossText(t, "en", undefined)).toBeUndefined();
    expect(lossText(t, "en", { count: 0, kinds: {} })).toBeUndefined();
  });

  it("counts what was lost and names its kinds", () => {
    const text = lossText(t, "en", { count: 3, kinds: { cloud: 2, peers: 1, registry: 0 } });
    expect(text).toContain(countText(en["emergency.lost"], "en", 3));
    expect(text).toContain(`${en["emergency.lost.cloud"]} and ${en["emergency.lost.peers"]}`);
    expect(text).not.toContain(en["emergency.lost.registry"]);
  });

  it("counts alone where the server names no kind", () => {
    expect(lossText(t, "en", { count: 1, kinds: {} })).toBe(countText(en["emergency.lost"], "en", 1));
  });
});
