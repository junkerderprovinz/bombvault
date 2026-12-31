// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, screen } from "@testing-library/react";
import { en } from "../lib/i18n";
import { renderWithProviders } from "../lib/placement.testsupport";
import { storeScene } from "../lib/signInScene";

vi.mock("../lib/signInKit", () => ({
  signIn: {
    options: () => Promise.resolve({ ok: true, value: { open: false, owner: true, minPassword: 12, signedIn: false, passkeys: false, services: [] } }),
  },
}));

const { LoginPage } = await import("./Login");

const page = async () => (await screen.findByRole("heading", { name: en["auth.loginTitle"] })).closest<HTMLElement>(".glim-signin")!;

afterEach(() => {
  cleanup();
  localStorage.clear();
});

describe("the sign-in page", () => {
  it("stands in the picture of the logo", async () => {
    renderWithProviders(<LoginPage onLogin={() => {}} />);
    const root = await page();
    expect(root.dataset.scene).toBe("grains");
    expect(root.querySelector(".glim-signin-scene")?.getAttribute("aria-hidden")).toBe("true");
  });

  it("is the plain card once that is picked", async () => {
    storeScene("plain");
    renderWithProviders(<LoginPage onLogin={() => {}} />);
    const root = await page();
    expect(root.dataset.scene).toBeUndefined();
    expect(root.querySelector(".glim-signin-scene")).toBeNull();
  });
});
