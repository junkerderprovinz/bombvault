import { describe, expect, it } from "vitest";
import { PROGRAM_MARKS, programMark } from "./programMarks";

const ids = (svg: string) => [...svg.matchAll(/ id="([^"]+)"/g)].map((m) => m[1]);
const used = (svg: string) => [...svg.matchAll(/(?:url\(|href=")#([^)"]+)/g)].map((m) => m[1]);

describe("programMark", () => {
  // A gradient behind a hidden tile paints nothing, so no two marks may share one.
  it("gives each drawing gradients of its own", () => {
    for (const id of Object.keys(PROGRAM_MARKS)) {
      const [one, two] = [programMark(id, "a"), programMark(id, "b")];
      const drawn = (mark: typeof one) => mark!.svg + (mark!.hover ?? "");
      expect(used(drawn(one)).filter((name) => !ids(drawn(one)).includes(name)), id).toEqual([]);
      expect(ids(drawn(one)).filter((name) => ids(drawn(two)).includes(name)), id).toEqual([]);
    }
  });

  it("shows the logo in its own colours and in one colour on the lit tile", () => {
    for (const id of ["firefox", "chrome", "edge", "brave", "vivaldi", "opera", "zen", "floorp"]) {
      const mark = programMark(id, "a")!;
      expect(mark.svg, id).not.toContain("--mark-ink");
      expect(mark.hover, id).toContain("--mark-ink");
    }
  });

  it("knows no mark for a program without one", () => {
    expect(programMark("lynx", "a")).toBeUndefined();
  });
});
