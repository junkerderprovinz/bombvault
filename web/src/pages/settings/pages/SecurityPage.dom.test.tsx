// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider } from "../../../lib/i18n";
import { ToastProvider } from "../../../lib/toast";
import { SettingsStoreContext, type SettingsStore } from "../settingsStore";

const { SecurityPage } = await import("./SecurityPage");

const store = { settings: {}, fieldPulse: {}, mergedFieldBusy: {}, mergedFieldShake: {} } as unknown as SettingsStore;
let services: object[];

beforeEach(() => {
  services = [];
  const answers: Record<string, () => object> = {
    "/api/signin/v1/me": () => ({ via: "password", password: true, owner: true, name: "admin", role: "admin" }),
    "/api/signin/v1/options": () => ({ open: true, owner: true, minPassword: 12, signedIn: true, passkeys: false, services: [] }),
    "/api/signin/v1/settings": () => ({ askPassword: true, signIn: true }),
    "/api/signin/v1/methods/oidc": () => ({ services }),
    "/api/signin/v1/roles": () => ({ roles: ["admin"], serviceRole: "admin" }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const path = new URL(String(input instanceof Request ? input.url : input), "http://localhost").pathname;
      return new Response(JSON.stringify(answers[path]?.() ?? {}), { status: 200, headers: { "Content-Type": "application/json" } });
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function show() {
  const { container } = render(
    <MemoryRouter>
      <I18nProvider>
        <ToastProvider>
          <SettingsStoreContext.Provider value={store}>
            <SecurityPage />
          </SettingsStoreContext.Provider>
        </ToastProvider>
      </I18nProvider>
    </MemoryRouter>,
  );
  return (card: string) => container.querySelector(`[data-signin-card="${card}"]`);
}

describe("SecurityPage", () => {
  it("leaves the sign-in services out while none is set up", async () => {
    const card = show();
    await waitFor(() => expect(card("passkeys")).not.toBeNull());
    expect(card("services")).toBeNull();
  });

  it("shows a sign-in service that is set up, so it can be turned off or removed", async () => {
    services = [{ id: "s1", provider: "pocketid", name: "Pocket ID", issuer: "https://id.example", on: true, tested: true, role: "admin" }];
    const card = show();
    await waitFor(() => expect(card("services")?.textContent).toContain("Pocket ID"));
  });
});
