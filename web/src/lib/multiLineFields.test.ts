import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { expect, it } from "vitest";

const src = resolve(__dirname, "..");

function pages(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? pages(join(dir, e.name)) : e.name.endsWith(".tsx") && !e.name.includes(".test") ? [join(dir, e.name)] : [],
  );
}

it("shows an example in every empty field of several lines", () => {
  const bare = pages(src).flatMap((file) =>
    [...readFileSync(file, "utf8").matchAll(/<textarea[\s\S]*?\n\s*\/>/g)]
      .filter((m) => !m[0].includes("placeholder="))
      .map(() => file.slice(src.length + 1)),
  );
  expect(bare).toEqual([]);
});
