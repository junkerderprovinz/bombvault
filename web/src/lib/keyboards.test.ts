import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

import { KEYBOARDS, keyboardFor } from "./keyboards";

describe("keyboards", () => {
  it("offers the layouts the stick offers, in its order", () => {
    const settings = readFileSync(join(__dirname, "../../../internal/rescuemedia/settings.go"), "utf8");
    const list = settings.match(/var Keyboards = \[\]string\{([^}]*)\}/)?.[1] ?? "";
    expect(KEYBOARDS.map((k) => k.id)).toEqual([...list.matchAll(/"([a-z]+)"/g)].map((m) => m[1]));
  });

  it("starts a stick written in German with the German layout and one in Russian with US", () => {
    expect(keyboardFor("de")).toBe("de");
    expect(keyboardFor("pt-BR")).toBe("pt");
    expect(keyboardFor("ru")).toBe("us");
    expect(keyboardFor("en")).toBe("us");
  });

  it("picks only layouts the stick offers", () => {
    for (const lang of ["de", "fr", "es", "ca", "sv", "cs", "sl", "et", "ja", "ko", "zh", "ar"]) {
      expect(KEYBOARDS.some((k) => k.id === keyboardFor(lang))).toBe(true);
    }
  });
});
