// What the quick search offers and how it ranks it: the pages, every settings
// tile and setting, every entry with its actions and a few global actions. The
// settings come from the settings search index, so the two cannot disagree.

import type { ComponentType } from "react";
import type { BackupItem } from "./api";
import { ENTRY_KIND, entryPath } from "./backupEntry";
import { canBackUp, entriesOf, listedItems } from "./backupList";
import type { NavDestination } from "./navModel";
import type { TranslationKey } from "./i18n";
import { KIND_LABEL, entryName } from "../components/backups/kinds";
import { buildItems, fold, settingsTarget, type SearchJump } from "../pages/settings/SettingsSearch";
import type { SettingsPageDef } from "../pages/settings/settingsPages";

type T = (key: TranslationKey) => string;

export type QuickTarget =
  | { do: "go"; to: string; jump?: SearchJump }
  | { do: "backUp"; item: BackupItem }
  | { do: "backUpEverything" };

export interface QuickItem {
  id: string;
  kind: "action" | "page" | "entry" | "setting";
  label: string;
  /** The line under the label: what kind of thing this is. */
  hint: string;
  /** For an entry, which of its kinds it belongs to. */
  entryKind?: BackupItem["kind"];
  /** The glyph of a page, as the rail draws it. */
  icon?: ComponentType;
  target: QuickTarget;
  /** Lower ranks first where two matches are equally good. */
  tier: number;
  foldedName: string;
  foldedProse: string;
}

export interface QuickInput {
  t: T;
  lang: string;
  pages: NavDestination[];
  settingsPages: SettingsPageDef[];
  items: BackupItem[];
}

/** The most results drawn at once. */
export const QUICK_SHOWN = 40;
/** Added to a match found only in an explanation, so a name match ranks first. */
const PROSE = 1000;

export function buildQuickItems({ t, lang, pages, settingsPages, items }: QuickInput): QuickItem[] {
  const out: QuickItem[] = [];
  const add = (item: Omit<QuickItem, "foldedName" | "foldedProse"> & { prose?: string }) => {
    const { prose, ...rest } = item;
    out.push({ ...rest, foldedName: fold(item.label), foldedProse: prose ? fold(prose) : "" });
  };

  const backUpEverything = t("overview.pass.title");
  add({ id: "action:everything", kind: "action", label: backUpEverything, hint: "", target: { do: "backUpEverything" }, tier: 0 });
  const kit = t("quick.openKit");
  add({ id: "action:kit", kind: "action", label: kit, hint: "", target: { do: "go", to: "/restore?emergency=access&way=kit" }, tier: 0.1 });

  // Pins only choose what the rail shows and every page stays reachable. The
  // findings page goes when detection is off, as it does from the rail.
  for (const page of pages.filter((d) => d.to !== "/anomalies" || d.sidebar)) {
    add({ id: `page:${page.to}`, kind: "page", label: t(page.labelKey), hint: t("settings.search.page"), icon: page.icon, target: { do: "go", to: page.to }, tier: 1 });
  }

  for (const item of entriesOf(listedItems(items))) {
    const name = entryName(item, t);
    const hint = t(KIND_LABEL[item.kind]);
    const base = `entry:${item.kind}:${item.key}`;
    const path = entryPath(item.kind, item.key);
    add({ id: `${base}:open`, kind: "entry", label: `${name}: ${t("instances.open")}`, hint, entryKind: item.kind, target: { do: "go", to: path }, tier: 2 });
    if (canBackUp(item)) {
      add({ id: `${base}:backup`, kind: "entry", label: `${name}: ${t("containers.backupNow")}`, hint, entryKind: item.kind, target: { do: "backUp", item }, tier: 2.1 });
    }
    if (item.lastBackup > 0 && ENTRY_KIND[item.kind]) {
      add({ id: `${base}:restore`, kind: "entry", label: `${name}: ${t("nav.restore")}`, hint, entryKind: item.kind, target: { do: "go", to: `${path}?restore=newest` }, tier: 2.2 });
    }
  }

  for (const s of buildItems(t, settingsPages, lang)) {
    const { to, jump } = settingsTarget(s);
    const hint = s.former
      ? t("tile.search.former").replace("{tab}", () => s.pageName)
      : s.tier === 0
        ? t("nav.settings")
        : s.cardName
          ? `${s.pageName}: ${s.cardName}`
          : s.pageName;
    out.push({
      id: `setting:${s.id}`,
      kind: "setting",
      label: s.name,
      hint,
      target: { do: "go", to: s.former ? `/settings/${s.to ?? s.page}` : to, jump: s.former ? undefined : jump },
      tier: 3 + s.tier,
      foldedName: s.foldedName,
      foldedProse: s.foldedProse,
    });
  }
  return out;
}

