// Numbers follow the language the page is shown in. The language provider
// keeps it on <html lang>, so a formatter called outside React reads the same
// one as the text around the number.

import { formatRate } from "@glimstone/core";

export function numberLocale(): string {
  return (typeof document !== "undefined" && document.documentElement.lang) || "en";
}

/** formatNumber writes a number the way the page's language does: 1,234.5 in
 *  English, 1.234,5 in German. */
export function formatNumber(n: number, options?: Intl.NumberFormatOptions): string {
  return new Intl.NumberFormat(numberLocale(), options).format(n);
}

/** humanRate writes a speed held in KiB/s, the unit restic's limits take: 512
 *  is "512 kB/s", 2048 is "2 MB/s". */
export function humanRate(kib: number): string {
  return formatRate(kib * 1024, numberLocale());
}

/** sizeUnit is the short name of a unit of size, for a field that counts in it. */
export function sizeUnit(unit: "megabyte" | "gigabyte"): string {
  const parts = new Intl.NumberFormat(numberLocale(), { style: "unit", unit, unitDisplay: "short" }).formatToParts(2);
  return parts.find((p) => p.type === "unit")!.value;
}

/** oneDecimal writes a number with exactly one digit after the separator. */
export function oneDecimal(n: number): string {
  return formatNumber(n, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
}
