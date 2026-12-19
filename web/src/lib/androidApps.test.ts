import { describe, expect, it } from "vitest";
import { filterApps, orderedParts, toggled } from "./androidApps";
import type { AndroidApp } from "./api";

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
