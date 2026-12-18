// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { RunTone } from "../../lib/backupList";
import { RunLegend, RunStrip } from "./RunStrip";

afterEach(cleanup);

const tones = (...t: RunTone[]) => [...Array<RunTone>(10 - t.length).fill("none"), ...t];

it("draws one pill per run and counts them in words", () => {
  render(<RunStrip tones={tones("ok", "ok", "warn", "fail")} />);
  const strip = screen.getByRole("img");
  expect(strip.children).toHaveLength(10);
  expect(strip.getAttribute("aria-label")).toBe("Recent runs: 2 ok, 1 with an anomaly, 1 failed");
});

it("fills an empty place with a faint pill", () => {
  render(<RunStrip tones={tones("ok")} />);
  const [first, , , , , , , , , last] = [...screen.getByRole("img").children];
  expect(first.className).toContain("color-mix");
  expect(last.className).toContain("bg-statusOkSolid");
});

it("says no runs for an entry that has none", () => {
  render(<RunStrip tones={tones()} />);
  expect(screen.getByRole("img").getAttribute("aria-label")).toBe("No runs yet");
});

it("names what the colours mean", () => {
  render(<RunLegend />);
  expect(screen.getByText("Failed")).toBeTruthy();
  expect(screen.getByText("The last ten runs, newest on the right")).toBeTruthy();
});
