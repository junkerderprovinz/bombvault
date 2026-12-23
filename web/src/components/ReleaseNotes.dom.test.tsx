// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { ReleaseNotesText } from "./ReleaseNotes";

afterEach(cleanup);

const codes = () => [...screen.getByTestId("release-notes").querySelectorAll("code")].map((c) => c.textContent);

describe("ReleaseNotesText", () => {
  it("draws text between backticks as code", () => {
    render(<ReleaseNotesText body={"- State lives in SQLite under `/config`."} />);
    expect(codes()).toEqual(["/config"]);
    expect(screen.getByRole("listitem").textContent).toBe("State lives in SQLite under /config.");
  });

  it("draws code and links inside bold text", () => {
    render(<ReleaseNotesText body={"**Set `APP_KEY` as the [guide](https://example.com/key) says.** Then restart."} />);
    const bold = screen.getByTestId("release-notes").querySelector("strong");
    expect(bold?.textContent).toBe("Set APP_KEY as the guide says.");
    expect(bold?.querySelector("code")?.textContent).toBe("APP_KEY");
    expect(bold?.querySelector("a")?.getAttribute("href")).toBe("https://example.com/key");
  });

  it("leaves marks between backticks as they are", () => {
    render(<ReleaseNotesText body={"Skips `**/cache/**` and `[a](b)`."} />);
    expect(codes()).toEqual(["**/cache/**", "[a](b)"]);
  });
});
