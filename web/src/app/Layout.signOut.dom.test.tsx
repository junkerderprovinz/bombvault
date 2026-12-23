// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { signIn } from "../lib/signInKit";

const auth = { signInOff: false, authed: true };

vi.mock("../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/api")>()),
  getAuth: async () => ({ ok: true, enabled: true, authed: auth.authed, signInOff: auth.signInOff }),
  getSettings: async () => ({ ok: true, settings: null }),
  getHealth: async () => ({ ok: true, version: "v8.5.4" }),
  listRuns: async () => ({ ok: true, runs: [] }),
  listItems: async () => ({ ok: true, items: [], unlisted: [] }),
}));
vi.mock("../lib/useMediaQuery", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../lib/useMediaQuery")>()),
  useIsDesktop: () => true,
}));
vi.mock("../components/Sidebar", () => ({
  Sidebar: ({ authEnabled }: { authEnabled: boolean }) => <nav>{authEnabled ? "with sign-out" : "without sign-out"}</nav>,
}));
vi.mock("../pages/Login", () => ({ LoginPage: () => <p>sign-in page</p> }));
vi.mock("../pages/settings/WhatsNew", () => ({ WhatsNewHost: () => null }));

import { Layout } from "./Layout";

let changed: () => void = () => undefined;

beforeEach(() => {
  auth.signInOff = false;
  auth.authed = true;
  vi.spyOn(signIn, "subscribe").mockImplementation((listener) => {
    changed = listener as () => void;
    return () => undefined;
  });
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function open() {
  render(
    <MemoryRouter>
      <Layout />
    </MemoryRouter>,
  );
}

it("offers no sign-out while the sign-in is turned off", async () => {
  auth.signInOff = true;
  open();
  await act(async () => undefined);
  expect(await screen.findByText("without sign-out")).toBeTruthy();
});

it("follows the switch for the sign-in without a reload", async () => {
  open();
  await screen.findByText("with sign-out");
  auth.signInOff = true;
  await act(async () => changed());
  expect(await screen.findByText("without sign-out")).toBeTruthy();
});

it("goes to the sign-in page when a visitor turns the sign-in on", async () => {
  auth.signInOff = true;
  open();
  await screen.findByText("without sign-out");
  auth.signInOff = false;
  auth.authed = false;
  await act(async () => changed());
  expect(await screen.findByText("sign-in page")).toBeTruthy();
});
