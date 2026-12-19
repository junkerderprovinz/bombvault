// What the Apps page of a phone works out before it draws a row: which apps a
// filter and a search leave, and which words name a ready template.
import type { AndroidApp, AppConditions, AppPart, AppSelector } from "./api";
import type { TranslationKey } from "./i18n";

export type AppFilter = "all" | "user" | "system" | "backedUp" | "notBackedUp";

export const APP_FILTERS: AppFilter[] = ["all", "user", "system", "backedUp", "notBackedUp"];

export const APP_PARTS: AppPart[] = ["apk", "data", "devdata", "extdata", "media", "perms"];

/** The parts a backup of a few apps starts with. */
export const DEFAULT_PARTS: AppPart[] = ["apk", "data", "devdata"];

export const FILTER_KEY: Record<AppFilter, TranslationKey> = {
  all: "android.filter.all",
  user: "android.filter.user",
  system: "android.filter.system",
  backedUp: "android.filter.backedUp",
  notBackedUp: "android.filter.notBackedUp",
};

export const PART_KEY: Record<AppPart, TranslationKey> = {
  apk: "android.part.apk",
  data: "android.part.data",
  devdata: "android.part.devdata",
  extdata: "android.part.extdata",
  media: "android.part.media",
  perms: "android.part.perms",
};

/** The words of the ready templates, which the server names in English. */
export const READY_TEMPLATE_KEY: Record<string, { name: TranslationKey; hint: TranslationKey }> = {
  "apps-only": { name: "android.tpl.appsOnly", hint: "android.tpl.appsOnlyHint" },
  "apps-and-data": { name: "android.tpl.appsAndData", hint: "android.tpl.appsAndDataHint" },
  everything: { name: "android.tpl.everything", hint: "android.tpl.everythingHint" },
};

/** filterApps keeps the apps a filter and a search let through. The search
 *  matches the label and the package name in any case. */
export function filterApps(apps: AndroidApp[], filter: AppFilter, query: string): AndroidApp[] {
  const q = query.trim().toLowerCase();
  return apps.filter((app) => {
    if (filter === "user" && app.system) return false;
    if (filter === "system" && !app.system) return false;
    if (filter === "backedUp" && app.lastBackup === 0) return false;
    if (filter === "notBackedUp" && app.lastBackup > 0) return false;
    return q === "" || app.label.toLowerCase().includes(q) || app.package.toLowerCase().includes(q);
  });
}

/** toggled returns list with value added, or removed when it was in. */
export function toggled<T>(list: readonly T[], value: T): T[] {
  return list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
}

/** usableParts keeps the parts a phone can back up: without root only the app
 *  itself, and for a restore the permissions too once Shizuku is ready. */
export function usableParts(parts: readonly AppPart[], root: boolean, options: { restoring?: boolean; shizuku?: boolean } = {}): AppPart[] {
  if (root) return [...parts];
  const grants = options.restoring === true && options.shizuku === true;
  return parts.filter((p) => p === "apk" || (grants && p === "perms"));
}

/** orderedParts puts parts in the order a restore needs them. */
export function orderedParts(parts: readonly AppPart[]): AppPart[] {
  return APP_PARTS.filter((p) => parts.includes(p));
}

type Say = (key: TranslationKey, n?: number) => string;

/** describeRule puts what a template covers and backs up into one sentence,
 *  such as "user apps with label Banking, updated in the last 30 days: App and
 *  Data". */
export function describeRule(select: AppSelector, parts: readonly AppPart[], t: Say, lang: string, conditions: AppConditions = {}): string {
  const list = (items: string[], type: "conjunction" | "disjunction") => new Intl.ListFormat(lang, { type }).format(items);
  const name = (select.nameContains ?? "").trim();
  const tags = select.tags ?? [];
  const picked = select.packages?.length ?? 0;
  const scoped = select.user || select.system || name !== "" || tags.length > 0;

  const bits: string[] = [];
  if (scoped) {
    let head = t(select.user && select.system ? "android.rule.both" : select.user ? "android.rule.user" : select.system ? "android.rule.system" : "android.rule.any");
    if (name) head += " " + t("android.rule.named").replace("{name}", name);
    if (tags.length > 0) head += " " + t("android.rule.label").replace("{labels}", list(tags, "disjunction"));
    bits.push(head);
  }
  if (select.updatedWithinDays && scoped) bits.push(t("android.rule.days", select.updatedWithinDays));
  if (picked > 0) bits.push(t("android.rule.picked").replace("{n}", String(picked)));

  const sentence = t("android.rule.sentence")
    .replace("{rule}", bits.join(", "))
    .replace("{parts}", list(orderedParts(parts).map((p) => t(PART_KEY[p])), "conjunction"));
  const when: string[] = [];
  if (conditions.charging) when.push(t("android.rule.charging"));
  if (conditions.unmeteredWifi) when.push(t("android.rule.wifi"));
  if (conditions.minBattery) when.push(t("android.rule.battery").replace("{n}", String(conditions.minBattery)));
  if (conditions.idle) when.push(t("android.rule.idle"));
  if (when.length === 0) return sentence;
  return t("android.rule.withConditions").replace("{sentence}", sentence).replace("{conditions}", list(when, "conjunction"));
}
