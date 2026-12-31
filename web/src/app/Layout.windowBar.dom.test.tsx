// @vitest-environment jsdom
// @vitest-environment-options { "url": "http://wails.localhost/" }
import { act, cleanup, render, screen } from "@testing-library/react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const host = vi.hoisted(() => ({ answer: (_: unknown) => {} }));

vi.mock("../lib/api", async (importOriginal) => {
  const settings = new Promise((resolve) => {
    host.answer = resolve;
  });
  return {
    ...(await importOriginal<typeof import("../lib/api")>()),
    getAuth: async () => ({ ok: true, enabled: false, authed: true }),
    getSettings: () => settings,
    getHealth: async () => ({ ok: true, version: "v10.10.1" }),
    getDesktopStart: async () => ({ ok: true, done: true }),
    listRuns: async () => ({ ok: true, runs: [] }),
    listItems: async () => ({ ok: true, items: [], unlisted: [] }),
  };
});
vi.mock("../lib/useMediaQuery", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/useMediaQuery")>()),
  useIsDesktop: () => true,
}));
vi.mock("../components/Sidebar", () => ({ Sidebar: () => <nav /> }));
vi.mock("../components/AppWindowBar", () => ({ AppWindowBar: () => <p>window bar</p> }));
vi.mock("../pages/settings/WhatsNew", () => ({ WhatsNewHost: () => null }));

import { Layout } from "./Layout";

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});
afterEach(cleanup);

// The app opens on /, which leads on to the folders while the page may still
// wait to hear that it runs in the desktop app.
it("leaves the bar out when the redirect drops the query before the platform is known", async () => {
  window.history.replaceState(null, "", "/?frame=system");
  render(
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<Navigate to="/backups" replace />} />
          <Route path="backups" element={<p>folders</p>} />
        </Route>
      </Routes>
    </BrowserRouter>,
  );
  expect(await screen.findByText("folders")).toBeTruthy();
  expect(window.location.search).toBe("");
  await act(async () => host.answer({ ok: true, settings: null, platform: "desktop" }));
  expect(await screen.findByText("folders")).toBeTruthy();
  expect(screen.queryByText("window bar")).toBeNull();
});
