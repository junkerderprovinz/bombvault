// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LocationState, StorageLocation } from "../../lib/api";
import { en } from "../../lib/i18n";

const api = vi.hoisted(() => ({ checkStorageLocation: vi.fn() }));

vi.mock("../../lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../lib/api")>()),
  ...api,
}));

const { LocationRow } = await import("./LocationList");

const now = () => Math.floor(Date.now() / 1000);

function box(state?: LocationState, over: Partial<StorageLocation> = {}): StorageLocation {
  return {
    id: "destination:b1", object: "destination", kind: "offsite", provider: "", backend: "rest", name: "Box",
    where: "rest:https://box:8000/bv", enabled: true, offPremises: true, sections: [],
    protection: { immutable: false, testable: false }, capacity: {}, state, ...over,
  };
}

function show(location: StorageLocation) {
  render(
    <MemoryRouter>
      <ul>
        <LocationRow location={location} />
      </ul>
    </MemoryRouter>
  );
  return screen.getByRole("group", { name: location.name });
}

/** The words in a button's bubble, which the keyboard opens at once. */
function tipOf(button: HTMLElement): string | null | undefined {
  fireEvent.focus(button);
  const id = button.getAttribute("aria-describedby");
  return id ? document.getElementById(id)?.textContent : null;
}

beforeEach(() => api.checkStorageLocation.mockReset());
afterEach(cleanup);

describe("the state of a storage location row", () => {
  it("says a location nobody checked yet is not checked", () => {
    expect(within(show(box())).getByText("Not checked")).toBeTruthy();
  });

  it("says a location that answered is connected and when that was", () => {
    const row = show(box({ state: "ok", at: now() }));
    expect(within(row).getByText("Connected")).toBeTruthy();
    expect(within(row).getByText(en["storage.state.checked"].replace("{when}", en["time.justNow"]))).toBeTruthy();
  });

  it("explains a location out of reach by its error code", () => {
    const row = show(box({ state: "unreachable", code: "dns-failed", reason: "dial tcp: lookup box: no such host", at: now() }));
    expect(within(row).getByText("Not connected")).toBeTruthy();
    expect(within(row).getByText(en["errorCode.dns-failed.what"], { exact: false })).toBeTruthy();
  });

  it("shows the server's reason where it has no code", () => {
    const row = show(box({ state: "unreachable", reason: "the server said something odd", at: now() }));
    expect(within(row).getByText("the server said something odd", { exact: false })).toBeTruthy();
  });

  it("names a refused sign-in", () => {
    const row = show(box({ state: "auth", code: "storage-access", reason: "401 Unauthorized", at: now() }));
    expect(within(row).getByText(en["storage.state.signIn"])).toBeTruthy();
    expect(within(row).getByText(en["errorCode.storage-access.what"], { exact: false })).toBeTruthy();
  });

  it("names a full location", () => {
    const row = show(box({ state: "full", code: "disk-full", at: now() }));
    expect(within(row).getByText(en["storage.state.full"])).toBeTruthy();
  });

  it("shows no state on a switched-off location nobody checked", () => {
    const row = show(box(undefined, { enabled: false }));
    expect(within(row).queryByText("Not checked")).toBeNull();
  });

  it("checks the location now and shows what came back", async () => {
    api.checkStorageLocation.mockResolvedValue({ ok: true, state: { state: "unreachable", code: "network-failed", at: now() } });
    const row = show(box({ state: "ok", at: now() - 3600 }));

    await act(async () => {
      fireEvent.click(within(row).getByRole("button", { name: en["offsite.test"] }));
    });

    expect(api.checkStorageLocation).toHaveBeenCalledWith("destination:b1");
    expect(within(row).getByText("Not connected")).toBeTruthy();
    expect(within(row).getByText(en["errorCode.network-failed.what"], { exact: false })).toBeTruthy();
  });

  it("says so when the check itself could not be asked for", async () => {
    api.checkStorageLocation.mockResolvedValue({ ok: false, error: "offline" });
    const row = show(box({ state: "ok", at: now() }));

    await act(async () => {
      fireEvent.click(within(row).getByRole("button", { name: en["offsite.test"] }));
    });

    expect(tipOf(within(row).getByRole("button", { name: en["offsite.test"] }))).toBe("offline");
    expect(within(row).getByText("Connected")).toBeTruthy();
  });
});
