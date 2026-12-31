// The sentences a reader sees. The backend sends numbers and ids only, so
// every wording, unit and label is decided here, and a metric the tables have
// no sentence for still has to say something.
import { describe, expect, it, vi } from "vitest";
import {
  anomalyDeviation,
  anomalyDomainsLabel,
  anomalyEntryName,
  anomalyErrorText,
  anomalyFigures,
  anomalyGroupKey,
  anomalyHoldWarning,
  anomalyItemLabel,
  anomalySentence,
  anomalyShortLine,
  anomalySeverityTone,
  anomalyTimeSpan,
  anomalyWhere,
  sortClosedAnomalies,
  sortOpenAnomalies,
  worstSeverity,
} from "./anomalies";
import { countText, en } from "./i18n";
import { isolateLtr, isolateValue } from "./ltrFragments";
import type { TranslationKey } from "./i18n";
import type { AnomalyView } from "./api";

/** A stub t that answers with the en value, so an unreplaced placeholder shows. */
const t = (key: TranslationKey) => (en as Record<string, string>)[key] ?? key;

/** A t that also records which key it was asked for. */
function recording() {
  const keys: string[] = [];
  const fn = (key: TranslationKey) => {
    keys.push(key);
    return t(key);
  };
  return { fn, keys };
}

function view(over: Partial<AnomalyView>): AnomalyView {
  return {
    id: "an-1",
    detector: "new_data",
    metric: "new_data",
    severity: "warning",
    state: "open",
    scopeKind: "item",
    scopeId: "tg-1",
    targetId: "tg-1",
    domain: "container",
    part: "",
    targetName: "",
    name: "plex",
    runId: "run-1",
    lastRunId: "run-1",
    lastRunAt: 1700000000,
    observed: 0,
    expected: 0,
    threshold: 0,
    samples: 12,
    sensitivity: "balanced",
    details: {},
    occurrences: 1,
    firstSeenAt: 1700000000,
    lastSeenAt: 1700000000,
    recoveredAt: 0,
    resolvedAt: 0,
    ackedAt: 0,
    clearedAt: 0,
    ackNote: "",
    notifiedAt: 0,
    expectable: true,
    retentionHeld: false,
    stillPresent: false,
    ...over,
  };
}

