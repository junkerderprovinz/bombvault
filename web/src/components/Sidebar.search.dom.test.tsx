// @vitest-environment jsdom
import { render, screen, cleanup, fireEvent, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { QUICK_SEARCH_EVENT } from "../lib/quickSearchOpen";
import { Sidebar } from "./Sidebar";

function draw() {
  return render(
    <MemoryRouter>
      <Sidebar settings={null} authEnabled={false} />
    </MemoryRouter>,
  );
}

beforeEach(() => localStorage.clear());
afterEach(cleanup);

describe("Sidebar search", () => {
  it("names the shortcut beside the label", () => {
    draw();
    const button = screen.getByRole("button", { name: /search/i });
    expect(within(button).getByText(/Ctrl\+K|\u2318K/)).toBeTruthy();
    expect(button.getAttribute("aria-keyshortcuts")).toContain("Control+K");
  });

  it("asks for the quick search when pressed", () => {
    const opened = vi.fn();
    window.addEventListener(QUICK_SEARCH_EVENT, opened);
    draw();
    fireEvent.click(screen.getByRole("button", { name: /search/i }));
    window.removeEventListener(QUICK_SEARCH_EVENT, opened);
    expect(opened).toHaveBeenCalledTimes(1);
  });

  it("keeps its accessible name in glyph mode", () => {
    localStorage.setItem("bv-labels-sidebar", "glyph");
    draw();
    const label = within(screen.getByRole("button", { name: /search/i })).getByText(/search/i);
    expect(label.className).toContain("sr-only");
  });
});
