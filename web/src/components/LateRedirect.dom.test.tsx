// @vitest-environment jsdom
// A page that redirects once its data is in must still redirect when the app
// is served under a path prefix, as a paired instance's remote window is.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { BrowserRouter, Route, Routes } from "react-router-dom";

import { LateRedirect } from "./LateRedirect";

vi.mock("../lib/base", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/base")>()),
  basePath: () => "/proxy/",
}));

describe("LateRedirect", () => {
  afterEach(cleanup);

  it("redirects under a path prefix", async () => {
    window.history.pushState({}, "", "/proxy/welcome");
    render(
      <BrowserRouter basename="/proxy">
        <Routes>
          <Route path="/welcome" element={<LateRedirect to="/dashboard" />} />
          <Route path="/dashboard" element={<p>overview</p>} />
        </Routes>
      </BrowserRouter>,
    );
    await waitFor(() => expect(screen.getByText("overview")).toBeTruthy());
    expect(window.location.pathname).toBe("/proxy/dashboard");
  });
});
