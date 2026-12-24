// Numbers and sizes follow the language the page is shown in, not the
// browser's own locale.
import { afterEach, describe, expect, it, vi } from "vitest";
import { humanBytes } from "./forecast";
import { countText } from "./i18n";
import { formatNumber, humanRate, oneDecimal, sizeUnit } from "./numberFormat";

function pageIn(lang: string) {
  vi.stubGlobal("document", { documentElement: { lang } });
}

// Some languages keep the unit from wrapping with a no-break space.
const spaced = (text: string) => text.replace(/\s/g, " ");

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("numbers in the page's language", () => {
  it("groups thousands and writes decimals the English way", () => {
    pageIn("en");
    expect(formatNumber(1234)).toBe("1,234");
    expect(oneDecimal(1.25)).toBe("1.3");
    expect(spaced(humanBytes(1.2 * 1024 ** 3))).toBe("1.2 GB");
  });

  it("groups thousands and writes decimals the German way", () => {
    pageIn("de");
    expect(formatNumber(1234)).toBe("1.234");
    expect(oneDecimal(2)).toBe("2,0");
    expect(spaced(humanBytes(1.2 * 1024 ** 3))).toBe("1,2 GB");
    expect(spaced(humanBytes(512))).toBe("512 Byte");
  });

  it("falls back to English before a language is set", () => {
    pageIn("");
    expect(humanBytes(1536)).toBe("1.5 kB");
  });

  it("writes a speed in the units of a size", () => {
    pageIn("de");
    expect(spaced(humanRate(512))).toBe("512 kB/s");
    expect(spaced(humanRate(2560))).toBe("2,5 MB/s");
    pageIn("fr");
    expect(spaced(humanRate(512))).toBe("512 ko/s");
  });

  it("names the unit of a number field the way sizes are written", () => {
    pageIn("en");
    expect([sizeUnit("megabyte"), sizeUnit("gigabyte")]).toEqual(["MB", "GB"]);
    pageIn("ru");
    expect(sizeUnit("gigabyte")).toBe("ГБ");
  });

  it("puts a count into a sentence in the sentence's language", () => {
    expect(countText("one={n} Datei|other={n} Dateien", "de", 4180)).toBe("4.180 Dateien");
    expect(countText("one={n} file|other={n} files", "en", 4180)).toBe("4,180 files");
  });
});