/** metric, the row it describes, the key it must pick, what has to be in it. */
const CASES: [string, AnomalyView, TranslationKey, string[]][] = [
  [
    "new data",
    view({ metric: "new_data", observed: 3 * 1024 ** 3, details: { refBytes: 512 * 1024 ** 2 } }),
    "anomaly.sentence.newData",
    ["plex", "3 GB", "512 MB"],
  ],
  [
    "a rewrite",
    view({
      metric: "new_data_rewrite",
      observed: 8 * 1024 ** 3,
      details: { sourceBytes: 10 * 1024 ** 3 },
    }),
    "anomaly.sentence.newDataRewrite",
    ["plex", "8 GB", "10 GB"],
  ],
  [
    "a rewrite where every file looks new",
    view({
      metric: "new_data_rewrite",
      observed: 8 * 1024 ** 3,
      details: { sourceBytes: 10 * 1024 ** 3, allFilesNew: true },
    }),
    "anomaly.sentence.newDataRenamed",
    ["plex", "8 GB", "10 GB"],
  ],
  [
    "a repository that matched nothing",
    view({ metric: "new_data_full", observed: 2 * 1024 ** 4 }),
    "anomaly.sentence.newDataFull",
    ["plex", "2 TB"],
  ],
  [
    "a collapsed source",
    view({
      metric: "source_bytes_shrink",
      observed: 1024,
      expected: 40 * 1024 ** 3,
      details: { collapse: true },
    }),
    "anomaly.sentence.sourceCollapse",
    ["plex", "1 KB", "40 GB"],
  ],
  [
    "a draining source",
    view({
      metric: "source_bytes_shrink",
      observed: 4 * 1024 ** 3,
      expected: 40 * 1024 ** 3,
      details: { drain: true },
    }),
    "anomaly.sentence.sourceDrain",
    ["plex", "4 GB", "40 GB"],
  ],
  [
    "a shrunken source",
    view({ metric: "source_bytes_shrink", observed: 20 * 1024 ** 3, expected: 40 * 1024 ** 3 }),
    "anomaly.sentence.sourceShrink",
    ["plex", "20 GB", "40 GB"],
  ],
  [
    "a grown source",
    view({ metric: "source_bytes_growth", observed: 90 * 1024 ** 3, expected: 40 * 1024 ** 3 }),
    "anomaly.sentence.sourceGrowth",
    ["plex", "90 GB", "40 GB"],
  ],
  [
    "a collapsed dump",
    view({
      metric: "dump_bytes_shrink",
      scopeKind: "dump",
      observed: 2048,
      expected: 900 * 1024 ** 2,
      details: { collapse: true },
    }),
    "anomaly.sentence.dumpCollapse",
    ["plex", "2 KB", "900 MB"],
  ],
  [
    "a shrunken dump",
    view({
      metric: "dump_bytes_shrink",
      scopeKind: "dump",
      observed: 300 * 1024 ** 2,
      expected: 900 * 1024 ** 2,
    }),
    "anomaly.sentence.dumpShrink",
    ["plex", "300 MB", "900 MB"],
  ],
  [
    "a grown dump",
    view({
      metric: "dump_bytes_growth",
      scopeKind: "dump",
      observed: 4 * 1024 ** 3,
      expected: 900 * 1024 ** 2,
    }),
    "anomaly.sentence.dumpGrowth",
    ["plex", "4 GB", "900 MB"],
  ],
  [
    "a collapsed file count",
    view({
      metric: "source_files_shrink",
      observed: 3,
      expected: 12000,
      details: { collapse: true },
    }),
    "anomaly.sentence.filesCollapse",
    ["plex", "3", "12,000"],
  ],
  [
    "a dropped file count",
    view({ metric: "source_files_shrink", observed: 9000, expected: 12000 }),
    "anomaly.sentence.filesShrink",
    ["plex", "9,000", "12,000"],
  ],
  [
    "a slower backup",
    view({ metric: "duration_slower", observed: 3_600_000, expected: 300_000 }),
    "anomaly.sentence.duration",
    ["plex", "1h 0m", "5m 0s"],
  ],
  [
    "a slower dump",
    view({ metric: "dump_duration_slower", scopeKind: "dump", observed: 90_000, expected: 12_000 }),
    "anomaly.sentence.dumpDuration",
    ["plex", "1m 30s", "12s"],
  ],
  [
    "a failure streak",
    view({ metric: "failure_streak", observed: 4 }),
    "anomaly.sentence.failureStreak",
    ["plex", "4"],
  ],
  [
    "a dump failure streak",
    view({ metric: "dump_failure_streak", scopeKind: "dump", observed: 3 }),
    "anomaly.sentence.dumpFailureStreak",
    ["plex", "3"],
  ],
  [
    "a flaky item",
    view({ metric: "flaky", details: { failed: 3, total: 10 } }),
    "anomaly.sentence.flaky",
    ["plex", "3", "10"],
  ],
  [
    "a flaky dump",
    view({ metric: "dump_flaky", scopeKind: "dump", details: { failed: 2, total: 10 } }),
    "anomaly.sentence.dumpFlaky",
    ["plex", "2", "10"],
  ],
  [
    "a failed restore check",
    view({
      metric: "drill_subset",
      scopeKind: "domain",
      domain: "containers",
      name: "",
      details: { source: "local" },
    }),
    "anomaly.sentence.drill",
    ["Containers", en["source.local"]],
  ],
  [
    "a failed restore check on a named target",
    view({
      metric: "drill_subset",
      scopeKind: "domain",
      domain: "containers",
      name: "",
      targetName: "wasabi",
      details: { source: "offsite" },
    }),
    "anomaly.sentence.drillTarget",
    ["Containers", "wasabi"],
  ],
  [
    "a failed test restore",
    view({ metric: "drill_dr", scopeKind: "domain", domain: "files", name: "" }),
    "anomaly.sentence.drillDr",
    ["Folders"],
  ],
  [
    "a failed test restore from a named target",
    view({
      metric: "drill_dr",
      scopeKind: "domain",
      domain: "files",
      name: "",
      targetName: "wasabi",
    }),
    "anomaly.sentence.drillDrTarget",
    ["Folders", "wasabi"],
  ],
  [
    "a damaged SQLite file",
    view({ metric: "sqlite_damaged", observed: 1, details: { file: "/mnt/user/$&/sonarr.db" } }),
    "anomaly.sentence.sqliteDamaged",
    ["plex", "/mnt/user/$&/sonarr.db"],
  ],
  [
    "several damaged SQLite files",
    view({ metric: "sqlite_damaged", observed: 3, details: { file: "/mnt/user/sonarr.db" } }),
    "anomaly.sentence.sqliteDamagedMany",
    ["plex", "3", "/mnt/user/sonarr.db"],
  ],
  [
    "a disk that fills up",
    view({
      metric: "capacity_eta",
      scopeKind: "volume",
      domain: "containers,files",
      name: "",
      observed: 21,
    }),
    "anomaly.sentence.capacityEta",
    ["Containers, Folders", "3 weeks"],
  ],
  [
    "a disk whose sections are not known",
    view({
      metric: "capacity_eta",
      scopeKind: "volume",
      domain: "",
      name: "",
      observed: 21,
    }),
    "anomaly.sentence.capacityEta",
    ["your backups", "3 weeks"],
  ],
  [
    "a disk with little left",
    view({
      metric: "capacity_low",
      scopeKind: "volume",
      domain: "containers",
      name: "",
      observed: 0.04,
      details: { freeBytes: 30 * 1024 ** 3 },
    }),
    "anomaly.sentence.capacityLow",
    ["Containers", "30 GB", "4"],
  ],
  [
    "a metric this build does not know",
    view({ metric: "from_a_newer_build" }),
    "anomaly.sentence.unknown",
    ["plex"],
  ],
];

