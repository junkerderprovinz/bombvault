import { dateLocale } from "./dateLocale";

const DAY = 86_400_000;

const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();

/** The day a moment fell on as a person says it: today, yesterday, the weekday within the last week, else the date. */
export function relativeDay(unix: number, lang: string, now: Date = new Date()): string {
  const at = new Date(unix * 1000);
  const locale = dateLocale(lang);
  const ago = Math.round((midnight(now) - midnight(at)) / DAY);
  if (ago >= 0 && ago <= 1) return new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(-ago, "day");
  if (ago > 1 && ago < 7) return new Intl.DateTimeFormat(locale, { weekday: "long" }).format(at);
  return new Intl.DateTimeFormat(locale, { day: "numeric", month: "long" }).format(at);
}
