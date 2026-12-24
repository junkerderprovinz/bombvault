// @vitest-environment jsdom
// Where the back button of a phone's page head leads.
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, useNavigate } from "react-router-dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

// Each test starts like a freshly loaded page.
let usePageAbove: typeof import("./pageAbove").usePageAbove;
beforeEach(async () => {
  vi.resetModules();
  ({ usePageAbove } = await import("./pageAbove"));
});
afterEach(cleanup);

function at(path: string) {
  const wrapper = ({ children }: { children: ReactNode }) => <MemoryRouter initialEntries={[path]}>{children}</MemoryRouter>;
  const { result } = renderHook(() => ({ above: usePageAbove(), go: useNavigate() }), { wrapper });
  return {
    above: () => result.current.above,
    go: (to: string) => act(() => void result.current.go(to)),
  };
}

it.each(["/dashboard", "/welcome", "/backups", "/restore", "/storage"])("is nothing on %s", (path) => {
  expect(at(path).above()).toBeNull();
});

it("leads from Settings back to the page it was opened on, with its filter", () => {
  const page = at("/backups?type=vm");
  page.go("/settings");
  expect(page.above()).toBe("/backups?type=vm");
  page.go("/settings/look");
  expect(page.above()).toBe("/backups?type=vm");
});

it("leads from a page opened out of Settings back into Settings, and on from there to the main page", () => {
  const page = at("/restore");
  page.go("/settings");
  page.go("/anomalies");
  expect(page.above()).toBe("/settings");
  page.go("/settings");
  expect(page.above()).toBe("/restore");
});

it("leads from a page opened on a main page's card back to that page", () => {
  const page = at("/dashboard");
  page.go("/instances");
  expect(page.above()).toBe("/dashboard");
});

it("has a way up from an address opened directly", () => {
  expect(at("/anomalies").above()).toBe("/settings");
  cleanup();
  expect(at("/settings/look").above()).toBe("/dashboard");
});
