// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";

let settings: Record<string, unknown> = {};
const getSettings = vi.fn(() => Promise.resolve(settings));

vi.mock("./api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./api")>()),
  getSettings,
}));

beforeEach(() => {
  vi.resetModules();
  getSettings.mockClear();
});
afterEach(cleanup);

async function show() {
  const { usePlatform, useSandboxed } = await import("./usePlatform");
  function Host() {
    return <p>{`${usePlatform()} ${useSandboxed()}`}</p>;
  }
  render(<Host />);
}

it("takes the sandbox from the settings, in the one request for the platform", async () => {
  settings = { ok: true, platform: "desktop", sandboxed: true };
  await show();
  await waitFor(() => expect(screen.queryByText("desktop true")).not.toBeNull());
  expect(getSettings).toHaveBeenCalledTimes(1);
});

it("is false for an instance that says nothing about it", async () => {
  settings = { ok: true, platform: "generic" };
  await show();
  await waitFor(() => expect(screen.queryByText("generic false")).not.toBeNull());
});
