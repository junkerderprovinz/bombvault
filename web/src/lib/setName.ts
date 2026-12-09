const SPELLED_OUT: Record<string, string> = { Ä: "Ae", Ö: "Oe", Ü: "Ue", ä: "ae", ö: "oe", ü: "ue", ß: "ss" };

/** setNameFor turns a folder's name into one a set can carry. The name becomes
 *  a restic tag, which takes letters, digits, dot, underscore and hyphen and
 *  has to start with a letter or digit. Umlauts are spelled out and accents
 *  dropped, so "Öffentlich" does not lose its first letter. */
export function setNameFor(folder: string): string {
  const latin = folder
    .replace(/[ÄÖÜäöüß]/g, (c) => SPELLED_OUT[c])
    .normalize("NFD")
    .replace(/\p{M}/gu, "");
  const clean = latin.replace(/[^A-Za-z0-9._-]+/g, "-").replace(/^[^A-Za-z0-9]+/, "");
  return clean.charAt(0).toUpperCase() + clean.slice(1);
}
