/** The keyboard layouts the rescue stick offers, by their XKB names, with
 *  the name a person knows each one by. The stick checks a layout against its
 *  own list in internal/rescuemedia/settings.go. */
export const KEYBOARDS: { id: string; label: string }[] = [
  { id: "us", label: "English (US)" },
  { id: "gb", label: "English (UK)" },
  { id: "de", label: "Deutsch" },
  { id: "ch", label: "Deutsch (Schweiz)" },
  { id: "at", label: "Deutsch (Österreich)" },
  { id: "fr", label: "Français" },
  { id: "be", label: "Français (Belgique)" },
  { id: "ca", label: "Français (Canada)" },
  { id: "es", label: "Español" },
  { id: "latam", label: "Español (Latinoamérica)" },
  { id: "it", label: "Italiano" },
  { id: "pt", label: "Português" },
  { id: "br", label: "Português (Brasil)" },
  { id: "nl", label: "Nederlands" },
  { id: "se", label: "Svenska" },
  { id: "no", label: "Norsk" },
  { id: "dk", label: "Dansk" },
  { id: "fi", label: "Suomi" },
  { id: "is", label: "Íslenska" },
  { id: "pl", label: "Polski" },
  { id: "cz", label: "Čeština" },
  { id: "sk", label: "Slovenčina" },
  { id: "si", label: "Slovenščina" },
  { id: "hr", label: "Hrvatski" },
  { id: "hu", label: "Magyar" },
  { id: "ro", label: "Română" },
  { id: "tr", label: "Türkçe" },
  { id: "ee", label: "Eesti" },
  { id: "lv", label: "Latviešu" },
  { id: "lt", label: "Lietuvių" },
  { id: "jp", label: "日本語" },
  { id: "kr", label: "한국어" },
];

const BY_LANGUAGE: Record<string, string> = {
  de: "de", fr: "fr", es: "es", ca: "es", eu: "es", gl: "es", it: "it", pt: "pt", sv: "se", no: "no", da: "dk", fi: "fi", is: "is",
  pl: "pl", cs: "cz", sk: "sk", sl: "si", hr: "hr", hu: "hu", ro: "ro", tr: "tr", et: "ee", lv: "lv", lt: "lt", ja: "jp", ko: "kr",
};

/** keyboardFor is the layout a stick written in the app's language lang
 *  starts with. A language whose own layout types no Latin letters gets US,
 *  since the twelve words and every address need them. */
export function keyboardFor(lang: string): string {
  return BY_LANGUAGE[lang.toLowerCase().split("-")[0]] ?? "us";
}
