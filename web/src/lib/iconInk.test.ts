import { describe, expect, it } from "vitest";
import { inkIcon } from "./iconInk";

const COLOURS: Record<string, [number, number, number, number]> = {
  ".": [0, 0, 0, 0],
  w: [255, 255, 255, 255],
  k: [17, 17, 17, 255],
  g: [128, 128, 128, 255],
  b: [29, 99, 237, 255],
  B: [19, 74, 190, 255],
  r: [220, 30, 40, 255],
  y: [255, 221, 0, 255],
  G: [0, 140, 60, 255],
  M: [200, 60, 150, 255],
};

function picture(...rows: string[]) {
  return inkIcon(new Uint8ClampedArray(rows.flatMap((row) => [...row].flatMap((c) => COLOURS[c]))), rows[0].length);
}

/** Full ink as #, none as a dot and anything between as a plus. */
function drawn(icon: ReturnType<typeof inkIcon>, width: number): string[] {
  const marks = Array.from({ length: icon!.pixels.length / 4 }, (_, i) => {
    const alpha = icon!.pixels[i * 4 + 3];
    return alpha > 250 ? "#" : alpha < 5 ? "." : "+";
  });
  return Array.from({ length: marks.length / width }, (_, y) => marks.slice(y * width, (y + 1) * width).join(""));
}

describe("the tile colour of an icon", () => {
  it("is the colour that covers most of it", () => {
    expect(picture("bbbb", "bbbr", "bbbb", "bbbb")!.tile).toBe("#1D63ED");
  });

  it("leaves white, black and grey out while there is a colour", () => {
    expect(picture("wwww", "wbbk", "wbbk", "gggk")!.tile).toBe("#1D63ED");
  });

  it("ignores what is transparent", () => {
    expect(picture("....", ".rr.", ".rr.", "....")!.tile).toBe("#DC1E28");
  });

  it("is a dark grey for an icon without any colour", () => {
    expect(picture("kkkk", "kwwk", "kwwk", "kkkk")!.tile).toBe("#4D5562");
  });

  it("is missing for an empty picture", () => {
    expect(picture("..", "..")).toBeNull();
  });
});

describe("the ink of an icon", () => {
  it("is white wherever white reaches 2:1 and near-black below that", () => {
    expect(picture("bb", "bb")!.ink).toBe("#ffffff");
    expect(picture("yy", "yy")!.ink).toBe("#161616");
  });

  it("fills the outline of an icon in one colour", () => {
    const icon = picture(".bb.", "b..b", "bBBb", ".bb.");
    expect(drawn(icon, 4)).toEqual([".##.", "#..#", "####", ".##."]);
    expect([...icon!.pixels.slice(4, 8)]).toEqual([255, 255, 255, 255]);
  });

  it("keeps the ground an icon stands on and cuts the sign out of it", () => {
    expect(drawn(picture("bbbbbb", "bbwwbb", "bbbwbb", "bbbwbb", "bbwwbb", "bbbbbb"), 6)).toEqual([
      "######",
      "##..##",
      "###.##",
      "###.##",
      "##..##",
      "######",
    ]);
  });

  it("does the same for a coloured sign on a white ground", () => {
    expect(drawn(picture("wwww", "wbbw", "wbbw", "wwww"), 4)).toEqual(["####", "#..#", "#..#", "####"]);
  });

  it("tells a sign from a ground of the same lightness by its colour", () => {
    expect(drawn(picture("GGGG", "GMMG", "GMMG", "GGGG"), 4)).toEqual(["####", "#..#", "#..#", "####"]);
  });

  it("shows a framed sheet with its frame", () => {
    const sheet = ["kkkkkkkkkkkkkkkk", ...Array<string>(14).fill("kwwwwwwwwwwwwwwk"), "kkkkkkkkkkkkkkkk"];
    const rows = drawn(picture(...sheet), 16);
    expect(rows[0]).toBe("################");
    expect(rows[5]).toBe("#++++++++++++++#");
  });

  it("leaves a trace of a small sign on a figure in one colour", () => {
    const rows = drawn(picture("..bbbb..", ".bbbbbb.", "bbbbbbbb", "bbbwbbbb", "bbbbbbbb", ".bbbbbb.", "b.bbbb.b"), 8);
    expect(rows[2]).toBe("########");
    expect(rows[3][3]).toBe("+");
  });

  it("keeps light and dark apart in a picture without a ground", () => {
    const rows = drawn(picture("..kk....", ".kkkk...", ".kwkkk..", "..kkkkk.", "...kkrkk", ".....rrk"), 8);
    expect(rows[1]).toBe(".####...");
    expect(rows[2][2]).not.toBe("#");
  });
});
