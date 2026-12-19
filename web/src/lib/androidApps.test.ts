import { describe, expect, it } from "vitest";
import { describeRule, filterApps, orderedParts, toggled, usableParts } from "./androidApps";
import { countText, en, type TranslationKey } from "./i18n";
import type { AndroidApp, AppPart, AppSelector } from "./api";

function app(over: Partial<AndroidApp>): AndroidApp {
  return { package: "a.b", label: "App", versionName: "1", system: false, lastBackup: 0, bytes: 0, parts: [], ...over };
}

const apps = [
  app({ package: "org.example.notes", label: "Notes", lastBackup: 100 }),
  app({ package: "org.example.mail", label: "Mail Client" }),
  app({ package: "com.android.settings", label: "Settings", system: true }),
];

const names = (list: AndroidApp[]) => list.map((a) => a.label);

describe("filterApps", () => {
  it("keeps every app under All", () => {
    expect(names(filterApps(apps, "all", ""))).toEqual(["Notes", "Mail Client", "Settings"]);
  });

  it("splits user apps from system apps", () => {
    expect(names(filterApps(apps, "user", ""))).toEqual(["Notes", "Mail Client"]);
    expect(names(filterApps(apps, "system", ""))).toEqual(["Settings"]);
  });

  it("splits backed up apps from the rest", () => {
    expect(names(filterApps(apps, "backedUp", ""))).toEqual(["Notes"]);
    expect(names(filterApps(apps, "notBackedUp", ""))).toEqual(["Mail Client", "Settings"]);
  });

  it("searches label and package in any case", () => {
    expect(names(filterApps(apps, "all", "  mAIL "))).toEqual(["Mail Client"]);
    expect(names(filterApps(apps, "all", "android.set"))).toEqual(["Settings"]);
  });

  it("combines a filter with a search", () => {
    expect(names(filterApps(apps, "notBackedUp", "set"))).toEqual(["Settings"]);
    expect(filterApps(apps, "backedUp", "mail")).toEqual([]);
  });
});

describe("parts", () => {
  it("toggles a value in and out", () => {
    expect(toggled(["apk"], "data")).toEqual(["apk", "data"]);
    expect(toggled(["apk", "data"], "apk")).toEqual(["data"]);
  });

  it("orders parts the way a restore needs them", () => {
    expect(orderedParts(["media", "data", "apk"])).toEqual(["apk", "data", "media"]);
  });
});

describe("describeRule", () => {
  const t = (key: TranslationKey, n?: number) => countText(en[key], "en", n);
  const say = (select: AppSelector, parts: AppPart[] = ["apk", "data"]) => describeRule(select, parts, t, "en");

  it("reads a rule with labels and a time limit as one sentence", () => {
    expect(say({ user: true, tags: ["Banking"], updatedWithinDays: 30 })).toBe(
      "user apps with label Banking, updated in the last 30 days: App and Data",
    );
  });

  it("names the other kinds of apps, a name and several labels", () => {
    expect(say({ system: true }, ["apk"])).toBe("system apps: App");
    expect(say({ user: true, system: true }, ["apk"])).toBe("user and system apps: App");
    expect(say({ nameContains: "mail", tags: ["work", "play"] }, ["apk"])).toBe("apps named mail with label work or play: App");
  });

  it("counts the apps picked by hand", () => {
    expect(say({ packages: ["a", "b"] }, ["apk"])).toBe("2 picked by hand: App");
    expect(say({ user: true, packages: ["a"] }, ["apk"])).toBe("user apps, 1 picked by hand: App");
  });

  it("says a single day in the singular", () => {
    expect(say({ user: true, updatedWithinDays: 1 }, ["apk"])).toBe("user apps, updated in the last day: App");
  });
});

describe("describeRule with conditions", () => {
  const t = (key: TranslationKey, n?: number) => countText(en[key], "en", n);

  it("adds the conditions of a schedule to the sentence", () => {
    expect(describeRule({ user: true }, ["apk"], t, "en", { charging: true, unmeteredWifi: true })).toBe(
      "user apps: App, only while charging and on Wi-Fi without a data limit",
    );
  });

  it("names the battery level and the idle phone", () => {
    expect(describeRule({ user: true }, ["apk"], t, "en", { minBattery: 40, idle: true })).toBe(
      "user apps: App, only with the battery above 40 percent and while the phone is idle",
    );
  });

  it("leaves the sentence alone when no condition is set", () => {
    expect(describeRule({ user: true }, ["apk"], t, "en", {})).toBe("user apps: App");
  });
});

describe("parts", () => {
  it("offers the permissions last, after the data", () => {
    expect(orderedParts(["perms", "media", "apk"])).toEqual(["apk", "media", "perms"]);
  });
});

describe("usableParts", () => {
  it("keeps every part for a rooted phone", () => {
    expect(usableParts(["apk", "data"], true)).toEqual(["apk", "data"]);
  });

  it("keeps only the app part without root", () => {
    expect(usableParts(["apk", "data", "media"], false)).toEqual(["apk"]);
    expect(usableParts(["data"], false)).toEqual([]);
  });

  it("keeps the permissions of a restore without root when Shizuku is ready", () => {
    expect(usableParts(["apk", "perms", "data"], false, { restoring: true, shizuku: true })).toEqual(["apk", "perms"]);
  });

  it("never keeps the permissions of a backup without root", () => {
    expect(usableParts(["apk", "perms"], false, { restoring: false, shizuku: true })).toEqual(["apk"]);
  });

  it("drops the permissions of a restore without root and without Shizuku", () => {
    expect(usableParts(["apk", "perms"], false, { restoring: true, shizuku: false })).toEqual(["apk"]);
  });
});
