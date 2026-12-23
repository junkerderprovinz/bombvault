import { describe, expect, it } from "vitest";
import { de, en } from "./i18n";

const UNIT_AT_THE_END =
  /[(（](KiB\/s|KB\/s|MB\/s|Mbit\/s|KB|MB|MiB|GB|GiB|%|percent|Prozent|min|Min\.|minutes|Minuten|hours|Stunden|seconds|Sekunden|days|Tage)[^)）]*[)）]$|, in %$/;

describe("field labels", () => {
  it.each([
    ["en", en],
    ["de", de],
  ])("leave the unit to the field in %s", (_, strings) => {
    const labels = Object.entries(strings).filter(([, text]) => UNIT_AT_THE_END.test(text));
    expect(labels).toEqual([]);
  });
});