/** The most slips a word of this length may carry and still count as meant. */
function allowance(length: number): number {
  if (length >= 8) return 2;
  return length >= 4 ? 1 : 0;
}

/** withinTypos reports whether word is a small slip away from token: a letter
 *  changed, dropped, added or swapped with its neighbour. A word typed halfway
 *  also counts when it is a slip away from the start of a longer token. */
export function withinTypos(word: string, token: string): boolean {
  const max = allowance(word.length);
  if (max === 0) return false;
  if (editDistance(word, token) <= max) return true;
  return word.length >= 5 && token.length > word.length && editDistance(word, token.slice(0, word.length)) <= max;
}

/** The optimal string alignment distance, which counts a swap of two letters as one slip. */
function editDistance(a: string, b: string): number {
  if (Math.abs(a.length - b.length) > 2) return 3;
  const rows: number[][] = Array.from({ length: a.length + 1 }, (_, i) => [i, ...new Array<number>(b.length).fill(0)]);
  for (let j = 1; j <= b.length; j++) rows[0][j] = j;
  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) {
      const cost = a[i - 1] === b[j - 1] ? 0 : 1;
      rows[i][j] = Math.min(rows[i - 1][j] + 1, rows[i][j - 1] + 1, rows[i - 1][j - 1] + cost);
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) {
        rows[i][j] = Math.min(rows[i][j], rows[i - 2][j - 2] + 1);
      }
    }
  }
  return rows[a.length][b.length];
}

/** How well one word fits a name: 0 at the start of a word, 1 inside one, 2 through a typo, null for no fit. */
function wordFit(word: string, name: string, tokens: string[]): number | null {
  if (tokens.some((tok) => tok.startsWith(word))) return 0;
  if (name.includes(word)) return 1;
  if (tokens.some((tok) => withinTypos(word, tok))) return 2;
  return null;
}

/**
 * searchQuick ranks every item whose name holds all the words, a word at the
 * start of a name ahead of one inside it and a typo behind both, and after
 * them the items whose explanation holds the words. Without words it offers
 * the pages and global actions.
 */
export function searchQuick(items: QuickItem[], query: string, limit = QUICK_SHOWN): { hits: QuickItem[]; total: number } {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    const start = items.filter((i) => i.kind === "action" || i.kind === "page");
    return { hits: start.slice(0, limit), total: start.length };
  }
  const ranked: { item: QuickItem; score: number }[] = [];
  items.forEach((item, order) => {
    const tokens = item.foldedName.split(/[^\p{L}\p{N}]+/u).filter(Boolean);
    let score = 0;
    for (const word of words) {
      const fit = wordFit(word, item.foldedName, tokens);
      if (fit !== null) score += fit * 10;
      else if (item.foldedProse.includes(word)) score += PROSE;
      else return;
    }
    ranked.push({ item, score: score + item.tier + order / 1e6 });
  });
  ranked.sort((a, b) => a.score - b.score);
  return { hits: ranked.slice(0, limit).map((r) => r.item), total: ranked.length };
}
