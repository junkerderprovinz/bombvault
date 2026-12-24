import { describe, expect, it } from "vitest";
import { sharedWidth } from "./fieldRows";

const field = (space: number, want: number, need = want) => ({ space, want, need, shares: true });
const selector = (space: number, need: number) => ({ space, want: need, need, shares: false });

describe("sharedWidth", () => {
  it("gives every field the width of the widest", () => {
    expect(sharedWidth([field(400, 120), field(300, 256, 160), field(350, 90)])).toBe(256);
  });

  it("lets a text field give way before anything stacks", () => {
    expect(sharedWidth([field(200, 256, 160), field(300, 120)])).toBe(200);
  });

  it("never goes below what a field needs", () => {
    expect(sharedWidth([field(300, 256, 160), field(280, 270)])).toBe(270);
  });

  it("stacks all rows once one field has no room", () => {
    expect(sharedWidth([field(400, 120), field(150, 256, 160)])).toBeNull();
  });

  it("stacks all rows once a selector has no room", () => {
    expect(sharedWidth([field(400, 120), selector(180, 240)])).toBeNull();
  });

  it("leaves a selector out of the shared width", () => {
    expect(sharedWidth([field(400, 120), selector(400, 300)])).toBe(120);
  });

  it("keeps a card of selectors beside their labels while each has room", () => {
    expect(sharedWidth([selector(300, 240), selector(260, 200)])).toBe(0);
  });
});
