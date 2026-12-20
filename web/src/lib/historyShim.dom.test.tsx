// @vitest-environment jsdom
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { BrowserRouter, Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LateRedirect } from "../components/LateRedirect";
import { guardHistory, pageAddress } from "./historyShim";

const { WINDOW } = vi.hoisted(() => ({ WINDOW: "/remote/garage/ABCDEFGHIJKLMNOPQRSTUVWXYZ/" }));

vi.mock("./base", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./base")>()),
  basePath: () => WINDOW,
}));

const changes = ["pushState", "replaceState"] as const;

/** Gives the page no origin of its own and lets its history take no other path, as WebKit does. */
function sandbox() {
  Object.defineProperty(window, "origin", { value: "null", configurable: true });
  for (const name of changes) {
    const real = History.prototype[name];
    vi.spyOn(History.prototype, name).mockImplementation(function (this: History, state, unused, url) {
      if (url && new URL(url, document.baseURI).pathname !== window.location.pathname) {
        throw new DOMException("Paths and fragments must match for a sandboxed document.", "SecurityError");
      }
      real.call(this, state, unused, url);
    });
  }
}

const ownOrigin = Object.getOwnPropertyDescriptor(window, "origin");

beforeEach(() => window.history.replaceState(null, "", WINDOW));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  for (const name of changes) delete (window.history as unknown as Record<string, unknown>)[name];
  if (ownOrigin) Object.defineProperty(window, "origin", ownOrigin);
  else delete (window as unknown as Record<string, unknown>).origin;
  window.history.replaceState(null, "", "/");
});

let go: ReturnType<typeof useNavigate>;

function Where() {
  go = useNavigate();
  const { pathname, search } = useLocation();
  return <p data-testid="where">{pathname + search}</p>;
}

function open() {
  render(
    <BrowserRouter basename={WINDOW.slice(0, -1)}>
      <Where />
      <Routes>
        <Route index element={<Navigate to="/welcome" replace />} />
        <Route path="/late" element={<LateRedirect to="/dashboard" />} />
        <Route path="*" element={null} />
      </Routes>
    </BrowserRouter>,
  );
}

const where = () => screen.getByTestId("where").textContent;

describe("a page whose browser refuses its addresses", () => {
  beforeEach(() => {
    sandbox();
    guardHistory();
  });

  it("goes where the router sends it", async () => {
    open();
    await waitFor(() => expect(where()).toBe("/welcome"));
    act(() => go("/backups?kind=vm"));
    expect(where()).toBe("/backups?kind=vm");
    expect(pageAddress().pathname + pageAddress().search).toBe(`${WINDOW}backups?kind=vm`);
    expect(window.location.pathname).toBe(WINDOW);
  });

  it("goes back to the page before", async () => {
    open();
    await waitFor(() => expect(where()).toBe("/welcome"));
    act(() => go("/backups"));
    act(() => go("/restore"));
    act(() => window.history.back());
    await waitFor(() => expect(where()).toBe("/backups"));
  });

  it("follows a redirect that waits for its data", async () => {
    open();
    await waitFor(() => expect(where()).toBe("/welcome"));
    act(() => go("/late"));
    await waitFor(() => expect(where()).toBe("/dashboard"));
  });

  it("shows the address again once the browser takes it", async () => {
    open();
    await waitFor(() => expect(where()).toBe("/welcome"));
    window.history.replaceState(window.history.state, "", `${WINDOW}?run=r1`);
    expect(pageAddress().href).toBe(window.location.href);
    expect(window.location.search).toBe("?run=r1");
  });
});

it("leaves the history of a page with an origin alone", () => {
  guardHistory();
  expect(window.history.pushState).toBe(History.prototype.pushState);
  expect(window.history.replaceState).toBe(History.prototype.replaceState);
});