describe("anomalySentence", () => {
  it.each(CASES)("builds the sentence for %s", (_what, a, key, parts) => {
    const { fn, keys } = recording();
    const sentence = anomalySentence(a, fn, "en");
    expect(keys).toContain(key);
    for (const part of parts) expect(sentence).toContain(part);
  });

  it("leaves no placeholder unfilled in any sentence", () => {
    for (const [what, a] of CASES) {
      expect(anomalySentence(a, t, "en"), what).not.toMatch(/\{[a-zA-Z]+\}/);
    }
  });

  // An empty name would leave the sentence starting with a space, and the
  // reader with no idea which backup is meant.
  it("names the backup type where an item has no name of its own", () => {
    const flash = view({
      metric: "source_bytes_shrink",
      domain: "flash",
      name: "",
      observed: 1024,
      expected: 1024 ** 3,
    });
    expect(anomalySentence(flash, t, "en")).toContain(en["dashboard.domainFlash"]);
  });

  // A dump row carries the container's name, and the sentence has to say that
  // the database dump shrank rather than the container.
  it("says a dump is a dump rather than the container", () => {
    const dump = view({
      metric: "dump_bytes_shrink",
      scopeKind: "dump",
      observed: 1024,
      expected: 1024 ** 3,
    });
    expect(anomalySentence(dump, t, "en")).toBe(
      en["anomaly.sentence.dumpShrink"]
        .replace("{name}", "plex")
        .replace("{current}", isolateValue("1 KB"))
        .replace("{typical}", isolateValue("1 GB"))
    );
  });

  // In Arabic or Hebrew prose "4 GB" would otherwise show as "GB 4".
  it("keeps each figure in one piece inside right-to-left prose", () => {
    const shrink = view({ metric: "source_bytes_shrink", observed: 1024, expected: 1024 ** 3 });
    const sentence = anomalySentence(shrink, t, "en");
    expect(sentence).toContain(isolateValue("1 KB"));
    expect(sentence).toContain(isolateValue("1 GB"));
    const files = view({ metric: "source_files_shrink", observed: 0, expected: 2057 });
    expect(anomalySentence(files, t, "en")).toContain(isolateLtr("2,057"));
  });

  it("writes a count the way the page's language does", () => {
    vi.stubGlobal("document", { documentElement: { lang: "de" } });
    try {
      const files = view({ metric: "source_files_shrink", observed: 9000, expected: 12000 });
      expect(anomalySentence(files, t, "de")).toContain(isolateLtr("12.000"));
      const shrink = view({ metric: "source_bytes_shrink", observed: 1024, expected: 1024 ** 3 });
      expect(anomalySentence(shrink, t, "de")).toContain(isolateValue("1\u00a0GB"));
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("names the dataset of a ZFS row, not the pool item", () => {
    const dataset = view({
      metric: "source_bytes_shrink",
      scopeKind: "zfsds",
      part: "tank/appdata",
      observed: 1024,
      expected: 1024 ** 3,
    });
    expect(anomalySentence(dataset, t, "en")).toContain("tank/appdata");
  });
});

describe("anomalyItemLabel", () => {
  it("labels a dump row as the container's database dump", () => {
    expect(anomalyItemLabel({ name: "plex", domain: "container", scopeKind: "dump", part: "" }, t)).toBe(
      en["anomaly.dumpOf"].replace("{name}", "plex")
    );
  });

  it("labels an item by its own name", () => {
    expect(anomalyItemLabel({ name: "plex", domain: "container", scopeKind: "item", part: "" }, t)).toBe("plex");
  });

  it("labels a nameless item by its backup type", () => {
    expect(anomalyItemLabel({ name: "", domain: "config", scopeKind: "item", part: "" }, t)).toBe(
      en["dashboard.domainConfig"]
    );
  });

  it("labels a dataset by the dataset", () => {
    expect(
      anomalyItemLabel({ name: "tank", domain: "zfs", scopeKind: "zfsds", part: "tank/appdata" }, t)
    ).toBe("tank/appdata");
  });
});

describe("anomalyDomainsLabel", () => {
  it("translates a list of backup types", () => {
    expect(anomalyDomainsLabel("container,files", t)).toBe("Containers, Folders");
  });

  it("names a disk that holds the ZFS repository", () => {
    expect(anomalyDomainsLabel("zfs,files", t)).toBe(`${en["dashboard.domainZFS"]}, Folders`);
  });

  // "Repositories" would read as the settings card of that name.
  it("speaks of the backups in general where no backup type is named", () => {
    expect(anomalyDomainsLabel("", t)).toBe("your backups");
  });
});

describe("anomalyTimeSpan", () => {
  it("says less than a day rather than rounding to zero", () => {
    expect(anomalyTimeSpan(0.4, t, "en")).toBe(en["anomaly.days.lessThanOne"]);
  });

  it("uses the locale's plural rules", () => {
    expect(anomalyTimeSpan(1, t, "en")).toBe("1 day");
    expect(anomalyTimeSpan(2, t, "en")).toBe("2 days");
    expect(anomalyTimeSpan(2, t, "de")).toBe("2 Tage");
    expect(anomalyTimeSpan(2, t, "ru")).toBe("2 дня");
    expect(anomalyTimeSpan(5, t, "ru")).toBe("5 дней");
    expect(anomalyTimeSpan(21, t, "ru")).toBe("3 недели");
    expect(anomalyTimeSpan(21, t, "en")).toBe("3 weeks");
  });

  it("counts in weeks once the span passes a fortnight", () => {
    expect(anomalyTimeSpan(13, t, "en")).toBe("13 days");
    expect(anomalyTimeSpan(70, t, "en")).toBe("10 weeks");
  });
});

describe("anomalyErrorText", () => {
  it("names the three failures a caller can act on", () => {
    expect(anomalyErrorText("bad-filter", t)).toBe(en["anomaly.error.badFilter"]);
    expect(anomalyErrorText("bad-request", t)).toBe(en["anomaly.error.badRequest"]);
    expect(anomalyErrorText("not-found", t)).toBe(en["anomaly.error.notFound"]);
  });

  it("falls back to the general wording", () => {
    expect(anomalyErrorText(undefined, t)).toBe(en["anomaly.error.generic"]);
    expect(anomalyErrorText("boom", t)).toBe(en["anomaly.error.generic"]);
  });
});

describe("severity", () => {
  it("paints each severity in its own tone", () => {
    expect(anomalySeverityTone("critical")).toBe("fail");
    expect(anomalySeverityTone("warning")).toBe("warn");
    expect(anomalySeverityTone("info")).toBe("neutral");
  });

  it("reports the worst open severity, or none", () => {
    expect(worstSeverity({ critical: 0, warning: 2, info: 9 })).toBe("warning");
    expect(worstSeverity({ critical: 1, warning: 2, info: 0 })).toBe("critical");
    expect(worstSeverity({ critical: 0, warning: 0, info: 3 })).toBe("info");
    expect(worstSeverity({ critical: 0, warning: 0, info: 0 })).toBe(null);
  });
});

describe("sortOpenAnomalies", () => {
  it("puts the critical, unrecovered and newest first", () => {
    const rows = [
      view({ id: "info", severity: "info", lastSeenAt: 500 }),
      view({ id: "warn", severity: "warning", lastSeenAt: 400 }),
      view({ id: "crit-old", severity: "critical", lastSeenAt: 100 }),
      view({ id: "crit-recovered", severity: "critical", lastSeenAt: 900, recoveredAt: 950 }),
      view({ id: "crit-new", severity: "critical", lastSeenAt: 300 }),
    ];
    expect(sortOpenAnomalies(rows).map((a) => a.id)).toEqual([
      "crit-new",
      "crit-old",
      "crit-recovered",
      "warn",
      "info",
    ]);
  });

  it("leaves the caller's array alone", () => {
    const rows = [view({ id: "a", severity: "info" }), view({ id: "b", severity: "critical" })];
    sortOpenAnomalies(rows);
    expect(rows.map((a) => a.id)).toEqual(["a", "b"]);
  });
});

describe("anomalyShortLine", () => {
  // The card's heading and caption name the item, the backup type and the
  // target, so the line keeps only the figures.
  const NAMED_BY_THE_CARD = new Set(["plex", "wasabi", "Containers", "Folders", "Containers, Folders", "your backups", en["source.local"]]);

  it.each(CASES)("says %s without the item's name", (_what, a, _key, parts) => {
    const { text } = anomalyShortLine(a, t, "en");
    expect(text).not.toMatch(/\{[a-zA-Z]+\}/);
    expect(text).not.toContain("plex");
    for (const part of parts.filter((p) => !NAMED_BY_THE_CARD.has(p))) expect(text).toContain(part);
  });

  it("names a dump or a dataset in front of the line", () => {
    expect(anomalyShortLine(view({ metric: "dump_bytes_shrink", scopeKind: "dump" }), t).series).toBe(
      en["anomaly.items.dumpSeries"]
    );
    expect(anomalyShortLine(view({ metric: "duration_slower", scopeKind: "zfsds", part: "tank/media" }), t).series).toBe(
      "tank/media"
    );
    expect(anomalyShortLine(view({ metric: "duration_slower" }), t).series).toBe("");
  });
});

describe("anomalyGroupKey", () => {
  it("files an item's own findings, its dump's and its datasets' under the item", () => {
    const keys = [
      view({ targetId: "tg-1" }),
      view({ targetId: "tg-1", scopeKind: "dump" }),
      view({ targetId: "tg-1", scopeKind: "zfsds", part: "tank/x" }),
      view({ targetId: "tg-2" }),
    ].map(anomalyGroupKey);
    expect(keys).toEqual(["tg-1", "tg-1", "tg-1", "tg-2"]);
  });

  it("keeps each restore check series and each disk apart", () => {
    const keys = [
      view({ targetId: "", scopeKind: "domain", scopeId: "containers:local" }),
      view({ targetId: "", scopeKind: "domain", scopeId: "files:local" }),
      view({ targetId: "", scopeKind: "volume", scopeId: "vol-1" }),
    ].map(anomalyGroupKey);
    expect(keys).toEqual(["domain:containers:local", "domain:files:local", "volume:vol-1"]);
  });
});

describe("anomalyEntryName", () => {
  it("names the item, also for its dump and its datasets", () => {
    expect(anomalyEntryName(view({}), t)).toBe("plex");
    expect(anomalyEntryName(view({ scopeKind: "dump" }), t)).toBe("plex");
    expect(anomalyEntryName(view({ scopeKind: "zfsds", name: "tank", part: "tank/media" }), t)).toBe("tank");
  });

  it("names the kind of check where no item stands behind a finding", () => {
    expect(anomalyEntryName(view({ scopeKind: "domain", name: "", targetId: "" }), t)).toBe(
      en["anomaly.detector.integrity"]
    );
    expect(anomalyEntryName(view({ scopeKind: "volume", name: "", targetId: "" }), t)).toBe(
      en["anomaly.detector.capacity"]
    );
  });

  it("falls back to the backup type for an item without a name", () => {
    expect(anomalyEntryName(view({ name: "", domain: "flash" }), t)).toBe(en["dashboard.domainFlash"]);
  });
});

describe("anomalyHoldWarning", () => {
  const counted = (key: TranslationKey, n?: number) => countText(en[key], "en", n);

  it("says nothing when no finding keeps old backups", () => {
    expect(anomalyHoldWarning([view({}), view({ metric: "duration_slower" })], counted, false)).toBeNull();
  });

  it("names the one item that keeps old backups, not the first finding", () => {
    const list = [
      view({ targetId: "tg-sonarr", name: "sonarr" }),
      view({ targetId: "tg-plex", name: "plex", retentionHeld: true }),
      view({ targetId: "tg-plex", name: "plex", metric: "duration_slower", retentionHeld: true }),
    ];
    expect(anomalyHoldWarning(list, counted, false)).toBe(en["anomaly.releaseWarn"].replace("{name}", "plex"));
  });

  it("counts the items when several keep old backups", () => {
    const list = [
      view({ targetId: "tg-plex", name: "plex", retentionHeld: true }),
      view({ targetId: "tg-plex", name: "plex", metric: "duration_slower", retentionHeld: true }),
      view({ targetId: "tg-immich", name: "immich", retentionHeld: true }),
    ];
    const warning = anomalyHoldWarning(list, counted, false);
    expect(warning).toBe(countText(en["anomaly.releaseWarnMany"], "en", 2));
    expect(warning).toContain("2 items");
    expect(warning).not.toContain("plex");
  });

  it("tells a paired phone the old backups stay kept", () => {
    const list = [view({ targetId: "tg-plex", name: "plex", retentionHeld: true })];
    expect(anomalyHoldWarning(list, counted, true)).toBe(en["anomaly.keptWarn"].replace("{name}", "plex"));
  });
});

describe("anomalyWhere", () => {
  it("says which disk a capacity finding is about by what it holds", () => {
    const a = view({ scopeKind: "volume", domain: "containers,vms" });
    expect(anomalyWhere(a, t)).toBe(en["anomaly.card.volume"].replace("{domains}", "Containers, VMs"));
  });

  it("names the copy a restore check read", () => {
    const check = { scopeKind: "domain" as const, domain: "files", metric: "drill_subset" };
    expect(anomalyWhere(view({ ...check, targetName: "wasabi" }), t)).toContain("wasabi");
    expect(anomalyWhere(view({ ...check, details: { source: "offsite" } }), t)).toContain(en["source.offsite"]);
    expect(anomalyWhere(view(check), t)).toContain(en["source.local"]);
  });
});

describe("sortClosedAnomalies", () => {
  it("puts the worst first and keeps the server's order within a severity", () => {
    const sorted = sortClosedAnomalies([
      view({ id: "a", severity: "info" }),
      view({ id: "b", severity: "warning" }),
      view({ id: "c", severity: "critical" }),
      view({ id: "d", severity: "warning" }),
    ]);
    expect(sorted.map((a) => a.id)).toEqual(["c", "b", "d", "a"]);
  });
});

describe("anomalyDeviation", () => {
  const GB = 1024 ** 3;

  it("gives a factor from twice the usual on, against the ceiling for new data", () => {
    const a = view({ metric: "new_data", observed: 12 * GB, details: { refBytes: 0.4 * GB } });
    expect(anomalyDeviation(a, t, "en")).toEqual({
      figure: isolateLtr(en["anomaly.curve.times"].replace("{n}", "30")),
      versus: en["anomaly.curve.atMost"]
        .replace("{current}", isolateValue("12 GB"))
        .replace("{typical}", isolateValue("410 MB")),
    });
  });

  it("gives a signed percentage below that, against the usual level", () => {
    const shrunk = view({ metric: "source_bytes_shrink", observed: 2 * GB, expected: 16 * GB });
    expect(anomalyDeviation(shrunk, t, "en")?.figure).toBe(isolateLtr("-88%"));
    expect(anomalyDeviation(shrunk, t, "en")?.versus).toBe(
      en["anomaly.curve.about"].replace("{current}", isolateValue("2 GB")).replace("{typical}", isolateValue("16 GB"))
    );
    const grown = view({ metric: "source_bytes_growth", observed: 12 * GB, expected: 10 * GB });
    expect(anomalyDeviation(grown, t, "en")?.figure).toBe(isolateLtr("+20%"));
  });

  it("has nothing to say where a finding measures no level", () => {
    expect(anomalyDeviation(view({ metric: "flaky", observed: 3, expected: 10 }), t, "en")).toBeNull();
    expect(anomalyDeviation(view({ metric: "duration_slower", observed: 5000, expected: 0 }), t, "en")).toBeNull();
  });
});

describe("anomalyFigures", () => {
  const stamp = (unix: number) => `@${unix}`;

  it("dates a finding to the backup it began on and keeps the moment it was noticed", () => {
    const { main, more } = anomalyFigures(view({ firstRunAt: 100, firstSeenAt: 900 }), t, "en", stamp);
    expect(main).toContainEqual([en["anomaly.detail.firstBackup"], "@100"]);
    expect(more).toContainEqual([en["anomaly.detail.firstSeen"], "@900"]);
  });

  it("falls back to the moment it was noticed when the run is gone", () => {
    const { main } = anomalyFigures(view({ firstSeenAt: 900 }), t, "en", stamp);
    expect(main).toContainEqual([en["anomaly.detail.firstSeen"], "@900"]);
  });

  it("shows no measurement for a damaged file, which has none", () => {
    const { main } = anomalyFigures(view({ metric: "sqlite_damaged", observed: 1, firstRunAt: 100 }), t, "en", stamp);
    expect(main).toEqual([[en["anomaly.detail.firstBackup"], "@100"]]);
  });
});
