// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { I18nProvider, en } from "../../../lib/i18n";
import { ToastProvider } from "../../../lib/toast";
import { SettingsStoreContext, type SettingsStore } from "../settingsStore";

vi.mock("../../../lib/usePlatform", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../../../lib/usePlatform")>()),
  useDesktopApp: () => platform === "desktop",
}));

const { SecurityPage } = await import("./SecurityPage");

const store = { settings: {}, fieldPulse: {}, mergedFieldBusy: {}, mergedFieldShake: {} } as unknown as SettingsStore;
let services: object[];
let platform = "unraid";
let twoFactor = false;

beforeEach(() => {
  services = [];
  platform = "unraid";
  twoFactor = false;
  const answers: Record<string, () => object> = {
    "/api/address": () => ({ ok: true, address: "https://backup.example" }),
    "/api/signin/v1/me": () => ({ via: "password", password: true, owner: true, name: "admin", role: "admin", twoFactor, recoveryLeft: 5 }),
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
    await waitFor(() => expect(card("signIn")).not.toBeNull());
    expect(card("services")).toBeNull();
  });

  it("shows a sign-in service that is set up, so it can be turned off or removed", async () => {
    services = [{ id: "s1", provider: "pocketid", name: "Pocket ID", issuer: "https://id.example", on: true, tested: true, role: "admin" }];
    const card = show();
    await waitFor(() => expect(card("services")?.textContent).toContain("Pocket ID"));
  });

  it("asks for the address people reach the instance at", async () => {
    show();
    expect(((await screen.findByLabelText(en["signin.address.label"])) as HTMLInputElement).value).toBe("https://backup.example");
  });

  it("leaves the address and the sign-in services out in the desktop app, which has none of its own", async () => {
    platform = "desktop";
    services = [{ id: "s1", provider: "pocketid", name: "Pocket ID", issuer: "https://id.example", on: true, tested: true, role: "admin" }];
    const card = show();
    await waitFor(() => expect(card("signIn")).not.toBeNull());
    await waitFor(() => expect(card("sessions")).not.toBeNull());
    expect(screen.queryByLabelText(en["signin.address.label"])).toBeNull();
    expect(card("services")).toBeNull();
  });

  it("leaves the recovery codes to the encryption card, whose codes also stand in for the second factor", async () => {
    twoFactor = true;
    const card = show();
    await waitFor(() => expect(card("signIn")?.querySelector('[data-connection="ask-two-factor-off"]')).toBeTruthy());
    expect(card("signIn")?.querySelector('[data-connection="two-factor-codes"]')).toBeNull();
  });

  it("counts and makes the second factor's own codes in the desktop app", async () => {
    platform = "desktop";
    twoFactor = true;
    const card = show();
    await waitFor(() => expect(card("signIn")?.querySelector('[data-connection="two-factor-codes"]')).toBeTruthy());
  });
});
