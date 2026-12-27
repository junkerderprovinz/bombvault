import { describe, expect, it } from "vitest";
import { splitLead } from "./splitLead";

describe("splitLead", () => {
  it.each([
    ["Delete it? This cannot be undone.", "Delete it?", "This cannot be undone."],
    ["Items keep it. New ones do not.", "Items keep it.", "New ones do not."],
    ["它已存在。继续吗", "它已存在。", "继续吗"],
  ])("parts %s after its lead", (message, question, detail) => {
    expect(splitLead(message)).toEqual({ question, detail });
  });

  it("keeps a version and an address whole", () => {
    const message = "Import PostgreSQL 16.4 into git.home.lan";
    expect(splitLead(message)).toEqual({ question: message, detail: "" });
  });

  it("leaves a single sentence without a quieter line", () => {
    expect(splitLead("Really remove?")).toEqual({ question: "Really remove?", detail: "" });
  });
});
